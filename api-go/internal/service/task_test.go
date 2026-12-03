package service_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/service"
)

type fakeTaskRepo struct {
	mu    sync.Mutex
	tasks map[uint64]*model.Task
	seq   uint64
}

func newFakeTaskRepo() *fakeTaskRepo {
	return &fakeTaskRepo{tasks: map[uint64]*model.Task{}}
}

func (f *fakeTaskRepo) FindActiveByDoc(_ context.Context, docID uint64, version string) (*model.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, task := range f.tasks {
		if task.DocID == docID && task.DocVersion == version && task.IsActive() {
			copyTask := *task
			return &copyTask, nil
		}
	}
	return nil, nil
}

func (f *fakeTaskRepo) Create(_ context.Context, task *model.Task) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	task.ID = f.seq
	copyTask := *task
	f.tasks[task.ID] = &copyTask
	return nil
}

func (f *fakeTaskRepo) Get(_ context.Context, id uint64) (*model.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	task, ok := f.tasks[id]
	if !ok {
		return nil, nil
	}
	copyTask := *task
	return &copyTask, nil
}

func (f *fakeTaskRepo) List(_ context.Context, status string, docID uint64, _, _ int) ([]model.Task, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := make([]model.Task, 0, len(f.tasks))
	for _, task := range f.tasks {
		if status != "" && string(task.Status) != status {
			continue
		}
		if docID > 0 && task.DocID != docID {
			continue
		}
		items = append(items, *task)
	}
	return items, int64(len(items)), nil
}

func (f *fakeTaskRepo) Update(_ context.Context, id uint64, fields map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	task, ok := f.tasks[id]
	if !ok {
		return errors.New("task not found")
	}
	for key, value := range fields {
		switch key {
		case "status":
			if v, ok := value.(model.Status); ok {
				task.Status = v
			}
		case "progress":
			if v, ok := value.(int); ok {
				task.Progress = v
			}
		case "retry_count":
			if v, ok := value.(int); ok {
				task.RetryCount = v
			}
		case "error_msg":
			if v, ok := value.(string); ok {
				task.ErrorMsg = v
			}
		}
	}
	return nil
}

type fakeDocRepo struct {
	mu         sync.Mutex
	docs       map[uint64]*model.Document
	chunks     map[uint64][]service.ChunkPayload
	statusLog  []model.Status
	chunkCount int
}

func newFakeDocRepo() *fakeDocRepo {
	return &fakeDocRepo{
		docs: map[uint64]*model.Document{
			1: {
				ID: 1, KbType: model.KbHandbook, Title: "员工手册", Scope: model.ScopeStaff,
				Status: model.StatusPending, CurrentVersion: "v1", Content: "年假规定：满一年五天。",
			},
		},
		chunks: map[uint64][]service.ChunkPayload{},
	}
}

func (f *fakeDocRepo) Get(_ context.Context, id uint64) (*model.Document, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	doc, ok := f.docs[id]
	if !ok {
		return nil, nil
	}
	copyDoc := *doc
	return &copyDoc, nil
}

func (f *fakeDocRepo) UpdateStatus(_ context.Context, id uint64, status model.Status, chunkCount int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if doc, ok := f.docs[id]; ok {
		doc.Status = status
		if chunkCount > 0 {
			doc.ChunkCount = chunkCount
			f.chunkCount = chunkCount
		}
	}
	f.statusLog = append(f.statusLog, status)
	return nil
}

func (f *fakeDocRepo) SaveChunks(_ context.Context, docID uint64, _ string, chunks []service.ChunkPayload) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chunks[docID] = chunks
	return nil
}

func (f *fakeDocRepo) DeactivateChunks(_ context.Context, _ uint64, _ string) error { return nil }

type fakeIngestor struct {
	err    error
	result *service.IngestResult
	calls  int
	req    *service.IngestRequest
}

