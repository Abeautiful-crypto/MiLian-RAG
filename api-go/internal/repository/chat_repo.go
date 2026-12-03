package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/service"
)

// ChatRepo 是 chat_session / chat_message / retrieval_log 的 GORM 实现。
type ChatRepo struct{ db *gorm.DB }

// NewChatRepo 构造。
func NewChatRepo(db *gorm.DB) *ChatRepo { return &ChatRepo{db: db} }

// EnsureSession 按 session_key 取会话，不存在则创建。
func (r *ChatRepo) EnsureSession(ctx context.Context, sessionKey, appType, title string, userID uint64, anonID string) (*model.ChatSession, error) {
	var session model.ChatSession
	err := r.db.WithContext(ctx).Where("session_key = ?", sessionKey).First(&session).Error
	if err == nil {
		return &session, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	session = model.ChatSession{
		SessionKey: sessionKey,
		AppType:    appType,
		UserID:     userID,
		AnonID:     anonID,
		Title:      truncateRunes(title, 60),
		Status:     model.SessionBot, // ENUM 不接受空串：新会话默认机器人服务
	}
	if err := r.db.WithContext(ctx).Create(&session).Error; err != nil {
		return nil, err
	}
	return &session, nil
}

// AppendMessage 追加消息（seq 自增，唯一索引兜底并发）。
func (r *ChatRepo) AppendMessage(ctx context.Context, sessionID uint64, role, content, refsJSON, status string, degraded bool) (*model.ChatMessage, error) {
	var message model.ChatMessage
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var maxSeq int
		if err := tx.Model(&model.ChatMessage{}).Where("session_id = ?", sessionID).
			Select("COALESCE(MAX(seq), 0)").Scan(&maxSeq).Error; err != nil {
			return err
		}
		if refsJSON == "" {
			refsJSON = "[]"
		}
		message = model.ChatMessage{
			SessionID: sessionID,
			Seq:       maxSeq + 1,
			Role:      role,
			Content:   content,
			RefsJSON:  refsJSON,
			Status:    status,
			Degraded:  degraded,
		}
		if err := tx.Create(&message).Error; err != nil {
			return err
		}
		return tx.Model(&model.ChatSession{}).Where("id = ?", sessionID).
			Update("updated_at", time.Now()).Error
	})
	if err != nil {
		return nil, err
	}
	return &message, nil
}

// RecentMessages 取最近 N 条消息（时间正序），用于多轮记忆。
func (r *ChatRepo) RecentMessages(ctx context.Context, sessionKey string, limit int) ([]model.ChatMessage, error) {
	if limit <= 0 {
		limit = 12
	}
	var session model.ChatSession
	if err := r.db.WithContext(ctx).Where("session_key = ?", sessionKey).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var rows []model.ChatMessage
	if err := r.db.WithContext(ctx).Where("session_id = ?", session.ID).
		Order("seq DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	// 反转成正序
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows, nil
}

// ListMessages 查询会话消息（按身份隔离由 session_key 保证）。
func (r *ChatRepo) ListMessages(ctx context.Context, sessionKey string) ([]model.ChatMessage, error) {
	var session model.ChatSession
	if err := r.db.WithContext(ctx).Where("session_key = ?", sessionKey).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var rows []model.ChatMessage
	err := r.db.WithContext(ctx).Where("session_id = ?", session.ID).Order("seq ASC").Find(&rows).Error
	return rows, err
}

// ListSessions 列出会话（按身份过滤：匿名看 anon_id，员工看 user_id）。
func (r *ChatRepo) ListSessions(ctx context.Context, appType string, userID uint64, anonID string) ([]model.ChatSession, error) {
	query := r.db.WithContext(ctx).Model(&model.ChatSession{})
	if appType != "" {
		query = query.Where("app_type = ?", appType)
	}
	if userID > 0 {
		query = query.Where("user_id = ?", userID)
	} else {
		query = query.Where("anon_id = ?", anonID)
	}
	var sessions []model.ChatSession
	err := query.Order("updated_at DESC").Limit(50).Find(&sessions).Error
	return sessions, err
}

// DocumentTitles 批量取文档标题（引用展示用，不返回正文）。
func (r *ChatRepo) DocumentTitles(ctx context.Context, docIDs []string) (map[string]string, error) {
	if len(docIDs) == 0 {
		return map[string]string{}, nil
	}
	var rows []struct {
		ID    uint64
		Title string
	}
	if err := r.db.WithContext(ctx).Model(&model.Document{}).
		Select("id, title").Where("id IN ?", docIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(rows))
	for _, row := range rows {
		titles[strconv.FormatUint(row.ID, 10)] = row.Title
	}
	return titles, nil
}

// SaveRetrieval 写检索日志（含 blocked_ids）。
func (r *ChatRepo) SaveRetrieval(ctx context.Context, entry service.RetrievalEntry) error {
	row := model.RetrievalLog{
		RequestID:    entry.RequestID,
		SessionKey:   entry.SessionKey,
		AppType:      entry.AppType,
		UserID:       entry.UserID,
		AnonID:       entry.AnonID,
		Query:        entry.Query,
		FilterExpr:   entry.FilterExpr,
		RecallIDs:    entry.RecallIDs,
		RerankIDs:    entry.RerankIDs,
		BlockedIDs:   entry.BlockedIDs,
		RecallCount:  entry.RecallCount,
		RerankCount:  entry.RerankCount,
		BlockedCount: entry.BlockedCount,
		TopScore:     entry.TopScore,
		Degraded:     entry.Degraded,
		LatencyMS:    entry.LatencyMS,
	}
	return r.db.WithContext(ctx).Create(&row).Error
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
