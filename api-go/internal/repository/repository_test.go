package repository

import (
	"testing"
)

func TestChunkID_Format(t *testing.T) {
	if got := chunkID(10, 3); got != "10_3" {
		t.Fatalf("chunk_id 应为 {doc_id}_{seq}，实际 %s", got)
	}
}

func TestOnConflictUpdate_UpdatesContentColumns(t *testing.T) {
	conflict := onConflictUpdate()
	if len(conflict.DoUpdates) == 0 {
		t.Fatal("重跑入库必须更新已有切片，DoUpdates 不能为空")
	}
	found := false
	for _, assignment := range conflict.DoUpdates {
		if assignment.Column.Name == "content" {
			found = true
		}
	}
	if !found {
		t.Fatal("DoUpdates 必须包含 content（重跑覆盖旧内容）")
	}
}

func TestTruncateRunes_HandlesChinese(t *testing.T) {
	if got := truncateRunes("员工手册", 10); got != "员工手册" {
		t.Fatalf("未超长不应截断，实际 %s", got)
	}
	if got := truncateRunes("员工手册", 2); got != "员工" {
		t.Fatalf("应按字符截断，实际 %s", got)
	}
}
