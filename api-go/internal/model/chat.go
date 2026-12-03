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
	// RoleAgent 是人工坐席回复（与机器人消息视觉区分）。
	RoleAgent = "agent"
)

// 消息状态。
const (
	MessageOK          = "ok"
	MessageInterrupted = "interrupted"
	MessageFailed      = "failed"
)

// 会话转人工状态（状态机：bot → agent_waiting → agent_chatting → bot | closed）。
const (
	SessionBot      = "bot"
	SessionWaiting  = "agent_waiting"
	SessionChatting = "agent_chatting"
	SessionClosed   = "closed"
)

// 转人工分配状态。
const (
	AssignWaiting  = "waiting"
	AssignAssigned = "assigned"
	AssignClosed   = "closed"
)

// 转人工原因。
const (
	HandoffUnresolved  = "unresolved"
	HandoffUserRequest = "user_request"
	HandoffTimeout     = "timeout"
)

// ChatAssign 对应 chat_assign（排队与分配）。
type ChatAssign struct {
	ID         uint64     `gorm:"column:id;primaryKey" json:"id"`
	SessionID  uint64     `gorm:"column:session_id" json:"session_id"`
	SeatID     uint64     `gorm:"column:seat_id" json:"seat_id"`
	Status     string     `gorm:"column:status" json:"status"`
	Reason     string     `gorm:"column:reason" json:"reason"`
	Priority   int8       `gorm:"column:priority" json:"priority"`
	Summary    string     `gorm:"column:summary" json:"summary"`
	Resolution string     `gorm:"column:resolution" json:"resolution"`
	QueuedAt   time.Time  `gorm:"column:queued_at" json:"queued_at"`
	AssignedAt *time.Time `gorm:"column:assigned_at" json:"assigned_at"`
	ClosedAt   *time.Time `gorm:"column:closed_at" json:"closed_at"`
}

// TableName 固定表名。
func (ChatAssign) TableName() string { return "chat_assign" }

// ChatSession 对应 chat_session。
type ChatSession struct {
	ID         uint64    `gorm:"column:id;primaryKey" json:"id"`
	SessionKey string    `gorm:"column:session_key" json:"session_id"`
	AppType    string    `gorm:"column:app_type" json:"app_type"`
	UserID     uint64    `gorm:"column:user_id" json:"user_id"`
	AnonID     string    `gorm:"column:anon_id" json:"-"`
	Title      string    `gorm:"column:title" json:"title"`
	Status     string    `gorm:"column:status" json:"status"`
	SeatID     uint64    `gorm:"column:seat_id" json:"seat_id"`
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
