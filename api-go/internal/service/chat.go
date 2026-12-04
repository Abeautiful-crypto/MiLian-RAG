package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/dto"
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/retriever"
)

// 问答相关错误。
var (
	ErrEmptyQuestion = errors.New("问题不能为空")
	ErrSessionDenied = errors.New("会话不属于当前身份")
)

// Ref 是引用（前端渲染、落库）。
type Ref struct {
	ChunkID     string  `json:"chunk_id"`
	DocID       string  `json:"doc_id"`
	Title       string  `json:"title"`
	Version     string  `json:"version"`
	SectionPath string  `json:"section_path"`
	Content     string  `json:"content"`
	Score       float64 `json:"score"`
}

// RetrievalEntry 是检索日志。
type RetrievalEntry struct {
	RequestID    string
	SessionKey   string
	AppType      string
	UserID       uint64
	AnonID       string
	Query        string
	FilterExpr   string
	RecallIDs    string
	RerankIDs    string
	BlockedIDs   string
	RecallCount  int
	RerankCount  int
	BlockedCount int
	TopScore     float64
	Degraded     bool
	LatencyMS    int
}

// GenerateRequest 是调用 ai-service 生成接口的入参（定义在 dto）。
type GenerateRequest = dto.GenerateRequest

// Generator 抽象流式生成能力。
type Generator interface {
	Generate(ctx context.Context, req GenerateRequest) (io.ReadCloser, error)
}

// ChatRepository 是会话持久化接口。
type ChatRepository interface {
	EnsureSession(ctx context.Context, sessionKey, appType, title string, userID uint64, anonID string) (*model.ChatSession, error)
	AppendMessage(ctx context.Context, sessionID uint64, role, content, refsJSON, status string, degraded bool) (*model.ChatMessage, error)
	RecentMessages(ctx context.Context, sessionKey string, limit int) ([]model.ChatMessage, error)
	ListMessages(ctx context.Context, sessionKey string) ([]model.ChatMessage, error)
	ListSessions(ctx context.Context, appType string, userID uint64, anonID string) ([]model.ChatSession, error)
	DocumentTitles(ctx context.Context, docIDs []string) (map[string]string, error)
	SaveRetrieval(ctx context.Context, entry RetrievalEntry) error
}

// AskRequest 是一次问答请求。
type AskRequest struct {
	AppType    string
	Question   string
	SessionKey string
	Identity   *auth.Identity
	RequestID  string
	// CategoryID > 0 时把检索收敛到该制度分类（员工端分类入口使用）
	CategoryID uint64
}

// AskResult 是问答准备结果（Stream 为 nil 表示无资料，走固定话术）。
type AskResult struct {
	SessionID       uint64
	SessionKey      string
	Refs            []Ref
	RecallCount     int
	RerankCount     int
	BlockedIDs      []string
	Degraded        bool
	FilterExpr      string
	LatencyMS       int
	VisibleTopScore float64
	BlockedTopScore float64
	SessionStatus   string
	Handoff         *HandoffTicket
	Stream          io.ReadCloser
	History         []map[string]string
}

// HandoffController 是 ChatService 依赖的转人工能力（可为 nil，表示未启用）。
type HandoffController interface {
	Status(ctx context.Context, sessionID uint64) (string, error)
	Request(ctx context.Context, sessionID uint64, reason string, priority int8) (*HandoffTicket, error)
}

// ChatService 编排检索 → 重排 → 生成。
type ChatService struct {
	generator Generator
	repo      ChatRepository
	cfg       config.RetrievalConfig
	log       *zap.Logger
	handoff   HandoffController
}

// WithHandoff 注入转人工能力（未注入时退化为纯机器人）。
func (s *ChatService) WithHandoff(controller HandoffController) *ChatService {
	s.handoff = controller
	return s
}

// NewChatService 构造。
func NewChatService(generator Generator, repo ChatRepository, cfg config.RetrievalConfig, log *zap.Logger) *ChatService {
	if log == nil {
		log = zap.NewNop()
	}
	return &ChatService{generator: generator, repo: repo, cfg: cfg, log: log}
}

