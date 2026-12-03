package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/model"
)

// 任务服务错误。
var (
	ErrDocumentNotFound  = errors.New("知识条目不存在")
	ErrTaskNotFound      = errors.New("任务不存在")
	ErrTaskNotPending    = errors.New("任务不在待处理状态")
	ErrTaskAlreadyExists = errors.New("已存在活跃任务")
)

// ChunkPayload 是 ai-service 返回的切片摘要。
type ChunkPayload struct {
	Seq         int    `json:"seq"`
	Content     string `json:"content"`
	SectionPath string `json:"section_path"`
	TokenCount  int    `json:"token_count"`
	IsImageText bool   `json:"is_image_text"`
}

// IngestRequest 是调用 ai-service /internal/ingest 的入参。
type IngestRequest struct {
	DocID      uint64         `json:"doc_id"`
	DocVersion string         `json:"doc_version"`
	KbType     string         `json:"kb_type"`
	Scope      string         `json:"scope"`
	DeptID     uint64         `json:"dept_id"`
	CategoryID uint64         `json:"category_id"`
	Strategy   string         `json:"strategy"`
	Params     map[string]any `json:"params"`
	FilePath   string         `json:"file_path"`
	Mime       string         `json:"mime"`
	Content    string         `json:"content"`
}

// IngestResult 是入库结果。
type IngestResult struct {
	ChunkCount int            `json:"chunk_count"`
	Chunks     []ChunkPayload `json:"chunks"`
	Degraded   bool           `json:"degraded"`
	Backend    string         `json:"backend"`
}

// Ingestor 抽象 ai-service 入库能力（测试用 fake）。
type Ingestor interface {
	Ingest(ctx context.Context, req IngestRequest) (*IngestResult, error)
}

// TaskRepository 是任务持久化接口。
type TaskRepository interface {
	FindActiveByDoc(ctx context.Context, docID uint64, version string) (*model.Task, error)
	Create(ctx context.Context, task *model.Task) error
	Get(ctx context.Context, id uint64) (*model.Task, error)
	Update(ctx context.Context, id uint64, fields map[string]any) error
	List(ctx context.Context, status string, docID uint64, page, pageSize int) ([]model.Task, int64, error)
}

// DocumentRepository 是条目持久化接口（任务服务只用最小集）。
type DocumentRepository interface {
	Get(ctx context.Context, id uint64) (*model.Document, error)
	UpdateStatus(ctx context.Context, id uint64, status model.Status, chunkCount int) error
	SaveChunks(ctx context.Context, docID uint64, version string, chunks []ChunkPayload) error
	DeactivateChunks(ctx context.Context, docID uint64, version string) error
}

// SubmitResult 是提交向量化的结果。
type SubmitResult struct {
	TaskID       uint64 `json:"task_id"`
	Status       string `json:"status"`
	Deduplicated bool   `json:"deduplicated"`
}

// TaskService 编排向量化任务。
type TaskService struct {
	tasks    TaskRepository
	docs     DocumentRepository
	ingestor Ingestor
	log      *zap.Logger
	// Sleeper 供测试注入（默认 time.Sleep）
	Sleeper func(d time.Duration)
}

// NewTaskService 构造。
func NewTaskService(tasks TaskRepository, docs DocumentRepository, ingestor Ingestor, log *zap.Logger) *TaskService {
	if log == nil {
		log = zap.NewNop()
	}
	return &TaskService{tasks: tasks, docs: docs, ingestor: ingestor, log: log, Sleeper: time.Sleep}
}

// Submit 提交向量化任务：同 doc_id+version 已有活跃任务时返回已有 task_id（幂等）。
func (s *TaskService) Submit(ctx context.Context, docID uint64, operator uint64, strategy string, params map[string]any) (*SubmitResult, error) {
	if strategy == "" {
		strategy = "recursive"
	}
	doc, err := s.docs.Get(ctx, docID)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrDocumentNotFound
	}

	existing, err := s.tasks.FindActiveByDoc(ctx, doc.ID, doc.CurrentVersion)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &SubmitResult{TaskID: existing.ID, Status: string(existing.Status), Deduplicated: true}, nil
	}

	task := &model.Task{
		DocID:      doc.ID,
		DocVersion: doc.CurrentVersion,
		Status:     model.StatusPending,
		Progress:   0,
		Strategy:   strategy,
		CreatedBy:  operator,
	}
	if err := s.tasks.Create(ctx, task); err != nil {
		return nil, err
	}
	if err := s.docs.UpdateStatus(ctx, doc.ID, model.StatusPending, doc.ChunkCount); err != nil {
		return nil, err
	}
	return &SubmitResult{TaskID: task.ID, Status: string(task.Status)}, nil
}

