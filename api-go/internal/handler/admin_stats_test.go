package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/handler"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
	"github.com/milian/rag/api-go/internal/service"
)

type statsStub struct {
	docs    map[string]int64
	chunks  int64
	running int64
	failed  int64
	total   int64
	blocked int64
}

func (s *statsStub) DocumentCount(_ context.Context, kbType string) (int64, error) {
	if kbType == "" {
		var sum int64
		for _, count := range s.docs {
			sum += count
		}
		return sum, nil
	}
	return s.docs[kbType], nil
}

func (s *statsStub) ChunkCount(context.Context) (int64, error) { return s.chunks, nil }

func (s *statsStub) TaskCount(_ context.Context, statuses []string) (int64, error) {
	for _, status := range statuses {
		if status == "失败" {
			return s.failed, nil
		}
	}
	return s.running, nil
}

func (s *statsStub) SearchCountToday(context.Context) (int64, int64, error) {
	return s.total, s.blocked, nil
}

func newStatsRouter(t *testing.T) http.Handler {
	t.Helper()
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.Expire = time.Hour
	stats := service.NewStatsService(&statsStub{
		docs:    map[string]int64{"service": 2, "handbook": 20, "work": 3},
		chunks:  230,
		running: 1,
		failed:  2,
		total:   15,
		blocked: 4,
	})
	return handler.NewRouter(&handler.Deps{Config: cfg, Log: zap.NewNop(), Stats: stats})
}

func TestAdminStats_ReturnsNumbersNotDashes(t *testing.T) {
	router := newStatsRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/stats", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("概览应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var parsed struct {
		Data struct {
			DocumentCount int64 `json:"document_count"`
			ChunkCount    int64 `json:"chunk_count"`
			FailedTasks   int64 `json:"failed_tasks"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("响应解析失败: %v", err)
	}
	if parsed.Data.DocumentCount != 25 || parsed.Data.ChunkCount != 230 || parsed.Data.FailedTasks != 2 {
		t.Fatalf("概览数值错误: %+v", parsed.Data)
	}
}

func TestAdminStats_RequiresAdmin(t *testing.T) {
	router := newStatsRouter(t)
	editorToken, _ := jwtx.Sign("test-secret", jwtx.Claims{UserID: 2, Role: auth.RoleEditor}, time.Hour)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/stats", bytes.NewBufferString(""))
	req.Header.Set("Authorization", "Bearer "+editorToken)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("非管理员应 403，实际 %d", w.Code)
	}
}
