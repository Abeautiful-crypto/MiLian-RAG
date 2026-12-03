package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
)

// 知识条目错误（handler 按类型映射 400/404/409）。
var (
	ErrInvalidTitle    = errors.New("标题不能为空且不超过 255 字")
	ErrInvalidKbType   = errors.New("知识库类型非法")
	ErrInvalidScope    = errors.New("可见范围非法")
	ErrScopeLocked     = errors.New("客服知识库仅支持 public 可见范围")
	ErrDeptRequired    = errors.New("机密条目必须指定部门")
	ErrDocNotFound     = errors.New("知识条目不存在")
	ErrVectorCleanFail = errors.New("删除向量失败，条目未删除")
)

// CreateDocumentInput 是新增条目入参。
type CreateDocumentInput struct {
	Title      string `json:"title"`
	KbType     string `json:"kb_type"`
	Scope      string `json:"scope"`
	DeptID     uint64 `json:"dept_id"`
	CategoryID uint64 `json:"category_id"`
	Content    string `json:"content"`
	FileName   string `json:"file_name"`
	FilePath   string `json:"file_path"`
	FileSize   int64  `json:"file_size"`
	Mime       string `json:"mime"`
	Strategy   string `json:"strategy"`
}

// UpdateDocumentInput 是修改条目入参（指针区分"未传"）。
type UpdateDocumentInput struct {
	Title      *string `json:"title"`
	Scope      *string `json:"scope"`
	DeptID     *uint64 `json:"dept_id"`
	CategoryID *uint64 `json:"category_id"`
	Content    *string `json:"content"`
}

// ListFilter 是条目列表筛选。
type ListFilter struct {
	KbType     string
	Status     string
	Scope      string
	Keyword    string
	CategoryID uint64
	Page       int
	PageSize   int
}

// KBRepository 是条目持久化接口。
type KBRepository interface {
	Create(ctx context.Context, doc *model.Document) error
	Update(ctx context.Context, id uint64, fields map[string]any) error
	Get(ctx context.Context, id uint64) (*model.Document, error)
	SoftDelete(ctx context.Context, id uint64) error
	List(ctx context.Context, filter ListFilter) ([]model.Document, int64, error)
	ListChunks(ctx context.Context, docID uint64, version string) ([]model.Chunk, error)
	ListCategories(ctx context.Context, kbType string) ([]model.Category, error)
}

// VectorCleaner 删除某条目的全部向量（Go 经 ai-service /internal/delete）。
type VectorCleaner interface {
	DeleteByDoc(ctx context.Context, docID string, version string) error
}

// TaskSubmitter 提交向量化任务（由 TaskService 实现）。
type TaskSubmitter interface {
	Submit(ctx context.Context, docID uint64, operator uint64, strategy string, params map[string]any) (*SubmitResult, error)
}

// CreateDocumentResult 是新增条目结果。
type CreateDocumentResult struct {
	ID     uint64 `json:"id"`
	Status string `json:"status"`
	TaskID uint64 `json:"task_id,omitempty"`
}

// KBService 是知识条目业务。
type KBService struct {
	repo    KBRepository
	audit   AuditWriter
	vectors VectorCleaner
	tasks   TaskSubmitter
	log     *zap.Logger
	now     func() time.Time
}

// NewKBService 构造。
func NewKBService(repo KBRepository, audit AuditWriter, vectors VectorCleaner, tasks TaskSubmitter, log *zap.Logger) *KBService {
	if log == nil {
		log = zap.NewNop()
	}
	return &KBService{repo: repo, audit: audit, vectors: vectors, tasks: tasks, log: log, now: time.Now}
}

// ValidateScopeForKb 校验 kb_type 与 scope 的组合（AC-13 后端二次校验）。
func ValidateScopeForKb(kbType, scope string, deptID uint64) error {
	if !model.ValidateKbType(kbType) {
		return ErrInvalidKbType
	}
	if !model.ValidateScope(scope) {
		return ErrInvalidScope
	}
	if model.ScopeLocked(kbType) && scope != model.ScopePublic {
		return ErrScopeLocked
	}
	if scope == model.ScopeConfidential && deptID == 0 {
		return ErrDeptRequired
	}
	return nil
}

// Create 新增条目并自动入队（客服库 scope 锁定 public）。
func (s *KBService) Create(ctx context.Context, input CreateDocumentInput, operator *auth.Identity) (*CreateDocumentResult, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 255 {
		return nil, ErrInvalidTitle
	}
	scope := input.Scope
	if scope == "" {
		scope = model.ScopePublic
	}
	if err := ValidateScopeForKb(input.KbType, scope, input.DeptID); err != nil {
		return nil, err
	}
	if input.Content == "" && input.FilePath == "" {
		return nil, fmt.Errorf("%w: 正文与附件不能同时为空", ErrInvalidTitle)
	}

	doc := &model.Document{
		KbType:         input.KbType,
		Title:          title,
		CategoryID:     input.CategoryID,
		Scope:          scope,
		DeptID:         input.DeptID,
		Status:         model.StatusPending,
		CurrentVersion: "v1",
		FileName:       input.FileName,
		FilePath:       input.FilePath,
		FileSize:       input.FileSize,
		Mime:           input.Mime,
		Content:        input.Content,
		CreatedBy:      operatorID(operator),
	}
	if err := s.repo.Create(ctx, doc); err != nil {
		return nil, err
	}

	s.auditWrite(ctx, operator, "kb.create", "document", fmt.Sprintf("%d", doc.ID),
		fmt.Sprintf("kb_type=%s scope=%s title=%s", doc.KbType, doc.Scope, doc.Title))

	result := &CreateDocumentResult{ID: doc.ID, Status: string(doc.Status)}
	if s.tasks != nil {
		sub, err := s.tasks.Submit(ctx, doc.ID, operatorID(operator), input.Strategy, nil)
		if err != nil {
			s.log.Warn("提交向量化任务失败", zap.Uint64("doc_id", doc.ID), zap.Error(err))
		} else if sub != nil {
			result.TaskID = sub.TaskID
		}
	}
	return result, nil
}

