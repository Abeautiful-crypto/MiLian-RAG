// Package errcode 定义全局业务错误码与 HTTP 状态映射（铁律-13）。
package errcode

import "net/http"

// 业务错误码：HTTP 状态与业务码分离，前端按 code 判断语义。
const (
	CodeOK           = 0
	CodeBadRequest   = 40001
	CodeUnauthorized = 40101
	CodeForbidden    = 40301
	CodeNotFound     = 40401
	CodeConflict     = 40901
	CodeTooMany      = 42901
	CodeInternal     = 50001
)

// HTTPStatus 把业务码映射为 HTTP 状态码。
func HTTPStatus(code int) int {
	switch code {
	case CodeOK:
		return http.StatusOK
	case CodeBadRequest:
		return http.StatusBadRequest
	case CodeUnauthorized:
		return http.StatusUnauthorized
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	case CodeConflict:
		return http.StatusConflict
	case CodeTooMany:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// DefaultMessage 返回固定文案。403 不泄露资源是否存在（铁律-13）。
func DefaultMessage(code int) string {
	switch code {
	case CodeBadRequest:
		return "请求参数不合法"
	case CodeUnauthorized:
		return "登录已失效，请重新登录"
	case CodeForbidden:
		return "无权访问"
	case CodeNotFound:
		return "资源不存在"
	case CodeConflict:
		return "当前状态不允许该操作"
	case CodeTooMany:
		return "操作过于频繁，请稍后重试"
	case CodeInternal:
		return "服务暂时不可用，请稍后重试"
	default:
		return "ok"
	}
}
