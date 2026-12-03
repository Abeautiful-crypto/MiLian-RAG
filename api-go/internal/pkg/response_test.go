package pkg_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/middleware"
	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
)

func init() { gin.SetMode(gin.TestMode) }

func TestResponse_OKShape(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(response.RequestIDKey, "rid-123")

	response.OK(c, gin.H{"hello": "world"})

	if w.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if body["code"].(float64) != 0 || body["message"] != "ok" || body["request_id"] != "rid-123" {
		t.Fatalf("统一响应结构不符合契约: %v", body)
	}
	if _, ok := body["data"]; !ok {
		t.Fatal("响应缺少 data 字段")
	}
}

func TestResponse_FailStatusMatrix(t *testing.T) {
	cases := []struct {
		name       string
		code       int
		wantStatus int
	}{
		{"bad_request", errcode.CodeBadRequest, http.StatusBadRequest},
		{"unauthorized", errcode.CodeUnauthorized, http.StatusUnauthorized},
		{"forbidden", errcode.CodeForbidden, http.StatusForbidden},
		{"not_found", errcode.CodeNotFound, http.StatusNotFound},
		{"conflict", errcode.CodeConflict, http.StatusConflict},
		{"too_many", errcode.CodeTooMany, http.StatusTooManyRequests},
		{"internal", errcode.CodeInternal, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set(response.RequestIDKey, "rid-"+tc.name)

			response.Fail(c, tc.code, "")

			if w.Code != tc.wantStatus {
				t.Fatalf("code=%d 期望 HTTP %d，实际 %d", tc.code, tc.wantStatus, w.Code)
			}
			var body response.Body
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("响应不是合法 JSON: %v", err)
			}
			if body.Code != tc.code || body.Message == "" || body.RequestID == "" {
				t.Fatalf("失败响应不符合契约: %+v", body)
			}
		})
	}
}

func TestResponse_ForbiddenDoesNotLeakResource(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	response.Fail(c, errcode.CodeForbidden, "")

	var body response.Body
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.Message != "无权访问" {
		t.Fatalf("403 文案不得泄露资源信息，实际 %q", body.Message)
	}
}

func TestRecovery_PanicReturns500WithRequestID(t *testing.T) {
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.Recovery(zap.NewNop()))
	r.GET("/boom", func(c *gin.Context) { panic("kaboom") })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("panic 应返回 500，实际 %d", w.Code)
	}
	var body response.Body
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if body.Code != errcode.CodeInternal || body.RequestID == "" {
		t.Fatalf("panic 响应必须为 50001 且带 request_id: %+v", body)
	}
}

func TestRequestID_PropagatesInboundHeader(t *testing.T) {
	r := gin.New()
	r.Use(middleware.RequestID())
	r.GET("/x", func(c *gin.Context) { response.OK(c, nil) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(middleware.HeaderRequestID, "inbound-rid")
	r.ServeHTTP(w, req)

	var body response.Body
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.RequestID != "inbound-rid" {
		t.Fatalf("应透传入站 request_id，实际 %q", body.RequestID)
	}
	if w.Header().Get(middleware.HeaderRequestID) != "inbound-rid" {
		t.Fatal("响应头应回写 request_id")
	}
}
