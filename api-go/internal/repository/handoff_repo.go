package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/service"
)

// HandoffRepo 是 chat_session 状态与 chat_assign 的 GORM 实现。
type HandoffRepo struct{ db *gorm.DB }

// NewHandoffRepo 构造。
func NewHandoffRepo(db *gorm.DB) *HandoffRepo { return &HandoffRepo{db: db} }

// GetSession 按主键取会话。
func (r *HandoffRepo) GetSession(ctx context.Context, id uint64) (*model.ChatSession, error) {
	var session model.ChatSession
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &session, nil
}

// UpdateSession 更新状态与坐席（状态值由 service 层状态机保证合法）。
func (r *HandoffRepo) UpdateSession(ctx context.Context, id uint64, status string, seatID uint64) error {
	return r.db.WithContext(ctx).Model(&model.ChatSession{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "seat_id": seatID, "updated_at": time.Now()}).Error
}

// FindActiveAssign 查会话进行中的排队/接入记录。
func (r *HandoffRepo) FindActiveAssign(ctx context.Context, sessionID uint64) (*model.ChatAssign, error) {
	var assign model.ChatAssign
	err := r.db.WithContext(ctx).
		Where("session_id = ? AND status IN ?", sessionID, []string{model.AssignWaiting, model.AssignAssigned}).
		Order("id DESC").First(&assign).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &assign, nil
}

// GetAssign 按主键取排队记录。
func (r *HandoffRepo) GetAssign(ctx context.Context, id uint64) (*model.ChatAssign, error) {
	var assign model.ChatAssign
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&assign).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &assign, nil
}

// CreateAssign 新建排队记录。
func (r *HandoffRepo) CreateAssign(ctx context.Context, assign *model.ChatAssign) error {
	return r.db.WithContext(ctx).Create(assign).Error
}

// UpdateAssign 更新分配记录字段。
func (r *HandoffRepo) UpdateAssign(ctx context.Context, id uint64, fields map[string]any) error {
	return r.db.WithContext(ctx).Model(&model.ChatAssign{}).Where("id = ?", id).Updates(fields).Error
}

// ListQueue 取待接入队列：优先级高的在前，同级按排队时间（FR-25）。
func (r *HandoffRepo) ListQueue(ctx context.Context, limit int) ([]service.QueueRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows []service.QueueRow
	err := r.db.WithContext(ctx).Raw(`
		SELECT a.id AS assign_id, a.session_id, s.session_key, s.user_id,
		       COALESCE(NULLIF(c.display_name, ''), NULLIF(st.display_name, ''), '客户') AS customer_name,
		       s.app_type, s.title, a.reason, a.priority, a.queued_at
		FROM chat_assign a
		JOIN chat_session s ON s.id = a.session_id
		LEFT JOIN sys_customer c ON c.id = s.user_id
		LEFT JOIN sys_staff st ON st.id = s.user_id
		WHERE a.status = ? AND s.status = ?
		ORDER BY a.priority DESC, a.queued_at ASC
		LIMIT ?`, model.AssignWaiting, model.SessionWaiting, limit).Scan(&rows).Error
	return rows, err
}

// ListMessagesBySessionID 查会话消息（坐席侧按 session_id）。
func (r *HandoffRepo) ListMessagesBySessionID(ctx context.Context, sessionID uint64) ([]model.ChatMessage, error) {
	var rows []model.ChatMessage
	err := r.db.WithContext(ctx).Where("session_id = ?", sessionID).Order("seq ASC").Find(&rows).Error
	return rows, err
}

// GetCustomer 取会话所属客户（坐席展示用，只返回非敏感字段）。
func (r *HandoffRepo) GetCustomer(ctx context.Context, userID uint64) (string, string, error) {
	if userID == 0 {
		return "", "", nil
	}
	var customer model.Customer
	if err := r.db.WithContext(ctx).Select("display_name", "username").Where("id = ?", userID).First(&customer).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", "", nil
		}
		return "", "", err
	}
	return customer.DisplayName, customer.Username, nil
}

// CountWaitingBefore 统计排在前面的人数（优先级更高，或同级但更早排队）。
func (r *HandoffRepo) CountWaitingBefore(ctx context.Context, priority int8, queuedAt time.Time) (int, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.ChatAssign{}).
		Where("status = ?", model.AssignWaiting).
		Where("priority > ? OR (priority = ? AND queued_at < ?)", priority, priority, queuedAt).
		Count(&count).Error
	return int(count), err
}
