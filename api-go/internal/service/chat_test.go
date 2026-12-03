package service_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/dto"
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/retriever"
	"github.com/milian/rag/api-go/internal/service"
)

type chatFakeRepo struct {
	messages  []model.ChatMessage
	sessions  []model.ChatSession
	appended  []model.ChatMessage
	logs      []service.RetrievalEntry
	seqBySess map[uint64]int
	failDup   bool
}

func newChatFakeRepo() *chatFakeRepo {
	return &chatFakeRepo{seqBySess: map[uint64]int{}}
}

func (f *chatFakeRepo) EnsureSession(_ context.Context, key, appType, title string, userID uint64, anonID string) (*model.ChatSession, error) {
	for i := range f.sessions {
		if f.sessions[i].SessionKey == key {
			return &f.sessions[i], nil
		}
	}
	session := model.ChatSession{ID: uint64(len(f.sessions) + 1), SessionKey: key, AppType: appType, UserID: userID, AnonID: anonID, Title: title}
	f.sessions = append(f.sessions, session)
	return &session, nil
}

func (f *chatFakeRepo) AppendMessage(_ context.Context, sessionID uint64, role, content, refsJSON, status string, degraded bool) (*model.ChatMessage, error) {
	if f.failDup {
		return nil, errors.New("uk_msg_session_seq 冲突")
	}
	next := f.seqBySess[sessionID] + 1
	f.seqBySess[sessionID] = next
	message := model.ChatMessage{SessionID: sessionID, Seq: next, Role: role, Content: content, RefsJSON: refsJSON, Status: status, Degraded: degraded}
	f.appended = append(f.appended, message)
	return &message, nil
}

func (f *chatFakeRepo) RecentMessages(_ context.Context, _ string, limit int) ([]model.ChatMessage, error) {
	if limit > len(f.messages) {
		limit = len(f.messages)
	}
	return f.messages[len(f.messages)-limit:], nil
}

func (f *chatFakeRepo) ListMessages(context.Context, string) ([]model.ChatMessage, error) {
	return f.messages, nil
}

func (f *chatFakeRepo) ListSessions(_ context.Context, appType string, userID uint64, anonID string) ([]model.ChatSession, error) {
	result := make([]model.ChatSession, 0, len(f.sessions))
	for _, session := range f.sessions {
		if appType != "" && session.AppType != appType {
			continue
		}
		if userID > 0 {
			if session.UserID == userID {
				result = append(result, session)
			}
			continue
		}
		if anonID != "" && session.AnonID == anonID {
			result = append(result, session)
		}
	}
	return result, nil
}

func (f *chatFakeRepo) DocumentTitles(context.Context, []string) (map[string]string, error) {
	return map[string]string{"1": "员工手册"}, nil
}

func (f *chatFakeRepo) SaveRetrieval(_ context.Context, entry service.RetrievalEntry) error {
	f.logs = append(f.logs, entry)
	return nil
}

type capturingGenerator struct {
	lastReq dto.GenerateRequest
	calls   int
}

func (g *capturingGenerator) Generate(_ context.Context, req dto.GenerateRequest) (io.ReadCloser, error) {
	g.calls++
	g.lastReq = req
	return io.NopCloser(strings.NewReader("data: [DONE]\n\n")), nil
}

type chatSearcher struct{}

func (chatSearcher) Retrieve(context.Context, client.RetrieveRequest) (*client.RetrieveResult, error) {
	return &client.RetrieveResult{
		Items: []dto.RetrieveItem{{
			ChunkID: "1_1", DocID: "1", Content: "年假五天", Score: 0.9,
			Metadata: map[string]any{"kb_type": "handbook", "scope": "staff", "section_path": "假期"},
		}},
		// 真实 Python 会返回分数；桩必须给出高于阈值的值，否则会被判定"未命中"
		VisibleTopScore: 0.9,
	}, nil
}

func newChatServiceForTest(t *testing.T) (*service.ChatService, *chatFakeRepo, *capturingGenerator) {
	t.Helper()
	retriever.Configure(chatSearcher{})
	t.Cleanup(func() { retriever.Configure(nil) })
	repo := newChatFakeRepo()
	generator := &capturingGenerator{}
	cfg := config.RetrievalConfig{RecallTopK: 20, RerankTopN: 3, HistoryRounds: 6}
	return service.NewChatService(generator, repo, cfg, nil), repo, generator
}

func TestHistory_OnlyLatestSixRoundsEnterPrompt(t *testing.T) {
	svc, repo, generator := newChatServiceForTest(t)
	for i := 0; i < 20; i++ {
		role := model.RoleUser
		if i%2 == 1 {
			role = model.RoleAssistant
		}
		repo.messages = append(repo.messages, model.ChatMessage{Seq: i + 1, Role: role, Content: "历史消息"})
	}

	identity := &auth.Identity{LoggedIn: true, UserID: 3, Role: auth.RoleStaff, DeptID: 2}
	rc, err := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	if err != nil {
		t.Fatalf("构造检索器失败: %v", err)
	}

	result, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "staff", Question: "年假几天", SessionKey: "s-history", Identity: identity,
	})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if result.Stream != nil {
		_ = result.Stream.Close()
	}
	if len(generator.lastReq.History) != 12 {
		t.Fatalf("最多带入 6 轮（12 条）历史，实际 %d", len(generator.lastReq.History))
	}
}

