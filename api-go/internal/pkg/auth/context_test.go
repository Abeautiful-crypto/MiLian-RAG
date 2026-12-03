package auth_test

import (
	"context"
	"testing"

	"github.com/milian/rag/api-go/internal/pkg/auth"
)

func TestFromContext_NilWhenMissing(t *testing.T) {
	if id := auth.FromContext(context.Background()); id != nil {
		t.Fatal("空 context 不应有身份")
	}
}

func TestIdentity_RoundTrip(t *testing.T) {
	want := &auth.Identity{UserID: 3, UserName: "李四", Role: auth.RoleStaff, DeptID: 2, LoggedIn: true}
	ctx := auth.WithContext(context.Background(), want)
	got := auth.FromContext(ctx)
	if got == nil || got.UserID != 3 || got.DeptID != 2 || got.Role != auth.RoleStaff {
		t.Fatalf("身份读写不一致: %+v", got)
	}
}

func TestIdentity_Permissions(t *testing.T) {
	cases := []struct {
		name     string
		id       *auth.Identity
		isAdmin  bool
		canWrite bool
	}{
		{"nil", nil, false, false},
		{"anonymous", &auth.Identity{LoggedIn: false}, false, false},
		{"staff", &auth.Identity{LoggedIn: true, Role: auth.RoleStaff}, false, false},
		{"editor", &auth.Identity{LoggedIn: true, Role: auth.RoleEditor}, false, true},
		{"admin", &auth.Identity{LoggedIn: true, Role: auth.RoleAdmin}, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.id.IsAdmin(); got != tc.isAdmin {
				t.Fatalf("IsAdmin 期望 %v，实际 %v", tc.isAdmin, got)
			}
			if got := tc.id.CanWrite(); got != tc.canWrite {
				t.Fatalf("CanWrite 期望 %v，实际 %v", tc.canWrite, got)
			}
		})
	}
}
