package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/milian/rag/api-go/internal/middleware"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
)

const testSecret = "test-secret"

func init() { gin.SetMode(gin.TestMode) }

func signToken(t *testing.T, role string, ttl time.Duration) string {
	t.Helper()
	token, err := jwtx.Sign(testSecret, jwtx.Claims{
		UserID:   7,
		UserName: "张三",
		Role:     role,
		DeptID:   2,
	}, ttl)
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	return token
}

func newAuthedRouter(role ...string) *gin.Engine {
	r := gin.New()
	r.GET("/protected", middleware.Auth(testSecret), func(c *gin.Context) {
		id := auth.FromContext(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{
			"user_id": id.UserID,
			"role":    id.Role,
			"dept_id": id.DeptID,
			"logged":  id.LoggedIn,
		})
	})
	if len(role) > 0 {
		r.GET("/admin", middleware.Auth(testSecret), middleware.RequireRole(role...), func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})
	}
	return r
}

func TestAuth_NoTokenReturns401(t *testing.T) {
	w := httptest.NewRecorder()
	newAuthedRouter().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/protected", nil))

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("无 Token 应返回 401，实际 %d", w.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["message"] == "" || body["code"].(float64) != 40101 {
		t.Fatalf("401 响应不符合契约: %v", body)
	}
}

func TestAuth_TamperedTokenReturns401(t *testing.T) {
	token := signToken(t, auth.RoleAdmin, time.Hour)
	tampered := token[:len(token)-4] + "abcd"

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tampered)
	newAuthedRouter().ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("篡改 Token 应返回 401，实际 %d", w.Code)
	}
}

func TestAuth_ExpiredTokenReturns401(t *testing.T) {
	token := signToken(t, auth.RoleAdmin, -time.Minute)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	newAuthedRouter().ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("过期 Token 应返回 401，实际 %d", w.Code)
	}
}

func TestAuth_ValidTokenInjectsIdentity(t *testing.T) {
	token := signToken(t, auth.RoleStaff, time.Hour)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	newAuthedRouter().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("合法 Token 应通过，实际 %d", w.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["user_id"].(float64) != 7 || body["role"] != auth.RoleStaff || body["dept_id"].(float64) != 2 {
		t.Fatalf("身份注入不完整: %v", body)
	}
}

func TestRBAC_NonAdminForbidden(t *testing.T) {
	token := signToken(t, auth.RoleStaff, time.Hour)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	newAuthedRouter(auth.RoleAdmin).ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("非 admin 访问 admin 接口应 403，实际 %d", w.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["message"] != "无权访问" {
		t.Fatalf("403 文案不得泄露资源: %v", body["message"])
	}
}

func TestRBAC_AdminAllowed(t *testing.T) {
	token := signToken(t, auth.RoleAdmin, time.Hour)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	newAuthedRouter(auth.RoleAdmin).ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("admin 应可访问，实际 %d", w.Code)
	}
}

func TestJWT_SignAndParseRoundTrip(t *testing.T) {
	token, err := jwtx.Sign(testSecret, jwtx.Claims{UserID: 9, Role: auth.RoleEditor, DeptID: 3}, time.Hour)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	claims, err := jwtx.Parse(testSecret, token)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if claims.UserID != 9 || claims.Role != auth.RoleEditor || claims.DeptID != 3 {
		t.Fatalf("claims 不一致: %+v", claims)
	}
	if _, err := jwtx.Parse("other-secret", token); err == nil {
		t.Fatal("换密钥后必须解析失败")
	}
}

func TestOptionalAuth_AnonymousCustomer(t *testing.T) {
	r := gin.New()
	r.GET("/chat", middleware.OptionalAuth(testSecret), func(c *gin.Context) {
		id := auth.FromContext(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"logged": id.LoggedIn, "app_type": id.AppType, "anon_id": id.AnonID})
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/chat", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("客服端匿名应放行，实际 %d", w.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["logged"].(bool) {
		t.Fatal("无 Token 时不应标记为已登录")
	}
	if body["app_type"] != auth.AppCustomer {
		t.Fatalf("匿名默认应为 customer，实际 %v", body["app_type"])
	}
	if body["anon_id"] == "" {
		t.Fatal("匿名请求必须有 anon_id")
	}
}