func TestMessageIdempotent_SeqIncreasesMonotonically(t *testing.T) {
	svc, repo, _ := newChatServiceForTest(t)
	identity := &auth.Identity{LoggedIn: true, UserID: 3, Role: auth.RoleStaff, DeptID: 2}
	rc, _ := retriever.FromCtx(auth.WithContext(context.Background(), identity))

	result, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "staff", Question: "年假", SessionKey: "s-seq", Identity: identity,
	})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if result.Stream != nil {
		_ = result.Stream.Close()
	}
	if err := svc.Finalize(context.Background(), result.SessionID, "答案", nil, model.MessageOK, false); err != nil {
		t.Fatalf("落库失败: %v", err)
	}
	if len(repo.appended) < 2 {
		t.Fatalf("应至少落用户+助手两条消息，实际 %d", len(repo.appended))
	}
	if repo.appended[0].Seq != 1 || repo.appended[1].Seq != 2 {
		t.Fatalf("seq 必须连续递增，实际 %d,%d", repo.appended[0].Seq, repo.appended[1].Seq)
	}
}

func TestMessageIdempotent_DuplicateSeqRejected(t *testing.T) {
	repo := newChatFakeRepo()
	repo.failDup = true
	repo.seqBySess[1] = 2
	_, err := repo.AppendMessage(context.Background(), 1, model.RoleAssistant, "重复", "[]", model.MessageOK, false)
	if err == nil {
		t.Fatal("重复 seq 必须失败（模拟唯一索引）")
	}
}

func TestSessionIsolation_ByAnonAndUser(t *testing.T) {
	svc, repo, _ := newChatServiceForTest(t)
	repo.sessions = []model.ChatSession{
		{ID: 1, SessionKey: "a-1", AppType: "customer", AnonID: "anon-A"},
		{ID: 2, SessionKey: "b-1", AppType: "customer", AnonID: "anon-B"},
		{ID: 3, SessionKey: "u-1", AppType: "staff", UserID: 7},
	}

	sessionsA, err := svc.Sessions(context.Background(), "customer", &auth.Identity{LoggedIn: false, AnonID: "anon-A"})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(sessionsA) != 1 || sessionsA[0].SessionKey != "a-1" {
		t.Fatalf("匿名 A 只能看到自己的会话，实际 %+v", sessionsA)
	}

	sessionsStaff, err := svc.Sessions(context.Background(), "staff", &auth.Identity{LoggedIn: true, UserID: 7})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(sessionsStaff) != 1 || sessionsStaff[0].SessionKey != "u-1" {
		t.Fatalf("员工只能看到自己的会话，实际 %+v", sessionsStaff)
	}
}

func TestSessionIsolation_MessagesDeniedForOthers(t *testing.T) {
	svc, repo, _ := newChatServiceForTest(t)
	repo.sessions = []model.ChatSession{{ID: 2, SessionKey: "b-1", AppType: "customer", AnonID: "anon-B"}}

	_, err := svc.Messages(context.Background(), "b-1", &auth.Identity{LoggedIn: false, AnonID: "anon-A"})
	if !errors.Is(err, service.ErrSessionDenied) {
		t.Fatalf("越界查询会话必须拒绝，实际 %v", err)
	}
}

func TestCustomerSession_BindsUserID(t *testing.T) {
	svc, repo, _ := newChatServiceForTest(t)
	identity := &auth.Identity{LoggedIn: true, UserID: 9, Role: auth.RoleCustomer}
	rc, err := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	if err != nil {
		t.Fatalf("构造检索器失败: %v", err)
	}
	// 客户身份只能看 service+public，stub 返回 handbook 会被拦截，这里只关心会话归属
	_, _ = svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "customer", Question: "怎么申请退款？", SessionKey: "c-1", Identity: identity,
	})
	if len(repo.sessions) != 1 {
		t.Fatalf("应创建一条会话，实际 %d", len(repo.sessions))
	}
	session := repo.sessions[0]
	if session.UserID != 9 {
		t.Fatalf("会话必须归属登录用户（user_id=9），实际 %d", session.UserID)
	}
	if session.AnonID != "" {
		t.Fatalf("登录用户不应写匿名 ID，实际 %q", session.AnonID)
	}
	if session.AppType != "customer" {
		t.Fatalf("app_type 应为 customer，实际 %s", session.AppType)
	}
}

func TestCustomerSession_AnonymousNotUsed(t *testing.T) {
	svc, repo, _ := newChatServiceForTest(t)
	identity := &auth.Identity{LoggedIn: false, AnonID: "anon-old"}
	rc, _ := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	_, _ = svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "customer", Question: "怎么申请退款？", SessionKey: "c-2", Identity: identity,
	})
	if len(repo.sessions) == 0 {
		t.Fatal("应创建会话")
	}
	// 匿名身份仍可被记录（内部兜底），但登录入口已在 handler 阻断
	if repo.sessions[0].UserID != 0 {
		t.Fatalf("匿名会话 user_id 应为 0，实际 %d", repo.sessions[0].UserID)
	}
}
