package service

import (
	"context"
	"time"
)

// StatsData 是管理端概览的统计口径。
type StatsData struct {
	DocumentCount   int64     `json:"document_count"`
	ChunkCount      int64     `json:"chunk_count"`
	RunningTasks    int64     `json:"running_tasks"`
	FailedTasks     int64     `json:"failed_tasks"`
	SearchToday     int64     `json:"search_today"`
	BlockedToday    int64     `json:"blocked_today"`
	GeneratedAt     time.Time `json:"generated_at"`
	VectorBackend   string    `json:"vector_backend"`
	EmbeddingModel  string    `json:"embedding_model"`
	KnowledgeByType []KbCount `json:"by_kb_type"`
}

// KbCount 是按知识库统计的条目数。
type KbCount struct {
	KbType string `json:"kb_type"`
	Count  int64  `json:"count"`
}

// StatsRepository 是统计查询接口（测试可替换）。
type StatsRepository interface {
	DocumentCount(ctx context.Context, kbType string) (int64, error)
	ChunkCount(ctx context.Context) (int64, error)
	TaskCount(ctx context.Context, statuses []string) (int64, error)
	SearchCountToday(ctx context.Context) (total int64, blocked int64, err error)
}

// StatsService 提供概览数据。
type StatsService struct {
	repo StatsRepository
}

// NewStatsService 构造。
func NewStatsService(repo StatsRepository) *StatsService {
	return &StatsService{repo: repo}
}

// Overview 汇总概览指标（一次查询，避免前端发 4 个请求）。
func (s *StatsService) Overview(ctx context.Context) (*StatsData, error) {
	documents, err := s.repo.DocumentCount(ctx, "")
	if err != nil {
		return nil, err
	}
	chunks, err := s.repo.ChunkCount(ctx)
	if err != nil {
		return nil, err
	}
	running, err := s.repo.TaskCount(ctx, []string{"待处理", "处理中"})
	if err != nil {
		return nil, err
	}
	failed, err := s.repo.TaskCount(ctx, []string{"失败"})
	if err != nil {
		return nil, err
	}
	searches, blocked, err := s.repo.SearchCountToday(ctx)
	if err != nil {
		return nil, err
	}

	counts := make([]KbCount, 0, 3)
	for _, kbType := range []string{"service", "handbook", "work"} {
		count, err := s.repo.DocumentCount(ctx, kbType)
		if err != nil {
			return nil, err
		}
		counts = append(counts, KbCount{KbType: kbType, Count: count})
	}

	return &StatsData{
		DocumentCount:   documents,
		ChunkCount:      chunks,
		RunningTasks:    running,
		FailedTasks:     failed,
		SearchToday:     searches,
		BlockedToday:    blocked,
		GeneratedAt:     time.Now(),
		KnowledgeByType: counts,
	}, nil
}
