package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/service"
)

// AuditRepo 是 audit_log 的 GORM 实现。
type AuditRepo struct{ db *gorm.DB }

// NewAuditRepo 构造。
func NewAuditRepo(db *gorm.DB) *AuditRepo { return &AuditRepo{db: db} }

// Write 写入审计。
func (r *AuditRepo) Write(ctx context.Context, entry service.AuditEntry) error {
	row := model.AuditLog{
		UserID:     entry.UserID,
		UserName:   entry.UserName,
		Action:     entry.Action,
		TargetType: entry.TargetType,
		TargetID:   entry.TargetID,
		Detail:     entry.Detail,
		IP:         entry.IP,
		CreatedAt:  entry.CreatedAt,
	}
	return r.db.WithContext(ctx).Create(&row).Error
}

// List 分页查询审计。
func (r *AuditRepo) List(ctx context.Context, action string, userID uint64, page, pageSize int) ([]service.AuditEntry, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.AuditLog{})
	if action != "" {
		query = query.Where("action = ?", action)
	}
	if userID > 0 {
		query = query.Where("user_id = ?", userID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.AuditLog
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	entries := make([]service.AuditEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, service.AuditEntry{
			UserID: row.UserID, UserName: row.UserName, Action: row.Action,
			TargetType: row.TargetType, TargetID: row.TargetID,
			Detail: row.Detail, IP: row.IP, CreatedAt: row.CreatedAt,
		})
	}
	return entries, total, nil
}
