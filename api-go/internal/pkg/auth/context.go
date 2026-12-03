// Package auth 保存请求身份。身份只能由中间件写入，业务层只读。
package auth

import "context"

// 角色常量（禁止魔法字符串）。
const (
	RoleAdmin  = "admin"
	RoleEditor = "editor"
	RoleStaff  = "staff"
	// RoleCustomer 是 C 端客户账号（客服 H5 注册所得），只能访问 service+public。
	RoleCustomer = "customer"
)

// 应用类型（三端身份）。
const (
	AppCustomer = "customer"
	AppStaff    = "staff"
	AppAdmin    = "admin"
)

// Identity 是当前请求的调用者身份。
type Identity struct {
	UserID   uint64
	UserName string
	Role     string
	DeptID   uint64
	// LoggedIn=false 表示匿名（只可能是客服 H5）。
	LoggedIn bool
	AppType  string
	AnonID   string
}

// IsAdmin 判断是否管理员。
func (i *Identity) IsAdmin() bool { return i != nil && i.LoggedIn && i.Role == RoleAdmin }

// CanWrite 判断是否具备管理端写权限。
func (i *Identity) CanWrite() bool {
	return i != nil && i.LoggedIn && (i.Role == RoleAdmin || i.Role == RoleEditor)
}

type ctxKey struct{}

// WithContext 把身份写入 context。
func WithContext(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext 读取身份；不存在返回 nil。
func FromContext(ctx context.Context) *Identity {
	id, _ := ctx.Value(ctxKey{}).(*Identity)
	return id
}
