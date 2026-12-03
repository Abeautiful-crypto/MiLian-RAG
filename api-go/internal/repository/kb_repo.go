package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/service"
)

// KBRepo 是 kb_document / kb_chunk / kb_category 的 GORM 实现。
type KBRepo struct{ db *gorm.DB }

// NewKBRepo 构造。
func NewKBRepo(db *gorm.DB) *KBRepo { return &KBRepo{db: db} }

// Create 新增条目。
func (r *KBRepo) Create(ctx context.Context, doc *model.Document) error {
	return r.db.WithContext(ctx).Create(doc).Error
}

// Update 更新条目字段。
func (r *KBRepo) Update(ctx context.Context, id uint64, fields map[string]any) error {
	return r.db.WithContext(ctx).Model(&model.Document{}).Where("id = ?", id).Updates(fields).Error
}

// Get 查询未删除条目。
func (r *KBRepo) Get(ctx context.Context, id uint64) (*model.Document, error) {
	var doc model.Document
	err := r.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&doc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// SoftDelete 软删（保留审计与切片原文）。
func (r *KBRepo) SoftDelete(ctx context.Context, id uint64) error {
	now := time.Now()
	return r.db.WithContext(ctx).Model(&model.Document{}).Where("id = ?", id).
		Updates(map[string]any{"deleted_at": now, "status": model.StatusInvalid}).Error
}

// List 分页查询条目。
func (r *KBRepo) List(ctx context.Context, filter service.ListFilter) ([]model.Document, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Document{}).Where("deleted_at IS NULL")
	if filter.KbType != "" {
		query = query.Where("kb_type = ?", filter.KbType)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Scope != "" {
		query = query.Where("scope = ?", filter.Scope)
	}
	if filter.Keyword != "" {
		query = query.Where("title LIKE ?", "%"+filter.Keyword+"%")
	}
	if filter.CategoryID > 0 {
		query = query.Where("category_id = ?", filter.CategoryID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var docs []model.Document
	err := query.Order("updated_at DESC").Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).Find(&docs).Error
	return docs, total, err
}

// ListChunks 查询条目某版本的有效切片。
func (r *KBRepo) ListChunks(ctx context.Context, docID uint64, version string) ([]model.Chunk, error) {
	var chunks []model.Chunk
	err := r.db.WithContext(ctx).
		Where("doc_id = ? AND doc_version = ? AND is_active = 1", docID, version).
		Order("seq ASC").Find(&chunks).Error
	return chunks, err
}

// ListCategories 查询分类。
func (r *KBRepo) ListCategories(ctx context.Context, kbType string) ([]model.Category, error) {
	query := r.db.WithContext(ctx).Model(&model.Category{})
	if kbType != "" {
		query = query.Where("kb_type = ?", kbType)
	}
	var categories []model.Category
	err := query.Order("kb_type ASC, sort ASC, id ASC").Find(&categories).Error
	return categories, err
}
