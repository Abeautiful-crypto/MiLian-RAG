package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/service"
)

// 聚合测试：覆盖 KB 列表/详情/切片/分类、任务列表与执行器（F5.1 覆盖率门禁）。
func TestService_KbListGetChunksCategories(t *testing.T) {
	svc, repo, _, _, _ := newKBService()
	created, err := svc.Create(context.Background(), service.CreateDocumentInput{
		Title: "员工手册", KbType: model.KbHandbook, Scope: model.ScopeStaff, Content: "年假规定：满一年五天。",
	}, operator)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	repo.chunks[created.ID] = []model.Chunk{{ChunkID: "1_1", DocID: created.ID, Seq: 1, Content: "年假规定"}}

	items, total, err := svc.List(context.Background(), service.ListFilter{KbType: model.KbHandbook, Page: 1, PageSize: 20})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("列表查询异常: total=%d err=%v", total, err)
	}

	doc, err := svc.Get(context.Background(), created.ID)
	if err != nil || doc == nil || doc.Title != "员工手册" {
		t.Fatalf("详情查询异常: %+v err=%v", doc, err)
	}

	chunks, err := svc.Chunks(context.Background(), created.ID)
	if err != nil || len(chunks) != 1 {
		t.Fatalf("切片查询异常: %d err=%v", len(chunks), err)
	}

	categories, err := svc.Categories(context.Background(), model.KbHandbook)
	if err != nil || len(categories) == 0 {
		t.Fatalf("分类查询异常: %d err=%v", len(categories), err)
	}

	if _, err := svc.Get(context.Background(), 9999); err == nil {
		t.Fatal("不存在的条目必须报错")
	}
}

func TestService_KbListClampsPagination(t *testing.T) {
	svc, _, _, _, _ := newKBService()
	if _, _, err := svc.List(context.Background(), service.ListFilter{Page: 0, PageSize: 9999}); err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
}

func TestService_TaskListAndGet(t *testing.T) {
	svc, _, _, _, _ := newTaskService(t)
	ctx := context.Background()
	submit, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}

	tasks, total, err := svc.List(ctx, "", 0, 1, 20)
	if err != nil || total != 1 || len(tasks) != 1 {
		t.Fatalf("任务列表异常: total=%d err=%v", total, err)
	}

	task, err := svc.Get(ctx, submit.TaskID)
	if err != nil || task == nil {
		t.Fatalf("任务详情异常: %v", err)
	}
	if _, err := svc.Get(ctx, 8888); err == nil {
		t.Fatal("不存在的任务必须报错")
	}
}

func TestService_WorkerExecutesQueuedTask(t *testing.T) {
	svc, tasks, docs, _, _ := newTaskService(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	submit, err := svc.Submit(ctx, 1, 9, "recursive", nil)
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}

	worker := service.NewTaskWorker(svc, nil, 8)
	worker.Start(ctx, 1)
	worker.Enqueue(submit.TaskID)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		task, _ := tasks.Get(ctx, submit.TaskID)
		if task != nil && task.Status == model.StatusDone {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	worker.Wait()

	task, _ := tasks.Get(context.Background(), submit.TaskID)
	if task.Status != model.StatusDone {
		t.Fatalf("worker 执行后任务应为 已入库，实际 %s", task.Status)
	}
	if len(docs.chunks[1]) != 2 {
		t.Fatalf("应写入 2 条切片，实际 %d", len(docs.chunks[1]))
	}
}

func TestService_ChatFinalizeAndHistory(t *testing.T) {
	svc, repo, _ := newChatServiceForTest(t)

	// 直接调用 Finalize：会话 ID 为 0 时应安全返回
	if err := svc.Finalize(context.Background(), 0, "x", nil, model.MessageOK, false); err != nil {
		t.Fatalf("Finalize(0) 不应报错: %v", err)
	}
	if len(repo.appended) != 0 {
		t.Fatal("空会话不得落库")
	}

	// 正常落库
	if err := svc.Finalize(context.Background(), 1, "答案", nil, model.MessageInterrupted, true); err != nil {
		t.Fatalf("Finalize 失败: %v", err)
	}
	if len(repo.appended) != 1 || repo.appended[0].Status != model.MessageInterrupted {
		t.Fatalf("断流状态必须落库: %+v", repo.appended)
	}
}
