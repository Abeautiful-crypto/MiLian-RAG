package model

import "time"

// 会话端类型。
const (
	AppTypeCustomer = "customer"
	AppTypeStaff    = "staff"
)

// 消息角色。
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// 消息状态。
const (
	MessageOK          = "ok"
	MessageInterrupted = "interrupted"
	MessageFailed      = "failed"
)

// ChatSession 对应 chat_session。
type ChatSession struct {
	ID         uint64    `gorm:"column:id;primaryKey" json:"id"`
	SessionKey string    `gorm:"column:session_key" json:"session_id"`
	AppType    string    `gorm:"column:app_type" json:"app_type"`
	UserID     uint64    `gorm:"column:user_id" json:"user_id"`
	AnonID     string    `gorm:"column:anon_id" json:"-"`
	Title      string    `gorm:"column:title" json:"title"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at" json:"updated_at"`
}

// TableName 固定表名。
func (ChatSession) TableName() string { return "chat_session" }

// ChatMessage 对应 chat_message（(session_id, seq) 唯一）。
type ChatMessage struct {
	ID        uint64    `gorm:"column:id;primaryKey" json:"id"`
	SessionID uint64    `gorm:"column:session_id" json:"-"`
	Seq       int       `gorm:"column:seq" json:"seq"`
	Role      string    `gorm:"column:role" json:"role"`
	Content   string    `gorm:"column:content" json:"content"`
	RefsJSON  string    `gorm:"column:refs_json" json:"refs"`
	Status    string    `gorm:"column:status" json:"status"`
	Degraded  bool      `gorm:"column:degraded" json:"degraded"`
	Feedback  string    `gorm:"column:feedback" json:"feedback"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
}

// TableName 固定表名。
func (ChatMessage) TableName() string { return "chat_message" }
