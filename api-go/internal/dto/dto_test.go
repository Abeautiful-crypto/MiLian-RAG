package dto_test

import (
	"encoding/json"
	"testing"

	"github.com/milian/rag/api-go/internal/dto"
)

func TestIngestRequest_JSONFieldNames(t *testing.T) {
	req := dto.IngestRequest{DocID: 10, DocVersion: "v1", KbType: "handbook", Scope: "staff", Content: "正文"}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	raw := string(data)
	for _, field := range []string{`"doc_id"`, `"doc_version"`, `"kb_type"`, `"scope"`, `"content"`} {
		if !contains(raw, field) {
			t.Fatalf("缺少字段 %s: %s", field, raw)
		}
	}
}

func TestRetrieveResult_DecodesFromAIService(t *testing.T) {
	payload := `{"items":[{"chunk_id":"1_1","doc_id":"1","content":"年假","score":0.9,"metadata":{"scope":"public"}}],"blocked_ids":["2_1"],"backend":"milvus","degraded":false}`
	var result dto.RetrieveResult
	if err := json.Unmarshal([]byte(payload), &result); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	if len(result.Items) != 1 || result.Items[0].ChunkID != "1_1" {
		t.Fatalf("items 解析错误: %+v", result.Items)
	}
	if len(result.BlockedIDs) != 1 || result.Backend != "milvus" {
		t.Fatalf("blocked_ids/backend 解析错误: %+v", result)
	}
}

func TestGenerateRequest_HistoryShape(t *testing.T) {
	req := dto.GenerateRequest{
		Question: "年假几天",
		Refs:     []map[string]any{{"chunk_id": "1_1", "content": "五天"}},
		History:  []map[string]string{{"role": "user", "content": "上一轮"}},
	}
	if len(req.Refs) != 1 || len(req.History) != 1 {
		t.Fatalf("结构不符: %+v", req)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