// Ask 执行一次问答准备：召回 → 重排 → 落库 → 调用生成。
func (s *ChatService) Ask(ctx context.Context, rc *retriever.Retriever, req AskRequest) (*AskResult, error) {
	question := strings.TrimSpace(req.Question)
	if question == "" || len([]rune(question)) > 500 {
		return nil, ErrEmptyQuestion
	}
	if req.AppType == "" {
		req.AppType = model.AppTypeCustomer
	}
	sessionKey := req.SessionKey
	if sessionKey == "" {
		sessionKey = newSessionKey()
	}
	userID, anonID := uint64(0), ""
	if req.Identity != nil {
		if req.Identity.LoggedIn {
			userID = req.Identity.UserID
		} else {
			anonID = req.Identity.AnonID
		}
	}
	session, err := s.repo.EnsureSession(ctx, sessionKey, req.AppType, question, userID, anonID)
	if err != nil {
		return nil, err
	}

	history := s.loadHistory(ctx, sessionKey)
	start := time.Now()

	// 人工服务中 / 排队中：机器人停答（FR-23），消息只落库等坐席处理
	sessionStatus := model.SessionBot
	if s.handoff != nil {
		if status, err := s.handoff.Status(ctx, session.ID); err == nil && status != "" {
			sessionStatus = status
		}
	}
	if sessionStatus == model.SessionChatting || sessionStatus == model.SessionWaiting {
		if _, err := s.repo.AppendMessage(ctx, session.ID, model.RoleUser, question, "[]", model.MessageOK, false); err != nil {
			s.log.Warn("append user message failed", zap.Error(err))
		}
		return &AskResult{
			SessionID:     session.ID,
			SessionKey:    sessionKey,
			SessionStatus: sessionStatus,
			History:       history,
			LatencyMS:     int(time.Since(start).Milliseconds()),
		}, nil
	}

	// 用户显式要求人工客服：不检索、不生成、不返回知识库资料，直接入队（用户走查 5）
	if s.handoff != nil && req.AppType == model.AppTypeCustomer && IsExplicitHandoff(question) {
		ticket, err := s.handoff.Request(ctx, session.ID, model.HandoffUserRequest, 2)
		if err != nil {
			s.log.Warn("explicit handoff request failed", zap.Error(err), zap.Uint64("session_id", session.ID))
		} else {
			if _, err := s.repo.AppendMessage(ctx, session.ID, model.RoleUser, question, "[]", model.MessageOK, false); err != nil {
				s.log.Warn("append user message failed", zap.Error(err))
			}
			return &AskResult{
				SessionID:     session.ID,
				SessionKey:    sessionKey,
				SessionStatus: model.SessionWaiting,
				Handoff:       ticket,
				History:       history,
				LatencyMS:     int(time.Since(start).Milliseconds()),
			}, nil
		}
	}

	searcher := rc
	if req.CategoryID > 0 {
		searcher = rc.WithCategory(req.CategoryID)
	}
	recall, err := searcher.Retrieve(ctx, question, s.topK())
	if err != nil {
		return nil, err
	}

	result := &AskResult{
		SessionID:       session.ID,
		SessionKey:      sessionKey,
		RecallCount:     recall.RecallCount,
		BlockedIDs:      recall.BlockedIDs,
		Degraded:        recall.Degraded,
		FilterExpr:      recall.FilterExpr,
		History:         history,
		VisibleTopScore: recall.VisibleTopScore,
		BlockedTopScore: recall.BlockedTopScore,
		SessionStatus:   sessionStatus,
	}

	if recall.RecallCount > 0 {
		reranked, degraded := s.rerank(ctx, question, recall.Items)
		result.Degraded = result.Degraded || degraded
		result.Refs = s.buildRefs(ctx, reranked)
		result.RerankCount = len(result.Refs)
	}

	// 机器人答不上来 → 自动转人工（FR-22），并返回排位
	if s.handoff != nil && s.isUnresolved(recall) {
		ticket, err := s.handoff.Request(ctx, session.ID, model.HandoffUnresolved, 1)
		if err != nil {
			s.log.Warn("handoff request failed", zap.Error(err), zap.Uint64("session_id", session.ID))
		} else {
			result.Handoff = ticket
			result.SessionStatus = model.SessionWaiting
		}
	}

	// 用户消息先落库（失败不阻断问答，但要记录）
	if _, err := s.repo.AppendMessage(ctx, session.ID, model.RoleUser, question, "[]", model.MessageOK, false); err != nil {
		s.log.Warn("append user message failed", zap.Error(err))
	}

	latency := int(time.Since(start).Milliseconds())
	result.LatencyMS = latency
	s.saveRetrieval(ctx, req, sessionKey, question, recall, result, latency)

	// 已转人工：不生成机器人答案（避免"人机同时抢答"）
	if result.Handoff != nil {
		return result, nil
	}

	if len(result.Refs) > 0 && s.generator != nil {
		stream, err := s.generator.Generate(ctx, GenerateRequest{
			Question: question,
			Refs:     refsToMaps(result.Refs),
			History:  history,
		})
		if err != nil {
			s.log.Error("generate stream failed", zap.Error(err))
			return result, nil // 已准备 refs，由 handler 输出 error 帧
		}
		result.Stream = stream
	}
	return result, nil
}

