package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/model"
)

// 转人工相关错误。
var (
	ErrInvalidTransition = errors.New("当前会话状态不允许该操作")
	ErrAssignNotFound    = errors.New("排队记录不存在")
	ErrAlreadyInService  = errors.New("已有坐席正在服务")
	ErrEmptyReply        = errors.New("回复内容不能为空")
)

// allowedTransitions 是唯一合法的状态迁移表，其余一律拒绝（constraints.md §转人工铁律 1）。
var allowedTransitions = map[string]map[string]bool{
	model.SessionBot: {
		model.SessionWaiting: true,
		model.SessionClosed:  true,
	},
	model.SessionWaiting: {
		model.SessionChatting: true,
		model.SessionClosed:   true,
	},
	model.SessionChatting: {
		model.SessionBot:    true, // 坐席结束"当轮"，回到机器人优先
		model.SessionClosed: true,
	},
	model.SessionClosed: {},
}

// CanTransition 判断会话状态是否允许迁移。
func CanTransition(from, to string) bool {
	targets, ok := allowedTransitions[from]
	if !ok {
		return false
	}
	return targets[to]
}

// HandoffTicket 是排队票据（返回给用户/坐席）。
type HandoffTicket struct {
	AssignID      uint64 `json:"assign_id"`
	SessionID     uint64 `json:"session_id"`
	Status        string `json:"status"`
	Reason        string `json:"reason"`
	Priority      int8   `json:"priority"`
	QueuePosition int    `json:"queue_position"`
}

// HandoffRepository 是转人工持久化接口。
type HandoffRepository interface {
	GetSession(ctx context.Context, id uint64) (*model.ChatSession, error)
	UpdateSession(ctx context.Context, id uint64, status string, seatID uint64) error
	FindActiveAssign(ctx context.Context, sessionID uint64) (*model.ChatAssign, error)
	GetAssign(ctx context.Context, id uint64) (*model.ChatAssign, error)
	CreateAssign(ctx context.Context, assign *model.ChatAssign) error
	UpdateAssign(ctx context.Context, id uint64, fields map[string]any) error
	CountWaitingBefore(ctx context.Context, priority int8, queuedAt time.Time) (int, error)
}

// QueueItem 是待接入队列项。
type QueueItem struct {
	AssignID     uint64    `json:"assign_id"`
	SessionID    uint64    `json:"session_id"`
	SessionKey   string    `json:"session_key"`
	CustomerName string    `json:"customer_name"`
	AppType      string    `json:"app_type"`
	Title        string    `json:"title"`
	Reason       string    `json:"reason"`
	Priority     int8      `json:"priority"`
	QueuedAt     time.Time `json:"queued_at"`
	WaitSeconds  int       `json:"wait_seconds"`
}

// QueueLister 由 repository 实现（队列联表查询）。
type QueueLister interface {
	ListQueue(ctx context.Context, limit int) ([]QueueRow, error)
}

// QueueRow 是队列查询结果（gorm tag 供 Raw Scan 映射列名）。
type QueueRow struct {
	AssignID     uint64    `gorm:"column:assign_id"`
	SessionID    uint64    `gorm:"column:session_id"`
	SessionKey   string    `gorm:"column:session_key"`
	CustomerName string    `gorm:"column:customer_name"`
	AppType      string    `gorm:"column:app_type"`
	Title        string    `gorm:"column:title"`
	Reason       string    `gorm:"column:reason"`
	Priority     int8      `gorm:"column:priority"`
	QueuedAt     time.Time `gorm:"column:queued_at"`
}

// MessageStore 是坐席消息读写（由 ChatRepo 实现）。
type MessageStore interface {
	AppendMessage(ctx context.Context, sessionID uint64, role, content, refsJSON, status string, degraded bool) (*model.ChatMessage, error)
	ListMessages(ctx context.Context, sessionKey string) ([]model.ChatMessage, error)
}

