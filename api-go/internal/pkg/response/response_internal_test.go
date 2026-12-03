package response_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
)

func init() { gin.SetMode(gin.TestMode) }

func TestRequestID_EmptyWhenUnset(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if got := response.RequestID(c); got != "" {
		t.Fatalf("未设置时应返回空串，实际 %q", got)
	}
}

func TestFail_UsesCustomMessage(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	response.Fail(c, errcode.CodeConflict, "状态不允许流转")

	var body response.Body
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.Message != "状态不允许流转" {
		t.Fatalf("自定义 message 未生效: %q", body.Message)
	}
	if body.Data != nil {
		t.Fatalf("失败响应 data 必须为 null，实际 %v", body.Data)
	}
}