// Finalize 落助手消息（断流也要落已输出部分并标 interrupted）。
func (s *ChatService) Finalize(ctx context.Context, sessionID uint64, answer string, refs []Ref, status string, degraded bool) error {
	if sessionID == 0 {
		return nil
	}
	refsJSON := "[]"
	if len(refs) > 0 {
		if data, err := json.Marshal(refs); err == nil {
			refsJSON = string(data)
		}
	}
	if status == "" {
		status = model.MessageOK
	}
	_, err := s.repo.AppendMessage(ctx, sessionID, model.RoleAssistant, answer, refsJSON, status, degraded)
	return err
}

// Sessions 列出当前身份可见的会话。
func (s *ChatService) Sessions(ctx context.Context, appType string, id *auth.Identity) ([]model.ChatSession, error) {
	userID, anonID := uint64(0), ""
	if id != nil {
		if id.LoggedIn {
			userID = id.UserID
		} else {
			anonID = id.AnonID
		}
	}
	return s.repo.ListSessions(ctx, appType, userID, anonID)
}

// Messages 查询会话消息（校验归属，越界返回 ErrSessionDenied，不泄露存在性）。
func (s *ChatService) Messages(ctx context.Context, sessionKey string, id *auth.Identity) ([]model.ChatMessage, error) {
	sessions, err := s.Sessions(ctx, "", id)
	if err != nil {
		return nil, err
	}
	owned := false
	for _, session := range sessions {
		if session.SessionKey == sessionKey {
			owned = true
			break
		}
	}
	if !owned {
		return nil, ErrSessionDenied
	}
	return s.repo.ListMessages(ctx, sessionKey)
}

// isUnresolved 判断本轮机器人是否"答不上来"：无召回，或可见/被拦截候选相关度都低于阈值。
func (s *ChatService) isUnresolved(recall *retriever.Result) bool {
	if recall.RecallCount == 0 {
		return true
	}
	// 阈值实测：相关问句 visible≈0.16~0.28，无关≈0.04~0.06，取 0.10 作分界
	threshold := s.cfg.HandoffThreshold
	if threshold <= 0 {
		threshold = 0.10
	}
	return recall.VisibleTopScore < threshold && recall.BlockedTopScore < threshold
}

func (s *ChatService) topK() int {
	if s.cfg.RecallTopK > 0 {
		return s.cfg.RecallTopK
	}
	return 20
}

func (s *ChatService) rerank(ctx context.Context, question string, items []dto.RetrieveItem) ([]dto.RetrieveItem, bool) {
	if s.generator == nil || len(items) == 0 {
		return items, false
	}
	reranker, ok := s.generator.(interface {
		Rerank(ctx context.Context, req dto.RerankRequest) (*dto.RerankResult, error)
	})
	if !ok {
		return truncateItems(items, s.topN()), false
	}
	candidates := make([]map[string]any, 0, len(items))
	for _, item := range items {
		row := map[string]any{
			"chunk_id": item.ChunkID,
			"doc_id":   item.DocID,
			"content":  item.Content,
			"score":    item.Score,
		}
		for key, value := range item.Metadata {
			row[key] = value
		}
		candidates = append(candidates, row)
	}
	topN := s.topN()
	timeout := s.cfg.RerankTimeoutMS
	if timeout <= 0 {
		timeout = 600
	}
	resp, err := reranker.Rerank(ctx, dto.RerankRequest{
		Query: question, Candidates: candidates, TopN: topN, TimeoutMS: timeout,
	})
	if err != nil {
		s.log.Warn("rerank failed, fallback to recall order", zap.Error(err))
		return truncateItems(items, topN), true
	}
	out := make([]dto.RetrieveItem, 0, len(resp.Items))
	for _, row := range resp.Items {
		item := dto.RetrieveItem{
			ChunkID:  str(row["chunk_id"]),
			DocID:    str(row["doc_id"]),
			Content:  str(row["content"]),
			Score:    num(row["score"]),
			Metadata: map[string]any{},
		}
		for key, value := range row {
			if key != "chunk_id" && key != "doc_id" && key != "content" && key != "score" {
				item.Metadata[key] = value
			}
		}
		out = append(out, item)
	}
	return out, resp.Degraded
}

