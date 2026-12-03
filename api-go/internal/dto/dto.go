// Package dto 存放跨包共享的数据传输对象（service / client / retriever 共用）。
//
// 独立成包是为了避免 service 与 client 互相 import 形成循环依赖。
package dto

// ChunkPayload 是切片摘要。
type ChunkPayload struct {
	Seq         int    `json:"seq"`
	Content     string `json:"content"`
	SectionPath string `json:"section_path"`
	TokenCount  int    `json:"token_count"`
	IsImageText bool   `json:"is_image_text"`
}

// IngestRequest 是 /internal/ingest 入参。
type IngestRequest struct {
	DocID      uint64         `json:"doc_id"`
	DocVersion string         `json:"doc_version"`
	KbType     string         `json:"kb_type"`
	Scope      string         `json:"scope"`
	DeptID     uint64         `json:"dept_id"`
	CategoryID uint64         `json:"category_id"`
	Strategy   string         `json:"strategy"`
	Params     map[string]any `json:"params"`
	FilePath   string         `json:"file_path"`
	Mime       string         `json:"mime"`
	Content    string         `json:"content"`
}

// IngestResult 是入库结果。
type IngestResult struct {
	ChunkCount int            `json:"chunk_count"`
	Chunks     []ChunkPayload `json:"chunks"`
	Degraded   bool           `json:"degraded"`
	Backend    string         `json:"backend"`
}

// GenerateRequest 是 /internal/generate 入参。
type GenerateRequest struct {
	Question string              `json:"question"`
	Refs     []map[string]any    `json:"refs"`
	History  []map[string]string `json:"history"`
}

// RetrieveItem 是召回项。
type RetrieveItem struct {
	ChunkID  string         `json:"chunk_id"`
	DocID    string         `json:"doc_id"`
	Content  string         `json:"content"`
	Score    float64        `json:"score"`
	Metadata map[string]any `json:"metadata"`
}

// RetrieveRequest 是 /internal/retrieve 入参。
type RetrieveRequest struct {
	Query      string `json:"query"`
	FilterExpr string `json:"filter_expr"`
	TopK       int    `json:"top_k"`
}

// RetrieveResult 是召回结果。
type RetrieveResult struct {
	Items      []RetrieveItem `json:"items"`
	BlockedIDs []string       `json:"blocked_ids"`
	Backend    string         `json:"backend"`
	Degraded   bool           `json:"degraded"`
	// 分数用于区分「没检索到」与「有匹配但无权」（前端文案不同）
	VisibleTopScore float64 `json:"visible_top_score"`
	BlockedTopScore float64 `json:"blocked_top_score"`
}

// RerankRequest 是 /internal/rerank 入参。
type RerankRequest struct {
	Query      string           `json:"query"`
	Candidates []map[string]any `json:"candidates"`
	TopN       int              `json:"top_n"`
	TimeoutMS  int              `json:"timeout_ms"`
}

// RerankResult 是重排结果。
type RerankResult struct {
	Items    []map[string]any `json:"items"`
	Degraded bool             `json:"degraded"`
	Reason   string           `json:"reason"`
}
