package model

import "time"

// AuditLog 对应 audit_log（管理端写操作必写，铁律-11）。
type AuditLog struct {
	ID         uint64    `gorm:"column:id;primaryKey" json:"id"`
	UserID     uint64    `gorm:"column:user_id" json:"user_id"`
	UserName   string    `gorm:"column:user_name" json:"user_name"`
	Action     string    `gorm:"column:action" json:"action"`
	TargetType string    `gorm:"column:target_type" json:"target_type"`
	TargetID   string    `gorm:"column:target_id" json:"target_id"`
	Detail     string    `gorm:"column:detail" json:"detail"`
	IP         string    `gorm:"column:ip" json:"ip"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 固定表名。
func (AuditLog) TableName() string { return "audit_log" }

// RetrievalLog 对应 retrieval_log（每次检索必写，含 blocked_ids）。
type RetrievalLog struct {
	ID           uint64    `gorm:"column:id;primaryKey" json:"id"`
	RequestID    string    `gorm:"column:request_id" json:"request_id"`
	SessionKey   string    `gorm:"column:session_key" json:"session_key"`
	AppType      string    `gorm:"column:app_type" json:"app_type"`
	UserID       uint64    `gorm:"column:user_id" json:"user_id"`
	AnonID       string    `gorm:"column:anon_id" json:"anon_id"`
	Query        string    `gorm:"column:query" json:"query"`
	FilterExpr   string    `gorm:"column:filter_expr" json:"filter_expr"`
	RecallIDs    string    `gorm:"column:recall_ids" json:"recall_ids"`
	RerankIDs    string    `gorm:"column:rerank_ids" json:"rerank_ids"`
	BlockedIDs   string    `gorm:"column:blocked_ids" json:"blocked_ids"`
	RecallCount  int       `gorm:"column:recall_count" json:"recall_count"`
	RerankCount  int       `gorm:"column:rerank_count" json:"rerank_count"`
	BlockedCount int       `gorm:"column:blocked_count" json:"blocked_count"`
	TopScore     float64   `gorm:"column:top_score" json:"top_score"`
	Degraded     bool      `gorm:"column:degraded" json:"degraded"`
	LatencyMS    int       `gorm:"column:latency_ms" json:"latency_ms"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 固定表名。
func (RetrievalLog) TableName() string { return "retrieval_log" }