func (s *ChatService) topN() int {
	if s.cfg.RerankTopN > 0 {
		return s.cfg.RerankTopN
	}
	return 3
}

func (s *ChatService) buildRefs(ctx context.Context, items []dto.RetrieveItem) []Ref {
	docIDs := make([]string, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		if _, ok := seen[item.DocID]; !ok && item.DocID != "" {
			seen[item.DocID] = struct{}{}
			docIDs = append(docIDs, item.DocID)
		}
	}
	titles, err := s.repo.DocumentTitles(ctx, docIDs)
	if err != nil {
		s.log.Warn("load document titles failed", zap.Error(err))
		titles = map[string]string{}
	}
	refs := make([]Ref, 0, len(items))
	for _, item := range items {
		title := titles[item.DocID]
		if title == "" {
			title = "知识条目 " + item.DocID
		}
		refs = append(refs, Ref{
			ChunkID:     item.ChunkID,
			DocID:       item.DocID,
			Title:       title,
			Version:     str(item.Metadata["doc_version"]),
			SectionPath: str(item.Metadata["section_path"]),
			Content:     item.Content,
			Score:       item.Score,
		})
	}
	return refs
}

func (s *ChatService) loadHistory(ctx context.Context, sessionKey string) []map[string]string {
	rounds := s.cfg.HistoryRounds
	if rounds <= 0 {
		rounds = 6
	}
	rows, err := s.repo.RecentMessages(ctx, sessionKey, rounds*2)
	if err != nil {
		s.log.Warn("load history failed", zap.Error(err))
		return nil
	}
	history := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		history = append(history, map[string]string{"role": row.Role, "content": row.Content})
	}
	return history
}

func (s *ChatService) saveRetrieval(ctx context.Context, req AskRequest, sessionKey, question string, recall *retriever.Result, result *AskResult, latency int) {
	entry := RetrievalEntry{
		RequestID:    req.RequestID,
		SessionKey:   sessionKey,
		AppType:      req.AppType,
		Query:        question,
		FilterExpr:   recall.FilterExpr,
		RecallCount:  recall.RecallCount,
		RerankCount:  result.RerankCount,
		BlockedCount: len(recall.BlockedIDs),
		Degraded:     result.Degraded,
		LatencyMS:    latency,
		RecallIDs:    jsonList(recallItemIDs(recall.Items)),
		RerankIDs:    jsonList(refIDs(result.Refs)),
		BlockedIDs:   jsonList(recall.BlockedIDs),
	}
	if req.Identity != nil {
		if req.Identity.LoggedIn {
			entry.UserID = req.Identity.UserID
		} else {
			entry.AnonID = req.Identity.AnonID
		}
	}
	if len(recall.Items) > 0 {
		entry.TopScore = recall.Items[0].Score
	}
	if err := s.repo.SaveRetrieval(ctx, entry); err != nil {
		s.log.Warn("save retrieval log failed", zap.Error(err))
	}
}

func refsToMaps(refs []Ref) []map[string]any {
	out := make([]map[string]any, 0, len(refs))
	for _, ref := range refs {
		out = append(out, map[string]any{
			"chunk_id": ref.ChunkID, "doc_id": ref.DocID, "title": ref.Title,
			"version": ref.Version, "section_path": ref.SectionPath, "content": ref.Content,
		})
	}
	return out
}

func recallItemIDs(items []dto.RetrieveItem) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ChunkID)
	}
	return ids
}

func refIDs(refs []Ref) []string {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ChunkID)
	}
	return ids
}

func jsonList(values []string) string {
	data, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func truncateItems(items []dto.RetrieveItem, n int) []dto.RetrieveItem {
	if len(items) <= n {
		return items
	}
	return items[:n]
}

func str(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return ""
}

func num(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	default:
		return 0
	}
}

func newSessionKey() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "sess0000000000000000000000000000"
	}
	return hex.EncodeToString(buf)
}
