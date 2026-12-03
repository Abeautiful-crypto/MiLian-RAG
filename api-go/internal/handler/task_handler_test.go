package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/handler"
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/service"
)

type fakeTaskRepo struct {
	tasks []model.Task
}

func (f *fakeTaskRepo) FindActiveByDoc(context.Context, uint64, string) (*model.Task, error) {
	return nil, nil
}

func (f *fakeTaskRepo) Create(_ context.Context, task *model.Task) error {
	f.tasks = append(f.tasks, *task)
	return nil
}

func (f *fakeTaskRepo) Get(_ context.Context, id uint64) (*model.Task, error) {
	for i := range f.tasks {
		if f.tasks[i].ID == id {
			task := f.tasks[i]
			return &task, nil
		}
	}
	return nil, nil
}

func (f *fakeTaskRepo) Update(context.Context, uint64, map[string]any) error { return nil }

func (f *fakeTaskRepo) List(_ context.Context, status string, docID uint64, _, _ int) ([]model.Task, int64, error) {
	items := make([]model.Task, 0, len(f.tasks))
	for _, task := range f.tasks {
		if status != "" && string(task.Status) != status {
			continue
		}
		if docID > 0 && task.DocID != docID {
			continue
		}
		items = append(items, task)
	}
	return items, int64(len(items)), nil
}

func newTaskRouter(repo *fakeTaskRepo) http.Handler {
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.Expire = time.Hour
	tasks := service.NewTaskService(repo, nil, nil, zap.NewNop())
	return handler.NewRouter(&handler.Deps{Config: cfg, Log: zap.NewNop(), Tasks: tasks})
}

func TestTaskList_ReturnsFiveStatusesAndErrorMsg(t *testing.T) {
	repo := &fakeTaskRepo{tasks: []model.Task{
		{ID: 1, DocID: 10, DocVersion: "v1", Status: model.StatusPending, Progress: 0},
		{ID: 2, DocID: 11, DocVersion: "v1", Status: model.StatusRunning, Progress: 80},
		{ID: 3, DocID: 12, DocVersion: "v1", Status: model.StatusDone, Progress: 100},
		{ID: 4, DocID: 13, DocVersion: "v1", Status: model.StatusFailed, Progress: 0, ErrorMsg: "向量库写入失败"},
		{ID: 5, DocID: 14, DocVersion: "v1", Status: model.StatusInvalid, Progress: 0},
	}}
	router := newTaskRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("任务列表应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var parsed struct {
		Data struct {
			Items []model.Task `json:"items"`
			Total int          `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("响应 JSON 解析失败: %v", err)
	}
	if parsed.Data.Total != 5 {
		t.Fatalf("应返回 5 条任务，实际 %d", parsed.Data.Total)
	}
	statuses := map[model.Status]bool{}
	for _, task := range parsed.Data.Items {
		statuses[task.Status] = true
	}
	for _, want := range []model.Status{
		model.StatusPending, model.StatusRunning, model.StatusDone, model.StatusFailed, model.StatusInvalid,
	} {
		if !statuses[want] {
			t.Fatalf("任务列表缺少状态 %s", want)
		}
	}
	if parsed.Data.Items[3].ErrorMsg == "" {
		t.Fatal("失败任务必须返回 error_msg")
	}
}

func TestTaskProgress_StageSequence(t *testing.T) {
	cases := []struct {
		stage    string
		progress int
	}{
		{"解析", model.ProgressParsing},
		{"切片", model.ProgressSplitting},
		{"向量化", model.ProgressEmbedding},
		{"写入", model.ProgressDone},
	}
	want := []int{10, 30, 80, 100}
	repo := &fakeTaskRepo{}
	for idx, tc := range cases {
		if tc.progress != want[idx] {
			t.Fatalf("%s 阶段进度应为 %d，实际 %d", tc.stage, want[idx], tc.progress)
		}
		repo.tasks = append(repo.tasks, model.Task{
			ID: uint64(idx + 1), DocID: 10, DocVersion: "v1",
			Status: model.StatusRunning, Progress: tc.progress,
		})
	}
	router := newTaskRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/4", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("查询单任务应 200，实际 %d", w.Code)
	}
	var parsed struct {
		Data model.Task `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	if parsed.Data.Progress != model.ProgressDone {
		t.Fatalf("最终进度应为 100，实际 %d", parsed.Data.Progress)
	}
}

func TestTaskList_StaffForbidden(t *testing.T) {
	router := newTaskRouter(&fakeTaskRepo{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("未登录查询任务应 401，实际 %d", w.Code)
	}
}
