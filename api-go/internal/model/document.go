package model

import (
	"time"
)

// 知识库类型。
const (
	KbService  = "service"
	KbHandbook = "handbook"
	KbWork     = "work"
)

// 可见范围。
const (
	ScopePublic       = "public"
	ScopeStaff        = "staff"
	ScopeConfidential = "confidential"
)

// Document 对应 kb_document。
type Document struct {
	ID             uint64     `gorm:"column:id;primaryKey" json:"id"`
	KbType         string     `gorm:"column:kb_type" json:"kb_type"`
	Title          string     `gorm:"column:title" json:"title"`
	CategoryID     uint64     `gorm:"column:category_id" json:"category_id"`
	Scope          string     `gorm:"column:scope" json:"scope"`
	DeptID         uint64     `gorm:"column:dept_id" json:"dept_id"`
	Status         Status     `gorm:"column:status" json:"status"`
	CurrentVersion string     `gorm:"column:current_version" json:"current_version"`
	FileName       string     `gorm:"column:file_name" json:"file_name"`
	FilePath       string     `gorm:"column:file_path" json:"-"`
	FileSize       int64      `gorm:"column:file_size" json:"file_size"`
	Mime           string     `gorm:"column:mime" json:"mime"`
	Content        string     `gorm:"column:content" json:"-"`
	ChunkCount     int        `gorm:"column:chunk_count" json:"chunk_count"`
	CreatedBy      uint64     `gorm:"column:created_by" json:"created_by"`
	DeletedAt      *time.Time `gorm:"column:deleted_at" json:"-"`
	CreatedAt      time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 固定表名。
func (Document) TableName() string { return "kb_document" }

// ValidateKbType 校验知识库类型。
func ValidateKbType(kbType string) bool {
	return kbType == KbService || kbType == KbHandbook || kbType == KbWork
}

// ValidateScope 校验可见范围。
func ValidateScope(scope string) bool {
	return scope == ScopePublic || scope == ScopeStaff || scope == ScopeConfidential
}

// ScopeLocked 判断某知识库是否锁定可见范围（客服库只能 public，对应 AC-13）。
func ScopeLocked(kbType string) bool { return kbType == KbService }
