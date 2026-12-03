package jwtx_test

import (
	"testing"
	"time"

	"github.com/milian/rag/api-go/internal/pkg/jwtx"
)

const secret = "unit-test-secret"

func TestSign_RequiresSecret(t *testing.T) {
	if _, err := jwtx.Sign("", jwtx.Claims{UserID: 1, Role: "admin"}, time.Hour); err == nil {
		t.Fatal("空密钥必须报错")
	}
}

func TestParse_ExpiredTokenRejected(t *testing.T) {
	token, err := jwtx.Sign(secret, jwtx.Claims{UserID: 1, Role: "admin"}, -time.Second)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	if _, err := jwtx.Parse(secret, token); err == nil {
		t.Fatal("过期 Token 必须拒绝")
	}
}

func TestParse_MissingIdentityRejected(t *testing.T) {
	token, err := jwtx.Sign(secret, jwtx.Claims{Role: "admin"}, time.Hour)
	if err != nil {
		t.Fatalf("签发失败: %v", err)
	}
	if _, err := jwtx.Parse(secret, token); err == nil {
		t.Fatal("缺少 user_id 的 Token 必须拒绝")
	}
}

func TestParse_GarbageRejected(t *testing.T) {
	if _, err := jwtx.Parse(secret, "not-a-token"); err == nil {
		t.Fatal("非法 Token 必须拒绝")
	}
}
