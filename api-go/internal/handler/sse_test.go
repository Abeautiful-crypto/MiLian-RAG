package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/handler"
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
	"github.com/milian/rag/api-go/internal/retriever"
	"github.com/milian/rag/api-go/internal/service"
)

// customerAuth 返回客户账号的 Bearer（客服端自 F6.1 起必须登录）。
func customerAuth(t *testing.T) string {
	t.Helper()
	token, err := jwtx.Sign("test-secret", jwtx.Claims{UserID: 9, UserName: "回归客户", Role: auth.RoleCustomer}, time.Hour)
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	return "Bearer " + token
}

type sseSearcher struct {
	items []client.RetrieveItem
}

func (s *sseSearcher) Retrieve(context.Context, client.RetrieveRequest) (*client.RetrieveResult, error) {
	return &client.RetrieveResult{Items: s.items, Backend: "local"}, nil
}

type recordedMessage struct {
	Role    string
	Content string
	Status  string
}

type fakeChatRepo struct {
	mu       sync.Mutex
	messages []recordedMessage
	logs     []service.RetrievalEntry
}

func (f *fakeChatRepo) EnsureSession(_ context.Context, key, appType, title string, userID uint64, anonID string) (*model.ChatSession, error) {
	return &model.ChatSession{ID: 1, SessionKey: key, AppType: appType, UserID: userID, AnonID: anonID, Title: title}, nil
}

func (f *fakeChatRepo) AppendMessage(_ context.Context, _ uint64, role, content, _ string, status string, _ bool) (*model.ChatMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = append(f.messages, recordedMessage{Role: role, Content: content, Status: status})
	return &model.ChatMessage{Role: role, Content: content, Status: status}, nil
}

func (f *fakeChatRepo) RecentMessages(context.Context, string, int) ([]model.ChatMessage, error) {
	return nil, nil
}

func (f *fakeChatRepo) ListMessages(context.Context, string) ([]model.ChatMessage, error) {
	return nil, nil
}

func (f *fakeChatRepo) ListSessions(context.Context, string, uint64, string) ([]model.ChatSession, error) {
	return []model.ChatSession{{ID: 1, SessionKey: "s1"}}, nil
}

func (f *fakeChatRepo) DocumentTitles(context.Context, []string) (map[string]string, error) {
	return map[string]string{"1": "员工手册"}, nil
}

func (f *fakeChatRepo) SaveRetrieval(_ context.Context, entry service.RetrievalEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logs = append(f.logs, entry)
	return nil
}

func (f *fakeChatRepo) lastAssistant() recordedMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.messages) - 1; i >= 0; i-- {
		if f.messages[i].Role == model.RoleAssistant {
			return f.messages[i]
		}
	}
	return recordedMessage{}
}

type fixedGenerator struct {
	body  string
	calls int
}

func (g *fixedGenerator) Generate(context.Context, service.GenerateRequest) (io.ReadCloser, error) {
	g.calls++
	return io.NopCloser(strings.NewReader(g.body)), nil
}

type blockingGenerator struct{}

func (g *blockingGenerator) Generate(ctx context.Context, _ service.GenerateRequest) (io.ReadCloser, error) {
	reader, writer := io.Pipe()
	go func() {
		_, _ = writer.Write([]byte("data: {\"type\":\"delta\",\"delta\":\"年假\"}\n\n"))
		<-ctx.Done()
		_ = writer.CloseWithError(ctx.Err())
	}()
	return reader, nil
}

func newChatRouter(t *testing.T, repo *fakeChatRepo, generator service.Generator, items []client.RetrieveItem) http.Handler {
	t.Helper()
	retriever.Configure(&sseSearcher{items: items})
	t.Cleanup(func() { retriever.Configure(nil) })

	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.Expire = time.Hour
	cfg.Retrieval = config.RetrievalConfig{RecallTopK: 20, RerankTopN: 3, HistoryRounds: 6}

	chat := service.NewChatService(generator, repo, cfg.Retrieval, zap.NewNop())
	return handler.NewRouter(&handler.Deps{Config: cfg, Log: zap.NewNop(), Chat: chat})
}