func (f *fakeIngestor) Ingest(_ context.Context, req service.IngestRequest) (*service.IngestResult, error) {
	f.calls++
	f.req = &req
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

func newTaskService(t *testing.T) (*service.TaskService, *fakeTaskRepo, *fakeDocRepo, *fakeIngestor, *[]time.Duration) {
	t.Helper()
	tasks := newFakeTaskRepo()
	docs := newFakeDocRepo()
	ingestor := &fakeIngestor{
		result: &service.IngestResult{
			ChunkCount: 2,
			Chunks: []service.ChunkPayload{
				{Seq: 1, Content: "年假规定：满一年五天。", SectionPath: "第四章 假期管理", TokenCount: 12},
				{Seq: 2, Content: "报销需在三十日内提交。", SectionPath: "第五章 报销", TokenCount: 12},
			},
			Backend:  "local",
			Degraded: true,
		},
	}
	svc := service.NewTaskService(tasks, docs, ingestor, nil)
	delays := make([]time.Duration, 0, 4)
	svc.Sleeper = func(d time.Duration) { delays = append(delays, d) }
	return svc, tasks, docs, ingestor, &delays
}

func TestTaskIdempotent_DuplicateSubmitReturnsExisting(t *testing.T) {
	svc, _, _, _, _ := newTaskService(t)
	ctx := context.Background()

	first, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("首次提交失败: %v", err)
	}
	if first.Deduplicated {
		t.Fatal("首次提交不应被判定为重复")
	}

	second, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("重复提交失败: %v", err)
	}
	if !second.Deduplicated {
		t.Fatal("同一 doc_id+version 重复提交必须返回已有任务")
	}
	if second.TaskID != first.TaskID {
		t.Fatalf("task_id 应一致：%d vs %d", first.TaskID, second.TaskID)
	}
}

func TestTaskIdempotent_NewTaskAfterDone(t *testing.T) {
	svc, tasks, _, _, _ := newTaskService(t)
	ctx := context.Background()

	first, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	// 任务完成后再次提交（换版本场景由外层升版本，这里验证活跃判定）
	if err := tasks.Update(ctx, first.TaskID, map[string]any{"status": model.StatusDone}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	second, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("再次提交失败: %v", err)
	}
	if second.Deduplicated || second.TaskID == first.TaskID {
		t.Fatal("已完成任务不应阻止新任务")
	}
}

func TestTaskRun_SuccessWritesChunksThenDone(t *testing.T) {
	svc, tasks, docs, ingestor, _ := newTaskService(t)
	ctx := context.Background()

	submit, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if err := svc.Run(ctx, submit.TaskID); err != nil {
		t.Fatalf("执行失败: %v", err)
	}

	task, _ := tasks.Get(ctx, submit.TaskID)
	if task.Status != model.StatusDone {
		t.Fatalf("成功入库后任务应为 已入库，实际 %s", task.Status)
	}
	if task.Progress != model.ProgressDone {
		t.Fatalf("进度应为 100，实际 %d", task.Progress)
	}
	if len(docs.chunks[1]) != 2 {
		t.Fatalf("应写入 2 条切片原文，实际 %d", len(docs.chunks[1]))
	}
	doc, _ := docs.Get(ctx, 1)
	if doc.Status != model.StatusDone {
		t.Fatalf("条目状态应为 已入库，实际 %s", doc.Status)
	}
	if ingestor.req == nil || ingestor.req.DocID != 1 || ingestor.req.KbType != model.KbHandbook {
		t.Fatalf("入库请求参数不对: %+v", ingestor.req)
	}
}

func TestRetry_ExponentialBackoffThenFailed(t *testing.T) {
	svc, tasks, _, ingestor, delays := newTaskService(t)
	ingestor.err = errors.New("向量库写入失败")
	ctx := context.Background()

	submit, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if err := svc.RunWithRetry(ctx, submit.TaskID); err == nil {
		t.Fatal("全部重试失败后应返回错误")
	}

	task, _ := tasks.Get(ctx, submit.TaskID)
	if task.Status != model.StatusFailed {
		t.Fatalf("重试耗尽后应为 失败，实际 %s", task.Status)
	}
	if task.ErrorMsg == "" {
		t.Fatal("失败任务必须写 error_msg")
	}
	if ingestor.calls != 4 {
		t.Fatalf("应为首次 + 3 次重试共 4 次尝试，实际 %d", ingestor.calls)
	}
	if len(*delays) != 3 {
		t.Fatalf("应有 3 次退避等待，实际 %d", len(*delays))
	}
	want := []time.Duration{1 * time.Second, 4 * time.Second, 16 * time.Second}
	for i, delay := range *delays {
		if delay != want[i] {
			t.Fatalf("第 %d 次退避应为 %v，实际 %v", i+1, want[i], delay)
		}
	}
}

