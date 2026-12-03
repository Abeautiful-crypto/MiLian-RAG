package service_test

import (
	"context"
	"testing"

	"github.com/milian/rag/api-go/internal/service"
)

type fakeStatsRepo struct {
	docs    map[string]int64
	chunks  int64
	running int64
	failed  int64
	total   int64
	blocked int64
}

func (f *fakeStatsRepo) DocumentCount(_ context.Context, kbType string) (int64, error) {
	if kbType == "" {
		var sum int64
		for _, count := range f.docs {
			sum += count
		}
		return sum, nil
	}
	return f.docs[kbType], nil
}

func (f *fakeStatsRepo) ChunkCount(context.Context) (int64, error) { return f.chunks, nil }

func (f *fakeStatsRepo) TaskCount(_ context.Context, statuses []string) (int64, error) {
	for _, status := range statuses {
		if status == "失败" {
			return f.failed, nil
		}
	}
	return f.running, nil
}

func (f *fakeStatsRepo) SearchCountToday(context.Context) (int64, int64, error) {
	return f.total, f.blocked, nil
}

func TestStats_OverviewAggregates(t *testing.T) {
	repo := &fakeStatsRepo{
		docs:    map[string]int64{"service": 2, "handbook": 20, "work": 3},
		chunks:  230,
		running: 1,
		failed:  2,
		total:   15,
		blocked: 4,
	}
	svc := service.NewStatsService(repo)

	data, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("概览失败: %v", err)
	}
	if data.DocumentCount != 25 {
		t.Fatalf("条目总数应为 25，实际 %d", data.DocumentCount)
	}
	if data.ChunkCount != 230 || data.RunningTasks != 1 || data.FailedTasks != 2 {
		t.Fatalf("切片/任务统计错误: %+v", data)
	}
	if data.SearchToday != 15 || data.BlockedToday != 4 {
		t.Fatalf("检索/拦截统计错误: %+v", data)
	}
	if len(data.KnowledgeByType) != 3 {
		t.Fatalf("应有 3 个知识库分项，实际 %d", len(data.KnowledgeByType))
	}
	if data.KnowledgeByType[1].KbType != "handbook" || data.KnowledgeByType[1].Count != 20 {
		t.Fatalf("分库统计错误: %+v", data.KnowledgeByType)
	}
	if data.GeneratedAt.IsZero() {
		t.Fatal("必须带生成时间")
	}
}
