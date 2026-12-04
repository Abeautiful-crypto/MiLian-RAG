// Package model 定义 GORM 模型与领域状态机。
package model

import "time"

// 账号分表（v1.6）：sys_user 只放内部管理员/编辑，员工与客户各一张表。
// 三表 id 段：sys_user 1~9999、sys_customer 100000+、sys_staff 200000+；
// 历史账号保留原 id（16/17/18），chat_session.user_id 无需迁移。

// User 对应 sys_user（admin / editor）。
type User struct {
	ID           uint64     `gorm:"column:id;primaryKey"`
	Username     string     `gorm:"column:username"`
	PasswordHash string     `gorm:"column:password_hash"`
	DisplayName  string     `gorm:"column:display_name"`
	Role         string     `gorm:"column:role"`
	DeptID       uint64     `gorm:"column:dept_id"`
	Status       int8       `gorm:"column:status"`
	LastLoginAt  *time.Time `gorm:"column:last_login_at"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

// TableName 固定表名。
func (User) TableName() string { return "sys_user" }

// Staff 对应 sys_staff（员工；客服中心部门 dept_id=5 可兼坐席）。
type Staff struct {
	ID           uint64     `gorm:"column:id;primaryKey"`
	Username     string     `gorm:"column:username"`
	PasswordHash string     `gorm:"column:password_hash"`
	DisplayName  string     `gorm:"column:display_name"`
	DeptID       uint64     `gorm:"column:dept_id"`
	Status       int8       `gorm:"column:status"`
	LastLoginAt  *time.Time `gorm:"column:last_login_at"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

// TableName 固定表名。
func (Staff) TableName() string { return "sys_staff" }

// Customer 对应 sys_customer（C 端客户，注册接口写入此表）。
type Customer struct {
	ID           uint64     `gorm:"column:id;primaryKey"`
	Username     string     `gorm:"column:username"`
	PasswordHash string     `gorm:"column:password_hash"`
	DisplayName  string     `gorm:"column:display_name"`
	Status       int8       `gorm:"column:status"`
	LastLoginAt  *time.Time `gorm:"column:last_login_at"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

// TableName 固定表名。
func (Customer) TableName() string { return "sys_customer" }

// Dept 对应 sys_dept。
type Dept struct {
	ID        uint64    `gorm:"column:id;primaryKey"`
	Name      string    `gorm:"column:name"`
	ParentID  uint64    `gorm:"column:parent_id"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// TableName 固定表名。
func (Dept) TableName() string { return "sys_dept" }