func TestRetry_RecoversAfterTransientFailure(t *testing.T) {
	ctx := context.Background()
	tasks := newFakeTaskRepo()
	docs := newFakeDocRepo()
	failFirst := true
	svc := service.NewTaskService(tasks, docs, &flakyIngestor{
		failFirst: &failFirst,
		success: &service.IngestResult{
			ChunkCount: 1,
			Chunks:     []service.ChunkPayload{{Seq: 1, Content: "年假五天。", SectionPath: "假期"}},
		},
	}, nil)
	var delays []time.Duration
	svc.Sleeper = func(d time.Duration) { delays = append(delays, d) }

	sub, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if err := svc.RunWithRetry(ctx, sub.TaskID); err != nil {
		t.Fatalf("第二次应成功，实际 %v", err)
	}
	task, _ := tasks.Get(ctx, sub.TaskID)
	if task.Status != model.StatusDone {
		t.Fatalf("恢复后应为 已入库，实际 %s", task.Status)
	}
	if len(delays) != 1 || delays[0] != time.Second {
		t.Fatalf("应只等待一次 1s，实际 %v", delays)
	}
}

type flakyIngestor struct {
	failFirst *bool
	success   *service.IngestResult
}

func (f *flakyIngestor) Ingest(_ context.Context, _ service.IngestRequest) (*service.IngestResult, error) {
	if *f.failFirst {
		*f.failFirst = false
		return nil, errors.New("临时失败")
	}
	return f.success, nil
}

func TestTaskRun_RejectsNonPendingTask(t *testing.T) {
	svc, tasks, _, _, _ := newTaskService(t)
	ctx := context.Background()
	submit, _ := svc.Submit(ctx, 1, 9, "recursive", nil)
	_ = tasks.Update(ctx, submit.TaskID, map[string]any{"status": model.StatusDone})

	if err := svc.Run(ctx, submit.TaskID); !errors.Is(err, service.ErrTaskNotPending) {
		t.Fatalf("非待处理任务应被拒绝，实际 %v", err)
	}
}

func TestTaskSubmit_DocumentNotFound(t *testing.T) {
	svc, _, _, _, _ := newTaskService(t)
	if _, err := svc.Submit(context.Background(), 999, 9, "recursive", nil); !errors.Is(err, service.ErrDocumentNotFound) {
		t.Fatalf("不存在的条目应报错，实际 %v", err)
	}
}

func TestTaskRun_EmptyChunksTreatedAsFailure(t *testing.T) {
	svc, tasks, _, ingestor, _ := newTaskService(t)
	ingestor.result = &service.IngestResult{ChunkCount: 0}
	ctx := context.Background()
	submit, _ := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err := svc.Run(ctx, submit.TaskID); err == nil {
		t.Fatal("切片为空应判定失败")
	}
	task, _ := tasks.Get(ctx, submit.TaskID)
	if task.Status == model.StatusDone {
		t.Fatal("空切片不得回写为 已入库")
	}
}

func TestTask_RetryFailedTask(t *testing.T) {
	tasks := newFakeTaskRepo()
	docs := newFakeDocRepo()
	ingestor := &fakeIngestor{result: &service.IngestResult{ChunkCount: 2}}
	svc := service.NewTaskService(tasks, docs, ingestor, nil)
	ctx := context.Background()

	task := &model.Task{DocID: 1, DocVersion: "v1", Status: model.StatusFailed, RetryCount: 2, ErrorMsg: "文件不存在"}
	if err := tasks.Create(ctx, task); err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}

	result, err := svc.Retry(ctx, task.ID)
	if err != nil {
		t.Fatalf("重试失败: %v", err)
	}
	if result.Status != string(model.StatusPending) {
		t.Fatalf("重试后应回到待处理，实际 %s", result.Status)
	}
	updated, _ := tasks.Get(ctx, task.ID)
	if updated.RetryCount != 3 || updated.ErrorMsg != "" {
		t.Fatalf("重试应 +1 并清空错误，实际 %+v", updated)
	}
	doc, _ := docs.Get(ctx, 1)
	if doc.Status != model.StatusPending {
		t.Fatalf("文档状态应回到待处理，实际 %s", doc.Status)
	}
}

func TestTask_RetryRejectsNonFailed(t *testing.T) {
	tasks := newFakeTaskRepo()
	docs := newFakeDocRepo()
	svc := service.NewTaskService(tasks, docs, &fakeIngestor{}, nil)
	ctx := context.Background()

	task := &model.Task{DocID: 1, DocVersion: "v1", Status: model.StatusDone}
	if err := tasks.Create(ctx, task); err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	if _, err := svc.Retry(ctx, task.ID); !errors.Is(err, service.ErrTaskNotRetryable) {
		t.Fatalf("已完成任务不得重试，实际 %v", err)
	}
}
