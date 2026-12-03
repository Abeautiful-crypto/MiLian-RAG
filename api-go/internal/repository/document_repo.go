package repository

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/service"
)

// DocumentRepo 是 kb_document / kb_chunk 的 GORM 实现。
type DocumentRepo struct{ db *gorm.DB }

// NewDocumentRepo 构造。
func NewDocumentRepo(db *gorm.DB) *DocumentRepo { return &DocumentRepo{db: db} }

// Get 按 ID 查询未删除条目。
func (r *DocumentRepo) Get(ctx context.Context, id uint64) (*model.Document, error) {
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

// UpdateStatus 更新条目状态（经状态机守卫后调用）。
func (r *DocumentRepo) UpdateStatus(ctx context.Context, id uint64, status model.Status, chunkCount int) error {
	fields := map[string]any{"status": status}
	if chunkCount > 0 {
		fields["chunk_count"] = chunkCount
	}
	return r.db.WithContext(ctx).Model(&model.Document{}).Where("id = ?", id).Updates(fields).Error
}

// SaveChunks 事务写入切片原文：先失效旧版本，再插入新版本。
func (r *DocumentRepo) SaveChunks(ctx context.Context, docID uint64, version string, chunks []service.ChunkPayload) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Chunk{}).
			Where("doc_id = ?", docID).
			Update("is_active", false).Error; err != nil {
			return err
		}
		if len(chunks) == 0 {
			return nil
		}
		rows := make([]model.Chunk, 0, len(chunks))
		for _, chunk := range chunks {
			rows = append(rows, model.Chunk{
				ChunkID:     chunkID(docID, chunk.Seq),
				DocID:       docID,
				DocVersion:  version,
				Seq:         chunk.Seq,
				Content:     chunk.Content,
				SectionPath: chunk.SectionPath,
				TokenCount:  chunk.TokenCount,
				IsImageText: chunk.IsImageText,
				IsActive:    true,
			})
		}
		return tx.Clauses(onConflictUpdate()).Create(&rows).Error
	})
}

// DeactivateChunks 删除/换版本时置切片失效（保留原文用于审计）。
func (r *DocumentRepo) DeactivateChunks(ctx context.Context, docID uint64, version string) error {
	query := r.db.WithContext(ctx).Model(&model.Chunk{}).Where("doc_id = ?", docID)
	if version != "" {
		query = query.Where("doc_version = ?", version)
	}
	return query.Update("is_active", false).Error
}

func chunkID(docID uint64, seq int) string {
	return fmt.Sprintf("%d_%d", docID, seq)
}

// onConflictUpdate 命中 chunk_id 或 (doc_id,doc_version,seq) 唯一键时更新内容（重跑入库幂等）。
func onConflictUpdate() clause.OnConflict {
	return clause.OnConflict{
		DoUpdates: clause.AssignmentColumns([]string{
			"content", "section_path", "token_count", "is_image_text", "is_active", "doc_version", "seq",
		}),
	}
}