// Update 修改条目：升版本、重置为待处理、旧向量清理、重新入队。
func (s *KBService) Update(ctx context.Context, id uint64, input UpdateDocumentInput, operator *auth.Identity) (*CreateDocumentResult, error) {
	doc, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrDocNotFound
	}

	fields := map[string]any{}
	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" || len([]rune(title)) > 255 {
			return nil, ErrInvalidTitle
		}
		fields["title"] = title
	}
	scope := doc.Scope
	if input.Scope != nil {
		scope = *input.Scope
	}
	deptID := doc.DeptID
	if input.DeptID != nil {
		deptID = *input.DeptID
	}
	if input.Scope != nil || input.DeptID != nil {
		if err := ValidateScopeForKb(doc.KbType, scope, deptID); err != nil {
			return nil, err
		}
		fields["scope"] = scope
		fields["dept_id"] = deptID
	}
	if input.CategoryID != nil {
		fields["category_id"] = *input.CategoryID
	}
	if input.Content != nil {
		fields["content"] = *input.Content
	}

	newVersion := nextVersion(doc.CurrentVersion)
	if err := model.TransitionDocument(doc.Status, model.StatusPending); err != nil {
		return nil, err
	}
	fields["status"] = model.StatusPending
	fields["current_version"] = newVersion
	if err := s.repo.Update(ctx, id, fields); err != nil {
		return nil, err
	}

	// 换版本：先删旧版本向量，避免旧内容仍被召回（铁律-9）
	if s.vectors != nil {
		if err := s.vectors.DeleteByDoc(ctx, fmt.Sprintf("%d", id), doc.CurrentVersion); err != nil {
			s.log.Error("删除旧版本向量失败", zap.Uint64("doc_id", id), zap.Error(err))
		}
	}

	s.auditWrite(ctx, operator, "kb.update", "document", fmt.Sprintf("%d", id),
		fmt.Sprintf("version %s -> %s", doc.CurrentVersion, newVersion))

	result := &CreateDocumentResult{ID: id, Status: string(model.StatusPending)}
	if s.tasks != nil {
		if sub, err := s.tasks.Submit(ctx, id, operatorID(operator), "recursive", nil); err == nil && sub != nil {
			result.TaskID = sub.TaskID
		}
	}
	return result, nil
}

// Delete 删除条目：先删向量，再软删并置已失效。
func (s *KBService) Delete(ctx context.Context, id uint64, operator *auth.Identity) error {
	doc, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if doc == nil {
		return ErrDocNotFound
	}
	if s.vectors != nil {
		if err := s.vectors.DeleteByDoc(ctx, fmt.Sprintf("%d", id), doc.CurrentVersion); err != nil {
			return fmt.Errorf("%w: %v", ErrVectorCleanFail, err)
		}
	}
	if err := model.TransitionDocument(doc.Status, model.StatusInvalid); err != nil {
		return err
	}
	if err := s.repo.Update(ctx, id, map[string]any{"status": model.StatusInvalid}); err != nil {
		return err
	}
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.auditWrite(ctx, operator, "kb.delete", "document", fmt.Sprintf("%d", id), doc.Title)
	return nil
}

// Get 查询单条。
func (s *KBService) Get(ctx context.Context, id uint64) (*model.Document, error) {
	doc, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrDocNotFound
	}
	return doc, nil
}

// List 分页查询条目。
func (s *KBService) List(ctx context.Context, filter ListFilter) ([]model.Document, int64, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 || filter.PageSize > 100 {
		filter.PageSize = 20
	}
	return s.repo.List(ctx, filter)
}

// Chunks 查询条目切片原文。
func (s *KBService) Chunks(ctx context.Context, id uint64) ([]model.Chunk, error) {
	doc, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrDocNotFound
	}
	return s.repo.ListChunks(ctx, doc.ID, doc.CurrentVersion)
}

// Categories 查询分类树。
func (s *KBService) Categories(ctx context.Context, kbType string) ([]model.Category, error) {
	return s.repo.ListCategories(ctx, kbType)
}

func (s *KBService) auditWrite(ctx context.Context, operator *auth.Identity, action, targetType, targetID, detail string) {
	if s.audit == nil {
		return
	}
	entry := AuditEntry{
		UserID:     operatorID(operator),
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
	}
	if operator != nil {
		entry.UserName = operator.UserName
	}
	if err := s.audit.Write(ctx, entry); err != nil {
		s.log.Warn("写审计失败", zap.String("action", action), zap.Error(err))
	}
}

func operatorID(operator *auth.Identity) uint64 {
	if operator == nil {
		return 0
	}
	return operator.UserID
}

// nextVersion 把 v1 升到 v2；非标准版本回退为 v2。
func nextVersion(current string) string {
	current = strings.TrimSpace(current)
	if strings.HasPrefix(current, "v") {
		if n, err := strconv.Atoi(current[1:]); err == nil {
			return fmt.Sprintf("v%d", n+1)
		}
	}
	return "v2"
}
