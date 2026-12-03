package service

import (
	"context"
	"time"
)

// AuditEntry 是一条操作审计记录（who / action / target / ip）。
type AuditEntry struct {
	UserID     uint64    `json:"user_id"`
	UserName   string    `json:"user_name"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Detail     string    `json:"detail"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
}

// AuditWriter 是审计写入接口（测试可替换）。
type AuditWriter interface {
	Write(ctx context.Context, entry AuditEntry) error
}

// AuditRepository 是审计查询接口。
type AuditRepository interface {
	AuditWriter
	List(ctx context.Context, action string, userID uint64, page, pageSize int) ([]AuditEntry, int64, error)
}

// AuditService 负责管理端写操作审计与查询。
type AuditService struct {
	repo AuditRepository
}

// NewAuditService 构造。
func NewAuditService(repo AuditRepository) *AuditService {
	return &AuditService{repo: repo}
}

// Write 实现 AuditWriter（供 KBService 注入）。
func (s *AuditService) Write(ctx context.Context, entry AuditEntry) error {
	return s.Record(ctx, entry)
}

// Record 写一条审计（失败不阻断主流程，但会记录日志 —— 由调用方决定是否容忍）。
func (s *AuditService) Record(ctx context.Context, entry AuditEntry) error {
	if s == nil || s.repo == nil {
		return nil
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	return s.repo.Write(ctx, entry)
}

// List 分页查询审计日志（仅 admin 可调用，由 handler 中间件保证）。
func (s *AuditService) List(ctx context.Context, action string, userID uint64, page, pageSize int) ([]AuditEntry, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return s.repo.List(ctx, action, userID, page, pageSize)
}
