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

// 客户可见的资料（service + public），用于"咨询类问句仍走知识库"的测试。
type customerChatSearcher struct{}

func (customerChatSearcher) Retrieve(context.Context, client.RetrieveRequest) (*client.RetrieveResult, error) {
	return &client.RetrieveResult{
		Items: []dto.RetrieveItem{{
			ChunkID: "2_1", DocID: "2", Content: "客服热线 400-800-1234", Score: 0.9,
			Metadata: map[string]any{"kb_type": "service", "scope": "public", "section_path": "联系方式"},
		}},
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

func TestIsExplicitHandoff(t *testing.T) {
	cases := []struct {
		question string
		want     bool
	}{
		{"我转接到人工客服", true},
		{"转人工", true},
		{"帮我接一下人工客服，谢谢", true},
		{"我要人工服务", true},
		{"人工客服", true},
		{"能不能给我找个真人", true},
		{"我 转 人工 ！", true},
		{"如何联系人工客服？", false},
		{"客服电话是多少", false},
		{"人工客服的工作时间", false},
		{"发票怎么开？", false},
		{"怎么申请退款？", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := service.IsExplicitHandoff(tc.question); got != tc.want {
			t.Errorf("IsExplicitHandoff(%q) = %v, want %v", tc.question, got, tc.want)
		}
	}
}

type fakeHandoff struct {
	status       string
	requests     int
	lastReason   string
	lastPriority int8
}

func (f *fakeHandoff) Status(context.Context, uint64) (string, error) {
	return f.status, nil
}

func (f *fakeHandoff) Request(_ context.Context, sessionID uint64, reason string, priority int8) (*service.HandoffTicket, error) {
	f.requests++
	f.lastReason = reason
	f.lastPriority = priority
	return &service.HandoffTicket{
		AssignID: 7, SessionID: sessionID, Status: "waiting",
		Reason: reason, Priority: priority, QueuePosition: 1,
	}, nil
}

func customerCtx(t *testing.T, searcher retriever.Searcher) (*retriever.Retriever, *auth.Identity) {
	t.Helper()
	retriever.Configure(searcher)
	t.Cleanup(func() { retriever.Configure(nil) })
	identity := &auth.Identity{LoggedIn: true, UserID: 9, Role: auth.RoleCustomer}
	rc, err := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	if err != nil {
		t.Fatalf("构造检索器失败: %v", err)
	}
	return rc, identity
}

func TestExplicitHandoff_SkipsRetrievalAndGeneration(t *testing.T) {
	svc, repo, generator := newChatServiceForTest(t)
	handoff := &fakeHandoff{}
	svc.WithHandoff(handoff)
	rc, identity := customerCtx(t, chatSearcher{})

	result, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "customer", Question: "我转接到人工客服", SessionKey: "c-handoff", Identity: identity,
	})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if result.Handoff == nil {
		t.Fatal("显式要求人工必须返回排队票据")
	}
	if result.SessionStatus != model.SessionWaiting {
		t.Fatalf("会话应进入 agent_waiting，实际 %s", result.SessionStatus)
	}
	if result.Stream != nil {
		t.Fatal("显式转人工不得调用生成流")
	}
	if len(result.Refs) != 0 {
		t.Fatalf("不得返回知识库引用，实际 %d 条", len(result.Refs))
	}
	if generator.calls != 0 {
		t.Fatalf("不得调用 LLM，实际 %d 次", generator.calls)
	}
	if len(repo.logs) != 0 {
		t.Fatalf("不得产生检索日志，实际 %d 条", len(repo.logs))
	}
	if handoff.requests != 1 || handoff.lastReason != model.HandoffUserRequest || handoff.lastPriority != 2 {
		t.Fatalf("应以 user_request/优先级2 入队一次，实际 requests=%d reason=%s priority=%d",
			handoff.requests, handoff.lastReason, handoff.lastPriority)
	}
	if len(repo.appended) != 1 || repo.appended[0].Role != model.RoleUser {
		t.Fatalf("用户消息仍需落库，实际 %+v", repo.appended)
	}
}

func TestConsultQuestion_StillAnswersFromKnowledgeBase(t *testing.T) {
	repo := newChatFakeRepo()
	generator := &capturingGenerator{}
	handoff := &fakeHandoff{}
	svc := service.NewChatService(generator, repo, config.RetrievalConfig{
		RecallTopK: 20, RerankTopN: 3, HistoryRounds: 6, HandoffThreshold: 0.01,
	}, nil).WithHandoff(handoff)
	rc, identity := customerCtx(t, customerChatSearcher{})

	result, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "customer", Question: "如何联系人工客服？", SessionKey: "c-consult", Identity: identity,
	})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if result.Stream != nil {
		_ = result.Stream.Close()
	}
	if handoff.requests != 0 || result.Handoff != nil {
		t.Fatalf("咨询类问句不得转人工，实际 requests=%d handoff=%+v", handoff.requests, result.Handoff)
	}
	if len(repo.logs) == 0 {
		t.Fatal("咨询类问句应走知识库检索并留检索日志")
	}
}