func sseHit() []client.RetrieveItem {
	return []client.RetrieveItem{{
		ChunkID: "1_1", DocID: "1", Content: "年假天数按工龄计算，满一年为五天。", Score: 0.9,
		Metadata: map[string]any{"kb_type": "service", "scope": "public", "section_path": "假期管理", "seq": float64(1)},
	}}
}

func TestSSE_EmitsRefsDeltaAndDone(t *testing.T) {
	repo := &fakeChatRepo{}
	generator := &fixedGenerator{body: "data: {\"type\":\"delta\",\"delta\":\"年假\"}\n\n" +
		"data: {\"type\":\"delta\",\"delta\":\"五天\"}\n\ndata: [DONE]\n\n"}
	router := newChatRouter(t, repo, generator, sseHit())

	body := `{"app_type":"customer","question":"年假几天","session_id":"s1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/stream", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", customerAuth(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	output := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("SSE 应 200，实际 %d: %s", w.Code, output)
	}
	if !strings.Contains(output, `"type":"refs"`) {
		t.Fatalf("必须先下发 refs 帧: %s", output)
	}
	if !strings.Contains(output, `"delta":"年假"`) || !strings.Contains(output, `"delta":"五天"`) {
		t.Fatalf("逐字 delta 缺失: %s", output)
	}
	if !strings.Contains(output, "data: [DONE]") {
		t.Fatalf("缺少 DONE 帧: %s", output)
	}
	if strings.Index(output, `"type":"refs"`) > strings.Index(output, `"delta"`) {
		t.Fatal("refs 帧应在首个 delta 之前")
	}

	last := repo.lastAssistant()
	if last.Content != "年假五天" {
		t.Fatalf("助手消息应为累计输出，实际 %q", last.Content)
	}
	if last.Status != model.MessageOK {
		t.Fatalf("正常结束应为 ok，实际 %s", last.Status)
	}
	if len(repo.logs) != 1 || repo.logs[0].BlockedCount != 0 {
		t.Fatalf("必须写 retrieval_log: %+v", repo.logs)
	}
}

func TestStreamCancel_MarksInterruptedAndKeepsOutput(t *testing.T) {
	repo := &fakeChatRepo{}
	router := newChatRouter(t, repo, &blockingGenerator{}, sseHit())

	ctx, cancel := context.WithCancel(context.Background())
	body := `{"app_type":"customer","question":"年假几天","session_id":"s1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/stream", strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", customerAuth(t))

	done := make(chan struct{})
	go func() {
		defer close(done)
		router.ServeHTTP(httptest.NewRecorder(), req)
	}()

	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("客户端断开后 handler 必须退出")
	}

	last := repo.lastAssistant()
	if last.Status != model.MessageInterrupted {
		t.Fatalf("断流必须标 interrupted，实际 %s", last.Status)
	}
	if !strings.Contains(last.Content, "年假") {
		t.Fatalf("断流应保留已输出内容，实际 %q", last.Content)
	}
}

func TestSSE_NoRefsUsesFixedPhraseWithoutLLM(t *testing.T) {
	repo := &fakeChatRepo{}
	generator := &fixedGenerator{body: "data: [DONE]\n\n"}
	router := newChatRouter(t, repo, generator, nil)

	body := `{"app_type":"customer","question":"年假几天"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/stream", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", customerAuth(t))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	output := w.Body.String()
	if !strings.Contains(output, "未检索到相关内容") {
		t.Fatalf("无资料必须走固定话术: %s", output)
	}
	if generator.calls != 0 {
		t.Fatal("无资料时不得调用 LLM")
	}
}

func TestSSE_StaffRequiresLogin(t *testing.T) {
	repo := &fakeChatRepo{}
	router := newChatRouter(t, repo, &fixedGenerator{}, sseHit())

	body := `{"app_type":"staff","question":"年假几天"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/stream", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("员工端未登录应 401，实际 %d", w.Code)
	}
	var parsed map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("401 响应应为 JSON: %v", err)
	}
}
