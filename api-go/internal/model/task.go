package model

import "time"

// Task 对应 kb_task。
type Task struct {
	ID         uint64    `gorm:"column:id;primaryKey" json:"id"`
	DocID      uint64    `gorm:"column:doc_id" json:"doc_id"`
	DocVersion string    `gorm:"column:doc_version" json:"doc_version"`
	Status     Status    `gorm:"column:status" json:"status"`
	Progress   int       `gorm:"column:progress" json:"progress"`
	Strategy   string    `gorm:"column:strategy" json:"strategy"`
	ParamsJSON string    `gorm:"column:params_json" json:"-"`
	ErrorMsg   string    `gorm:"column:error_msg" json:"error_msg"`
	RetryCount int       `gorm:"column:retry_count" json:"retry_count"`
	CreatedBy  uint64    `gorm:"column:created_by" json:"created_by"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 固定表名。
func (Task) TableName() string { return "kb_task" }

// IsActive 判断是否占用"活跃任务"唯一槽位。
func (t *Task) IsActive() bool {
	return t.Status == StatusPending || t.Status == StatusRunning
}

// ProgressParsing / ProgressSplitting / ProgressEmbedding / ProgressDone 与 python-service.md §9 对齐。
const (
	ProgressParsing   = 10
	ProgressSplitting = 30
	ProgressEmbedding = 80
	ProgressDone      = 100
)

// Chunk 对应 kb_chunk（原文备份，引用与巡检用）。
type Chunk struct {
	ID          uint64    `gorm:"column:id;primaryKey" json:"id"`
	ChunkID     string    `gorm:"column:chunk_id" json:"chunk_id"`
	DocID       uint64    `gorm:"column:doc_id" json:"doc_id"`
	DocVersion  string    `gorm:"column:doc_version" json:"doc_version"`
	Seq         int       `gorm:"column:seq" json:"seq"`
	Content     string    `gorm:"column:content" json:"content"`
	SectionPath string    `gorm:"column:section_path" json:"section_path"`
	TokenCount  int       `gorm:"column:token_count" json:"token_count"`
	IsImageText bool      `gorm:"column:is_image_text" json:"is_image_text"`
	IsActive    bool      `gorm:"column:is_active" json:"is_active"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 固定表名。
func (Chunk) TableName() string { return "kb_chunk" }

// Category 对应 kb_category。
type Category struct {
	ID       uint64 `gorm:"column:id;primaryKey" json:"id"`
	KbType   string `gorm:"column:kb_type" json:"kb_type"`
	Name     string `gorm:"column:name" json:"name"`
	ParentID uint64 `gorm:"column:parent_id" json:"parent_id"`
	Sort     int    `gorm:"column:sort" json:"sort"`
}

// TableName 固定表名。
func (Category) TableName() string { return "kb_category" }
