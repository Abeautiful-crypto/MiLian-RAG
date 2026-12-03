package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/dto"
	"github.com/milian/rag/api-go/internal/model"
)

// 任务服务错误。
var (
	ErrDocumentNotFound  = errors.New("知识条目不存在")
	ErrTaskNotFound      = errors.New("任务不存在")
	ErrTaskNotPending    = errors.New("任务不在待处理状态")
	ErrTaskAlreadyExists = errors.New("已存在活跃任务")
)

// ChunkPayload / IngestRequest / IngestResult 定义在 dto 包（避免与 client 循环依赖）。
type ChunkPayload = dto.ChunkPayload

// IngestRequest 是调用 ai-service /internal/ingest 的入参。
type IngestRequest = dto.IngestRequest

// IngestResult 是入库结果。
type IngestResult = dto.IngestResult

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
	// enqueue 由外部（TaskWorker）注入，Submit 成功后投递执行
	enqueue func(taskID uint64)
}

// SetEnqueuer 注入任务投递函数（main 里接 TaskWorker.Enqueue）。
func (s *TaskService) SetEnqueuer(fn func(taskID uint64)) { s.enqueue = fn }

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
		ParamsJSON: marshalParams(params),
		CreatedBy:  operator,
	}
	if err := s.tasks.Create(ctx, task); err != nil {
		return nil, err
	}
	if err := s.docs.UpdateStatus(ctx, doc.ID, model.StatusPending, doc.ChunkCount); err != nil {
		return nil, err
	}
	if s.enqueue != nil {
		s.enqueue(task.ID)
	}
	return &SubmitResult{TaskID: task.ID, Status: string(task.Status)}, nil
}

// ErrTaskNotRetryable 表示只有失败任务可以重试。
var ErrTaskNotRetryable = errors.New("只有失败的任务可以重试")

// ErrSourceMissing 表示源文件已丢失（重试也不会成功，必须重新上传）。
var ErrSourceMissing = errors.New("源文件已丢失，请重新上传该文档")

// Retry 把失败任务重新入队（清空错误、重试次数 +1，文档回到待处理）。
func (s *TaskService) Retry(ctx context.Context, taskID uint64) (*SubmitResult, error) {
	task, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, ErrTaskNotFound
	}
	if task.Status != model.StatusFailed {
		return nil, fmt.Errorf("%w: 当前 %s", ErrTaskNotRetryable, task.Status)
	}
	// 上传文件被清理/容器重启丢卷时，重试只会再失败一次，直接给出可操作提示
	if doc, err := s.docs.Get(ctx, task.DocID); err == nil && doc != nil && doc.FilePath != "" {
		if _, statErr := os.Stat(doc.FilePath); statErr != nil {
			return nil, ErrSourceMissing
		}
	}
	if err := s.tasks.Update(ctx, taskID, map[string]any{
		"status":      model.StatusPending,
		"progress":    0,
		"error_msg":   "",
		"retry_count": task.RetryCount + 1,
	}); err != nil {
		return nil, err
	}
	if err := s.docs.UpdateStatus(ctx, task.DocID, model.StatusPending, 0); err != nil {
		return nil, err
	}
	if s.enqueue != nil {
		s.enqueue(taskID)
	}
	return &SubmitResult{TaskID: taskID, Status: string(model.StatusPending)}, nil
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

// marshalParams 序列化切片参数；空参数写 "{}"，
// 避免 MySQL JSON 列拒绝空字符串（Error 3140）。
func marshalParams(params map[string]any) string {
	if len(params) == 0 {
		return "{}"
	}
	data, err := json.Marshal(params)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
