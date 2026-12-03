package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/dto"
)

func newTestServer(t *testing.T, handler http.HandlerFunc) *client.AIClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return client.NewAIClient(server.URL, "test-token", 0)
}

func TestIngest_SendsTokenAndDecodesResult(t *testing.T) {
	var gotToken string
	aiClient := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Internal-Token")
		if r.URL.Path != "/internal/ingest" {
			t.Errorf("路径错误: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"doc_id": "1", "chunk_count": 2, "degraded": true, "backend": "local",
			"chunks": []map[string]any{{"seq": 1, "content": "年假"}, {"seq": 2, "content": "报销"}},
		})
	})

	result, err := aiClient.Ingest(context.Background(), dto.IngestRequest{DocID: 1, KbType: "handbook"})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if gotToken != "test-token" {
		t.Fatalf("必须携带 X-Internal-Token，实际 %q", gotToken)
	}
	if result.ChunkCount != 2 || len(result.Chunks) != 2 || !result.Degraded {
		t.Fatalf("结果解析错误: %+v", result)
	}
}

func TestIngest_NonOKReturnsError(t *testing.T) {
	aiClient := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"detail":"bad"}`))
	})
	if _, err := aiClient.Ingest(context.Background(), dto.IngestRequest{DocID: 1}); err == nil {
		t.Fatal("非 200 必须返回错误")
	}
}

func TestRetrieve_ParsesBlockedIDs(t *testing.T) {
	aiClient := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items":       []map[string]any{{"chunk_id": "1_1", "content": "年假", "score": 0.9}},
			"blocked_ids": []string{"2_1", "3_1"},
			"backend":     "milvus",
		})
	})
	result, err := aiClient.Retrieve(context.Background(), dto.RetrieveRequest{Query: "年假", FilterExpr: `kb_type in ["service"]`})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	if len(result.Items) != 1 || len(result.BlockedIDs) != 2 {
		t.Fatalf("解析错误: %+v", result)
	}
}

func TestGenerate_ReturnsStreamReader(t *testing.T) {
	aiClient := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"delta\",\"delta\":\"年假\"}\n\ndata: [DONE]\n\n"))
	})
	stream, err := aiClient.Generate(context.Background(), dto.GenerateRequest{Question: "年假"})
	if err != nil {
		t.Fatalf("调用失败: %v", err)
	}
	defer func() { _ = stream.Close() }()
	body, _ := io.ReadAll(stream)
	if !strings.Contains(string(body), "delta") {
		t.Fatalf("流内容异常: %s", string(body))
	}
}

func TestDeleteByDoc_CallsDeleteEndpoint(t *testing.T) {
	called := false
	aiClient := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/delete" {
			called = true
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"removed": 3})
	})
	if err := aiClient.DeleteByDoc(context.Background(), "1", "v1"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if !called {
		t.Fatal("必须调用 /internal/delete")
	}
}

func TestHealthz_ReportsStatus(t *testing.T) {
	aiClient := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	})
	health, err := aiClient.Healthz(context.Background())
	if err != nil || health["status"] != "ok" {
		t.Fatalf("健康检查异常: %v %+v", err, health)
	}
}
