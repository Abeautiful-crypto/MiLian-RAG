// Package response 统一响应结构与输出方法。
//
// 固定结构：{code, message, data, request_id}（铁律-13）。
package response

import (
	"github.com/gin-gonic/gin"

	"github.com/milian/rag/api-go/internal/pkg/errcode"
)

// RequestIDKey 是 gin.Context 中保存 request_id 的键，也是响应头名。
const RequestIDKey = "request_id"

// Body 是所有非 SSE 接口的响应体。
type Body struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"request_id"`
}

// RequestID 从上下文取 request_id（中间件写入）。
func RequestID(c *gin.Context) string {
	if v, ok := c.Get(RequestIDKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// OK 输出成功响应。
func OK(c *gin.Context, data any) {
	c.JSON(errcode.HTTPStatus(errcode.CodeOK), Body{
		Code:      errcode.CodeOK,
		Message:   "ok",
		Data:      data,
		RequestID: RequestID(c),
	})
}

// Fail 输出失败响应；message 为空时用默认文案。
func Fail(c *gin.Context, code int, message string) {
	if message == "" {
		message = errcode.DefaultMessage(code)
	}
	c.AbortWithStatusJSON(errcode.HTTPStatus(code), Body{
		Code:      code,
		Message:   message,
		Data:      nil,
		RequestID: RequestID(c),
	})
}

// Abort 输出失败响应但不覆盖已有 body（用于中间件）。
func Abort(c *gin.Context, code int, message string) {
	Fail(c, code, message)
}