// HandoffService 是转人工状态机（所有迁移只能走这里）。
type HandoffService struct {
	repo     HandoffRepository
	queue    QueueLister
	messages MessageStore
	log      *zap.Logger
}

// NewHandoffService 构造。
func NewHandoffService(repo HandoffRepository, log *zap.Logger) *HandoffService {
	if log == nil {
		log = zap.NewNop()
	}
	return &HandoffService{repo: repo, log: log}
}

// WithQueue 注入队列查询能力（坐席工作台）。
func (s *HandoffService) WithQueue(queue QueueLister) *HandoffService {
	s.queue = queue
	return s
}

// WithMessages 注入消息读写能力（坐席回复落 chat_message）。
func (s *HandoffService) WithMessages(store MessageStore) *HandoffService {
	s.messages = store
	return s
}

// Queue 返回待接入队列（优先级高的在前，附等待秒数）。
func (s *HandoffService) Queue(ctx context.Context, limit int) ([]QueueItem, error) {
	if s.queue == nil {
		return nil, errors.New("队列未配置")
	}
	rows, err := s.queue.ListQueue(ctx, limit)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	items := make([]QueueItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, QueueItem{
			AssignID:     row.AssignID,
			SessionID:    row.SessionID,
			SessionKey:   row.SessionKey,
			CustomerName: row.CustomerName,
			AppType:      row.AppType,
			Title:        row.Title,
			Reason:       row.Reason,
			Priority:     row.Priority,
			QueuedAt:     row.QueuedAt,
			WaitSeconds:  int(now.Sub(row.QueuedAt).Seconds()),
		})
	}
	return items, nil
}

// Reply 坐席回复：必须是本人接入且会话处于 agent_chatting。
func (s *HandoffService) Reply(ctx context.Context, sessionID, seatID uint64, content string) (*model.ChatMessage, error) {
	if strings.TrimSpace(content) == "" {
		return nil, ErrEmptyReply
	}
	if s.messages == nil {
		return nil, errors.New("消息存储未配置")
	}
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, ErrSessionDenied
	}
	if session.Status != model.SessionChatting || session.SeatID != seatID {
		return nil, ErrSessionDenied
	}
	return s.messages.AppendMessage(ctx, sessionID, model.RoleAgent, strings.TrimSpace(content), "[]", model.MessageOK, false)
}

// SessionMessages 坐席查看会话消息（只允许本人接入的会话）。
func (s *HandoffService) SessionMessages(ctx context.Context, sessionID, seatID uint64) ([]model.ChatMessage, error) {
	if s.messages == nil {
		return nil, errors.New("消息存储未配置")
	}
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, ErrSessionDenied
	}
	if session.Status == model.SessionChatting && session.SeatID != seatID {
		return nil, ErrSessionDenied
	}
	return s.messages.ListMessages(ctx, session.SessionKey)
}

// Request 触发转人工（幂等：已有等待/接入记录时返回同一票据）。
func (s *HandoffService) Request(ctx context.Context, sessionID uint64, reason string, priority int8) (*HandoffTicket, error) {
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, ErrSessionDenied
	}
	if session.Status == model.SessionChatting {
		return nil, ErrAlreadyInService
	}
	if session.Status == model.SessionClosed {
		return nil, ErrInvalidTransition
	}
	if reason == "" {
		reason = model.HandoffUnresolved
	}
	if priority < 0 || priority > 2 {
		priority = 1
	}

	// 幂等：同一会话已有进行中的排队/接入，直接返回
	if existing, err := s.repo.FindActiveAssign(ctx, sessionID); err == nil && existing != nil {
		position := 1
		if ahead, err := s.repo.CountWaitingBefore(ctx, existing.Priority, existing.QueuedAt); err == nil {
			position = ahead + 1
		}
		return &HandoffTicket{
			AssignID:      existing.ID,
			SessionID:     sessionID,
			Status:        existing.Status,
			Reason:        existing.Reason,
			Priority:      existing.Priority,
			QueuePosition: position,
		}, nil
	}

	if !CanTransition(session.Status, model.SessionWaiting) {
		return nil, ErrInvalidTransition
	}
	assign := &model.ChatAssign{
		SessionID: sessionID,
		Status:    model.AssignWaiting,
		Reason:    reason,
		Priority:  priority,
		QueuedAt:  time.Now(),
	}
	if err := s.repo.CreateAssign(ctx, assign); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateSession(ctx, sessionID, model.SessionWaiting, 0); err != nil {
		return nil, err
	}
	position := 1
	if ahead, err := s.repo.CountWaitingBefore(ctx, assign.Priority, assign.QueuedAt); err == nil {
		position = ahead + 1
	}
	s.log.Info("handoff requested",
		zap.Uint64("session_id", sessionID), zap.String("reason", reason), zap.Int("queue", position))
	return &HandoffTicket{
		AssignID:      assign.ID,
		SessionID:     sessionID,
		Status:        assign.Status,
		Reason:        assign.Reason,
		Priority:      assign.Priority,
		QueuePosition: position,
	}, nil
}

