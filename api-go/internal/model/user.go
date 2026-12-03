// Package model 定义 GORM 模型与领域状态机。
package model

import "time"

// User 对应 sys_user。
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

// Dept 对应 sys_dept。
type Dept struct {
	ID        uint64    `gorm:"column:id;primaryKey"`
	Name      string    `gorm:"column:name"`
	ParentID  uint64    `gorm:"column:parent_id"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// TableName 固定表名。
func (Dept) TableName() string { return "sys_dept" }
