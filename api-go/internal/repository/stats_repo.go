package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
)

// StatsRepo 是概览统计的 GORM 实现。
type StatsRepo struct{ db *gorm.DB }

// NewStatsRepo 构造。
func NewStatsRepo(db *gorm.DB) *StatsRepo { return &StatsRepo{db: db} }

// DocumentCount 统计未删除条目（kbType 为空表示全部）。
func (r *StatsRepo) DocumentCount(ctx context.Context, kbType string) (int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Document{}).Where("deleted_at IS NULL")
	if kbType != "" {
		query = query.Where("kb_type = ?", kbType)
	}
	var count int64
	err := query.Count(&count).Error
	return count, err
}

// ChunkCount 统计有效切片（MySQL 与 Milvus 应一致）。
func (r *StatsRepo) ChunkCount(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Chunk{}).Where("is_active = 1").Count(&count).Error
	return count, err
}

// TaskCount 按状态集合统计任务数。
func (r *StatsRepo) TaskCount(ctx context.Context, statuses []string) (int64, error) {
	if len(statuses) == 0 {
		return 0, nil
	}
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Task{}).Where("status IN ?", statuses).Count(&count).Error
	return count, err
}

// SearchCountToday 统计今日检索次数与被拦截数（retrieval_log）。
func (r *StatsRepo) SearchCountToday(ctx context.Context) (int64, int64, error) {
	start := time.Now().Truncate(24 * time.Hour)
	var total int64
	if err := r.db.WithContext(ctx).Model(&model.RetrievalLog{}).
		Where("created_at >= ?", start).Count(&total).Error; err != nil {
		return 0, 0, err
	}
	var blocked int64
	err := r.db.WithContext(ctx).Model(&model.RetrievalLog{}).
		Where("created_at >= ? AND blocked_count > 0", start).Count(&blocked).Error
	return total, blocked, err
}