// Status 返回会话当前状态（供 ChatService 决定是否停答）。
func (s *HandoffService) Status(ctx context.Context, sessionID uint64) (string, error) {
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	if session == nil {
		return "", ErrSessionDenied
	}
	return session.Status, nil
}

// Accept 坐席接入：agent_waiting → agent_chatting。
func (s *HandoffService) Accept(ctx context.Context, assignID, seatID uint64) (*model.ChatAssign, error) {
	assign, err := s.repo.GetAssign(ctx, assignID)
	if err != nil {
		return nil, err
	}
	if assign == nil {
		return nil, ErrAssignNotFound
	}
	if assign.Status != model.AssignWaiting {
		return nil, ErrInvalidTransition
	}
	session, err := s.repo.GetSession(ctx, assign.SessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || !CanTransition(session.Status, model.SessionChatting) {
		return nil, ErrInvalidTransition
	}
	now := time.Now()
	if err := s.repo.UpdateAssign(ctx, assignID, map[string]any{
		"status": model.AssignAssigned, "seat_id": seatID, "assigned_at": now,
	}); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateSession(ctx, assign.SessionID, model.SessionChatting, seatID); err != nil {
		return nil, err
	}
	assign.Status = model.AssignAssigned
	assign.SeatID = seatID
	assign.AssignedAt = &now
	return assign, nil
}

// FinishRound 结束"当轮"：agent_chatting → bot（用户再问仍先走机器人，FR-24）。
func (s *HandoffService) FinishRound(ctx context.Context, sessionID uint64, summary, resolution string) error {
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session == nil {
		return ErrSessionDenied
	}
	if !CanTransition(session.Status, model.SessionBot) {
		return ErrInvalidTransition
	}
	now := time.Now()
	if assign, err := s.repo.FindActiveAssign(ctx, sessionID); err == nil && assign != nil {
		_ = s.repo.UpdateAssign(ctx, assign.ID, map[string]any{
			"status": model.AssignClosed, "summary": summary, "resolution": resolution, "closed_at": now,
		})
	}
	// seat_id 保留：24h 内同一用户优先分给同一坐席
	return s.repo.UpdateSession(ctx, sessionID, model.SessionBot, session.SeatID)
}

// Close 关闭会话（坐席主动关闭或用户离开）。
func (s *HandoffService) Close(ctx context.Context, sessionID uint64, summary, resolution string) error {
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session == nil {
		return ErrSessionDenied
	}
	if !CanTransition(session.Status, model.SessionClosed) {
		return ErrInvalidTransition
	}
	now := time.Now()
	if assign, err := s.repo.FindActiveAssign(ctx, sessionID); err == nil && assign != nil {
		_ = s.repo.UpdateAssign(ctx, assign.ID, map[string]any{
			"status": model.AssignClosed, "summary": summary, "resolution": resolution, "closed_at": now,
		})
	}
	return s.repo.UpdateSession(ctx, sessionID, model.SessionClosed, session.SeatID)
}
