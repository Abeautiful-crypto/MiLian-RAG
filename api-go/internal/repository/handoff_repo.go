package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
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

// CountWaitingBefore 统计排在前面的人数（优先级更高，或同级但更早排队）。
func (r *HandoffRepo) CountWaitingBefore(ctx context.Context, priority int8, queuedAt time.Time) (int, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.ChatAssign{}).
		Where("status = ?", model.AssignWaiting).
		Where("priority > ? OR (priority = ? AND queued_at < ?)", priority, priority, queuedAt).
		Count(&count).Error
	return int(count), err
}