// Run 执行一次入库尝试：待处理 → 处理中 → 已入库 / 失败（或回待处理等待重试）。
func (s *TaskService) Run(ctx context.Context, taskID uint64) error {
	task, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return err
	}
	if task == nil {
		return ErrTaskNotFound
	}
	if task.Status != model.StatusPending {
		return fmt.Errorf("%w: 当前 %s", ErrTaskNotPending, task.Status)
	}

	doc, err := s.docs.Get(ctx, task.DocID)
	if err != nil {
		return err
	}
	if doc == nil {
		return ErrDocumentNotFound
	}

	if err := model.Transition(task.Status, model.StatusRunning); err != nil {
		return err
	}
	if err := s.tasks.Update(ctx, task.ID, map[string]any{
		"status":   model.StatusRunning,
		"progress": model.ProgressParsing,
	}); err != nil {
		return err
	}
	_ = s.docs.UpdateStatus(ctx, doc.ID, model.StatusRunning, doc.ChunkCount)

	result, ingestErr := s.ingestor.Ingest(ctx, IngestRequest{
		DocID:      doc.ID,
		DocVersion: task.DocVersion,
		KbType:     doc.KbType,
		Scope:      doc.Scope,
		DeptID:     doc.DeptID,
		CategoryID: doc.CategoryID,
		Strategy:   task.Strategy,
		Params:     map[string]any{},
		FilePath:   doc.FilePath,
		Mime:       doc.Mime,
		Content:    doc.Content,
	})
	if ingestErr != nil {
		return s.handleFailure(ctx, task, doc, ingestErr)
	}
	if result == nil || result.ChunkCount == 0 {
		return s.handleFailure(ctx, task, doc, fmt.Errorf("入库结果为空"))
	}

	// 向量全部写入成功后：先落切片原文，再回写已入库（铁律-12）
	if err := s.docs.SaveChunks(ctx, doc.ID, task.DocVersion, result.Chunks); err != nil {
		return s.handleFailure(ctx, task, doc, err)
	}
	if err := s.tasks.Update(ctx, task.ID, map[string]any{
		"status":    model.StatusDone,
		"progress":  model.ProgressDone,
		"error_msg": "",
	}); err != nil {
		return err
	}
	if err := s.docs.UpdateStatus(ctx, doc.ID, model.StatusDone, result.ChunkCount); err != nil {
		return err
	}
	s.log.Info("ingest done",
		zap.Uint64("doc_id", doc.ID),
		zap.Uint64("task_id", task.ID),
		zap.Int("chunk_count", result.ChunkCount),
		zap.Bool("degraded", result.Degraded),
	)
	return nil
}

// List 分页查询任务（管理端任务页，2s 轮询）。
func (s *TaskService) List(ctx context.Context, status string, docID uint64, page, pageSize int) ([]model.Task, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return s.tasks.List(ctx, status, docID, page, pageSize)
}

// Get 查询单个任务（前端轮询用）。
func (s *TaskService) Get(ctx context.Context, id uint64) (*model.Task, error) {
	task, err := s.tasks.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, ErrTaskNotFound
	}
	return task, nil
}

// RunWithRetry 最多尝试 MaxRetry 次，指数退避 1s/4s/16s；用尽后置失败并写 error_msg。
func (s *TaskService) RunWithRetry(ctx context.Context, taskID uint64) error {
	var lastErr error
	for attempt := 0; attempt <= model.MaxRetry; attempt++ {
		if attempt > 0 {
			current, err := s.tasks.Get(ctx, taskID)
			if err != nil || current == nil || current.Status == model.StatusFailed {
				return lastErr
			}
			delay := time.Duration(model.RetryBackoff(attempt)) * time.Second
			if s.Sleeper != nil {
				s.Sleeper(delay)
			}
		}
		lastErr = s.Run(ctx, taskID)
		if lastErr == nil {
			return nil
		}
		if errors.Is(lastErr, ErrTaskNotPending) {
			return lastErr
		}
		task, err := s.tasks.Get(ctx, taskID)
		if err != nil || task == nil {
			return lastErr
		}
		if task.Status == model.StatusFailed {
			return lastErr
		}
	}
	return lastErr
}

func (s *TaskService) handleFailure(ctx context.Context, task *model.Task, doc *model.Document, cause error) error {
	attempt := task.RetryCount + 1
	message := truncate(cause.Error(), 1000)

	if model.ShouldRetry(attempt) {
		_ = s.tasks.Update(ctx, task.ID, map[string]any{
			"status":      model.StatusPending,
			"retry_count": attempt,
			"error_msg":   message,
			"progress":    model.ProgressParsing,
		})
		_ = s.docs.UpdateStatus(ctx, doc.ID, model.StatusFailed, doc.ChunkCount)
		s.log.Warn("ingest failed, will retry",
			zap.Uint64("task_id", task.ID), zap.Int("attempt", attempt), zap.Error(cause))
		return fmt.Errorf("第 %d 次入库失败: %w", attempt, cause)
	}

	_ = s.tasks.Update(ctx, task.ID, map[string]any{
		"status":      model.StatusFailed,
		"retry_count": attempt,
		"error_msg":   message,
		"progress":    0,
	})
	_ = s.docs.UpdateStatus(ctx, doc.ID, model.StatusFailed, doc.ChunkCount)
	s.log.Error("ingest failed permanently",
		zap.Uint64("task_id", task.ID), zap.Int("attempt", attempt), zap.Error(cause))
	return fmt.Errorf("入库失败（已重试 %d 次）: %w", attempt, cause)
}

func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
