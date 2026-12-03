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
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
	"github.com/milian/rag/api-go/internal/pkg/response"
	"github.com/milian/rag/api-go/internal/service"
)

type fakeKBSvc struct {
	createErr error
	createRes *service.CreateDocumentResult
}

func (f *fakeKBSvc) Create(_ context.Context, input service.CreateDocumentInput, _ *auth.Identity) (*service.CreateDocumentResult, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	if input.Scope != model.ScopePublic && input.KbType == model.KbService {
		return nil, service.ErrScopeLocked
	}
	return f.createRes, nil
}

func (f *fakeKBSvc) Update(context.Context, uint64, service.UpdateDocumentInput, *auth.Identity) (*service.CreateDocumentResult, error) {
	return nil, service.ErrDocNotFound
}

func (f *fakeKBSvc) Delete(context.Context, uint64, *auth.Identity) error { return nil }

func (f *fakeKBSvc) Get(context.Context, uint64) (*model.Document, error) {
	return nil, service.ErrDocNotFound
}

func (f *fakeKBSvc) List(context.Context, service.ListFilter) ([]model.Document, int64, error) {
	return nil, 0, nil
}

func (f *fakeKBSvc) Chunks(context.Context, uint64) ([]model.Chunk, error) { return nil, nil }

func (f *fakeKBSvc) Categories(context.Context, string) ([]model.Category, error) { return nil, nil }

func newTestRouter(kb handler.KBService) http.Handler {
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.Expire = time.Hour
	return handler.NewRouter(&handler.Deps{Config: cfg, Log: zap.NewNop(), KB: kb})
}

func adminToken(t *testing.T) string {
	t.Helper()
	token, err := jwtx.Sign("test-secret", jwtx.Claims{UserID: 1, Role: auth.RoleAdmin, UserName: "管理员"}, time.Hour)
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	return token
}

func TestKbCreate_HandlerScopeLockedReturns400(t *testing.T) {
	router := newTestRouter(&fakeKBSvc{createRes: &service.CreateDocumentResult{ID: 1}})
	body := `{"title":"客服FAQ","kb_type":"service","scope":"staff","content":"内容"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kb/documents", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken(t))

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("客服库越界 scope 应 400，实际 %d: %s", w.Code, w.Body.String())
	}
	var parsed response.Body
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	if parsed.Code != 40001 {
		t.Fatalf("业务码应为 40001，实际 %d", parsed.Code)
	}
}

func TestKbCreate_HandlerSuccess(t *testing.T) {
	router := newTestRouter(&fakeKBSvc{createRes: &service.CreateDocumentResult{ID: 7, Status: "待处理", TaskID: 3}})
	body := `{"title":"员工手册","kb_type":"handbook","scope":"staff","content":"年假规定"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kb/documents", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken(t))

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("合法请求应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var parsed struct {
		Code int `json:"code"`
		Data struct {
			ID     uint64 `json:"id"`
			TaskID uint64 `json:"task_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &parsed)
	if parsed.Code != 0 || parsed.Data.ID != 7 || parsed.Data.TaskID != 3 {
		t.Fatalf("响应数据不符合契约: %+v", parsed)
	}
}

func TestKbCreate_HandlerUnauthorized(t *testing.T) {
	router := newTestRouter(&fakeKBSvc{createRes: &service.CreateDocumentResult{ID: 1}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kb/documents", bytes.NewBufferString(`{"title":"x"}`))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("未登录写操作必须 401，实际 %d", w.Code)
	}
}

func TestScopeLock_HandlerListRequiresKbType(t *testing.T) {
	router := newTestRouter(&fakeKBSvc{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/kb/documents", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken(t))

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺 kb_type 应 400，实际 %d", w.Code)
	}
}

func TestScopeLock_StaffForbidden(t *testing.T) {
	router := newTestRouter(&fakeKBSvc{})
	token, _ := jwtx.Sign("test-secret", jwtx.Claims{UserID: 5, Role: auth.RoleStaff}, time.Hour)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/kb/documents?kb_type=handbook", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("staff 不得访问管理端条目接口，实际 %d", w.Code)
	}
}
