// Package client 封装对 ai-service 的内部调用（Go 不直连 Milvus / 不加载模型）。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/milian/rag/api-go/internal/dto"
)

// AIClient 是 ai-service 的 HTTP 客户端（连接复用）。
type AIClient struct {
	baseURL string
	token   string
	http    *http.Client
	// stream 不带整体超时：SSE 长连接由 ctx 与客户端断开控制
	stream *http.Client
}

// NewAIClient 构造。
func NewAIClient(baseURL, token string, timeout time.Duration) *AIClient {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}
	return &AIClient{
		baseURL: baseURL,
		token:   token,
		http:    &http.Client{Timeout: timeout, Transport: transport},
		stream:  &http.Client{Transport: transport},
	}
}

// Generate 打开流式生成连接（调用方负责关闭）。
func (c *AIClient) Generate(ctx context.Context, req dto.GenerateRequest) (io.ReadCloser, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/generate", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("X-Internal-Token", c.token)

	resp, err := c.stream.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("调用 ai-service 生成失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		defer func() { _ = resp.Body.Close() }()
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return nil, fmt.Errorf("ai-service 生成返回 %d: %s", resp.StatusCode, truncate(string(payload), 200))
	}
	return resp.Body, nil
}

type ingestResponse struct {
	DocID      string             `json:"doc_id"`
	ChunkCount int                `json:"chunk_count"`
	Chunks     []dto.ChunkPayload `json:"chunks"`
	Degraded   bool               `json:"degraded"`
	Backend    string             `json:"backend"`
	Message    string             `json:"message"`
}

// Ingest 调用 /internal/ingest（同步返回切片与统计）。
func (c *AIClient) Ingest(ctx context.Context, req dto.IngestRequest) (*dto.IngestResult, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("序列化入库请求失败: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/ingest", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Internal-Token", c.token)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("调用 ai-service 失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ai-service 返回 %d: %s", resp.StatusCode, truncate(string(payload), 300))
	}
	var parsed ingestResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return nil, fmt.Errorf("解析 ai-service 响应失败: %w", err)
	}
	return &dto.IngestResult{
		ChunkCount: parsed.ChunkCount,
		Chunks:     parsed.Chunks,
		Degraded:   parsed.Degraded,
		Backend:    parsed.Backend,
	}, nil
}

// 共享 DTO 别名（真实定义在 internal/dto，避免与 service 循环依赖）。
type (
	RetrieveItem    = dto.RetrieveItem
	RetrieveRequest = dto.RetrieveRequest
	RetrieveResult  = dto.RetrieveResult
	RerankRequest   = dto.RerankRequest
	RerankResult    = dto.RerankResult
)

func (c *AIClient) postJSON(ctx context.Context, path string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("调用 ai-service %s 失败: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ai-service %s 返回 %d: %s", path, resp.StatusCode, truncate(string(data), 300))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

// Retrieve 调用 /internal/retrieve（filter_expr 必填）。
func (c *AIClient) Retrieve(ctx context.Context, req RetrieveRequest) (*RetrieveResult, error) {
	var out RetrieveResult
	if err := c.postJSON(ctx, "/internal/retrieve", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Rerank 调用 /internal/rerank（超时降级由 Python 负责并标 degraded）。
func (c *AIClient) Rerank(ctx context.Context, req RerankRequest) (*RerankResult, error) {
	var out RerankResult
	if err := c.postJSON(ctx, "/internal/rerank", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteByDoc 删除某条目某版本的全部向量（铁律-9：删条目/换版本必须清向量）。
func (c *AIClient) DeleteByDoc(ctx context.Context, docID string, version string) error {
	payload, _ := json.Marshal(map[string]string{"doc_id": docID, "doc_version": version})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/delete", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("调用 ai-service 删除向量失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("ai-service 删除向量返回 %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	return nil
}

// Healthz 探测 ai-service 健康状态。
func (c *AIClient) Healthz(ctx context.Context) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/internal/healthz", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Internal-Token", c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ai-service 健康检查返回 %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
