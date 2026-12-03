// Package repository 提供 GORM 持久化实现（service 只依赖接口，便于单测）。
package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
)

// TaskRepo 是 kb_task 的 GORM 实现。
type TaskRepo struct{ db *gorm.DB }

// NewTaskRepo 构造。
func NewTaskRepo(db *gorm.DB) *TaskRepo { return &TaskRepo{db: db} }

// FindActiveByDoc 查询同一 doc_id+version 的活跃任务（待处理/处理中）。
func (r *TaskRepo) FindActiveByDoc(ctx context.Context, docID uint64, version string) (*model.Task, error) {
	var task model.Task
	err := r.db.WithContext(ctx).
		Where("doc_id = ? AND doc_version = ? AND status IN ?", docID, version,
			[]model.Status{model.StatusPending, model.StatusRunning}).
		Order("id DESC").First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// Create 新建任务（MySQL 唯一索引兜底并发重复提交）。
func (r *TaskRepo) Create(ctx context.Context, task *model.Task) error {
	return r.db.WithContext(ctx).Create(task).Error
}

// Get 按 ID 查询。
func (r *TaskRepo) Get(ctx context.Context, id uint64) (*model.Task, error) {
	var task model.Task
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// Update 更新任务字段。
func (r *TaskRepo) Update(ctx context.Context, id uint64, fields map[string]any) error {
	return r.db.WithContext(ctx).Model(&model.Task{}).Where("id = ?", id).Updates(fields).Error
}

// List 分页查询任务。
func (r *TaskRepo) List(ctx context.Context, status string, docID uint64, page, pageSize int) ([]model.Task, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Task{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if docID > 0 {
		query = query.Where("doc_id = ?", docID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var tasks []model.Task
	err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&tasks).Error
	return tasks, total, err
}
