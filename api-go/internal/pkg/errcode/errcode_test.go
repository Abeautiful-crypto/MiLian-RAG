package errcode_test

import (
	"net/http"
	"testing"

	"github.com/milian/rag/api-go/internal/pkg/errcode"
)

func TestHTTPStatus_MapsEveryBusinessCode(t *testing.T) {
	cases := []struct {
		code int
		want int
	}{
		{errcode.CodeOK, http.StatusOK},
		{errcode.CodeBadRequest, http.StatusBadRequest},
		{errcode.CodeUnauthorized, http.StatusUnauthorized},
		{errcode.CodeForbidden, http.StatusForbidden},
		{errcode.CodeNotFound, http.StatusNotFound},
		{errcode.CodeConflict, http.StatusConflict},
		{errcode.CodeTooMany, http.StatusTooManyRequests},
		{errcode.CodeInternal, http.StatusInternalServerError},
		{99999, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		if got := errcode.HTTPStatus(tc.code); got != tc.want {
			t.Fatalf("业务码 %d 期望 HTTP %d，实际 %d", tc.code, tc.want, got)
		}
	}
}

func TestDefaultMessage_ForbiddenDoesNotLeak(t *testing.T) {
	if msg := errcode.DefaultMessage(errcode.CodeForbidden); msg != "无权访问" {
		t.Fatalf("403 文案必须中性，实际 %q", msg)
	}
	if msg := errcode.DefaultMessage(errcode.CodeNotFound); msg == "" {
		t.Fatal("404 必须有文案")
	}
}
