package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/handler"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
	"github.com/milian/rag/api-go/internal/retriever"
)

type recordingSearcher struct {
	lastFilter string
	items      []client.RetrieveItem
	blocked    []string
}

func (s *recordingSearcher) Retrieve(_ context.Context, req client.RetrieveRequest) (*client.RetrieveResult, error) {
	s.lastFilter = req.FilterExpr
	return &client.RetrieveResult{Items: s.items, BlockedIDs: s.blocked, Backend: "local"}, nil
}

func newRetrievalTestRouter(t *testing.T, searcher retriever.Searcher) http.Handler {
	t.Helper()
	retriever.Configure(searcher)
	t.Cleanup(func() { retriever.Configure(nil) })

	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.Expire = time.Hour
	return handler.NewRouter(&handler.Deps{Config: cfg, Log: zap.NewNop()})
}

func TestRetrievalTest_CustomerSeesBlockedCountWithoutTitles(t *testing.T) {
	searcher := &recordingSearcher{
		items: []client.RetrieveItem{{
			ChunkID: "301_1", DocID: "301", Content: "退款七日内申请", Score: 0.9,
			Metadata: map[string]any{"kb_type": "service", "scope": "public"},
		}},
		blocked: []string{"303_1", "304_1"},
	}
	router := newRetrievalTestRouter(t, searcher)

	body := `{"query":"年假有几天","identity":"customer","top_k":20}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/retrieval-test", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("检索测试应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var parsed struct {
		Data struct {
			BlockedCount int      `json:"blocked_count"`
			BlockedIDs   []string `json:"blocked_ids"`
			Refs         []struct {
				Content string `json:"content"`
			} `json:"refs"`
			FilterExpr string `json:"filter_expr"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("响应解析失败: %v", err)
	}
	if parsed.Data.BlockedCount != 2 {
		t.Fatalf("客户身份应显示已拦截 2 条，实际 %d", parsed.Data.BlockedCount)
	}
	if parsed.Data.FilterExpr != `kb_type in ["service"] and scope in ["public"]` {
		t.Fatalf("客户 filter 必须是 service+public，实际 %s", parsed.Data.FilterExpr)
	}
	// 被拦截项不得返回标题/摘要：响应里只能出现 public 内容
	for _, ref := range parsed.Data.Refs {
		if strings.Contains(ref.Content, "薪酬") || strings.Contains(ref.Content, "年假天数") {
			t.Fatalf("被拦截内容泄露: %s", ref.Content)
		}
	}
}

func TestRetrievalTest_StaffUsesDeptFilter(t *testing.T) {
	searcher := &recordingSearcher{items: []client.RetrieveItem{{
		ChunkID: "303_1", DocID: "303", Content: "年假五天", Score: 0.8,
		Metadata: map[string]any{"kb_type": "handbook", "scope": "staff", "dept_id": float64(0)},
	}}}
	router := newRetrievalTestRouter(t, searcher)

	body := `{"query":"年假","identity":"staff","dept_id":2,"top_k":20}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/retrieval-test", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("员工身份检索应 200，实际 %d", w.Code)
	}
	if !strings.Contains(searcher.lastFilter, "handbook") || !strings.Contains(searcher.lastFilter, "dept_id == 2") {
		t.Fatalf("员工 filter 必须含 handbook 与 dept_id，实际 %s", searcher.lastFilter)
	}
}

func TestRetrievalTest_RequiresAdmin(t *testing.T) {
	router := newRetrievalTestRouter(t, &recordingSearcher{})
	editorToken, _ := jwtx.Sign("test-secret", jwtx.Claims{UserID: 2, Role: auth.RoleEditor}, time.Hour)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/retrieval-test", bytes.NewBufferString(`{"query":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+editorToken)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("editor 不得使用检索测试页，实际 %d", w.Code)
	}
}

func TestRetrievalTest_InvalidIdentityRejected(t *testing.T) {
	router := newRetrievalTestRouter(t, &recordingSearcher{})
	body := `{"query":"年假","identity":"hacker"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/retrieval-test", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法身份应 400，实际 %d", w.Code)
	}
}
