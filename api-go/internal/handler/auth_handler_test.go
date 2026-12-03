package handler_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/handler"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/service"
)

func newAuthRouter(t *testing.T) http.Handler {
	t.Helper()
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.Expire = time.Hour
	// 不连数据库：只验证参数校验与错误映射（DB 相关路径由集成环境覆盖）
	authSvc := service.NewAuthService(nil, cfg.JWT.Secret, cfg.JWT.Expire)
	return handler.NewRouter(&handler.Deps{Config: cfg, Log: zap.NewNop(), Auth: authSvc})
}

func TestRegister_RejectsShortPassword(t *testing.T) {
	router := newAuthRouter(t)
	body := `{"username":"customer01","password":"123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("弱密码应 400，实际 %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "密码至少 6 位") {
		t.Fatalf("错误信息应可操作，实际 %s", w.Body.String())
	}
}

func TestRegister_RejectsShortUsername(t *testing.T) {
	router := newAuthRouter(t)
	body := `{"username":"ab","password":"customer123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("用户名过短应 400，实际 %d", w.Code)
	}
}

func TestRegister_RequiresBody(t *testing.T) {
	router := newAuthRouter(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺少账号密码应 400，实际 %d", w.Code)
	}
}

func TestCustomerChat_RequiresLogin(t *testing.T) {
	router := newAuthRouter(t)
	body := `{"app_type":"customer","question":"怎么申请退款？"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/stream", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("客服端未登录应 401（AC-14），实际 %d: %s", w.Code, w.Body.String())
	}
}
