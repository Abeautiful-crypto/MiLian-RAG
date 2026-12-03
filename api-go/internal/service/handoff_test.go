package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/retriever"
	"github.com/milian/rag/api-go/internal/service"
)

type fakeHandoffRepo struct {
	sessions map[uint64]*model.ChatSession
	assigns  map[uint64]*model.ChatAssign
	seq      uint64
	now      time.Time
}

func newFakeHandoffRepo() *fakeHandoffRepo {
	return &fakeHandoffRepo{
		sessions: map[uint64]*model.ChatSession{
			1: {ID: 1, SessionKey: "s-1", AppType: model.AppTypeCustomer, Status: model.SessionBot},
		},
		assigns: map[uint64]*model.ChatAssign{},
		now:     time.Now(),
	}
}

func (f *fakeHandoffRepo) GetSession(_ context.Context, id uint64) (*model.ChatSession, error) {
	session, ok := f.sessions[id]
	if !ok {
		return nil, nil
	}
	copied := *session
	return &copied, nil
}

func (f *fakeHandoffRepo) UpdateSession(_ context.Context, id uint64, status string, seatID uint64) error {
	if session, ok := f.sessions[id]; ok {
		session.Status = status
		session.SeatID = seatID
	}
	return nil
}

func (f *fakeHandoffRepo) FindActiveAssign(_ context.Context, sessionID uint64) (*model.ChatAssign, error) {
	for _, assign := range f.assigns {
		if assign.SessionID == sessionID && (assign.Status == model.AssignWaiting || assign.Status == model.AssignAssigned) {
			copied := *assign
			return &copied, nil
		}
	}
	return nil, nil
}

func (f *fakeHandoffRepo) GetAssign(_ context.Context, id uint64) (*model.ChatAssign, error) {
	assign, ok := f.assigns[id]
	if !ok {
		return nil, nil
	}
	copied := *assign
	return &copied, nil
}

func (f *fakeHandoffRepo) CreateAssign(_ context.Context, assign *model.ChatAssign) error {
	f.seq++
	assign.ID = f.seq
	copied := *assign
	f.assigns[assign.ID] = &copied
	return nil
}

func (f *fakeHandoffRepo) UpdateAssign(_ context.Context, id uint64, fields map[string]any) error {
	assign, ok := f.assigns[id]
	if !ok {
		return service.ErrAssignNotFound
	}
	for key, value := range fields {
		switch key {
		case "status":
			assign.Status, _ = value.(string)
		case "seat_id":
			assign.SeatID, _ = value.(uint64)
		case "summary":
			assign.Summary, _ = value.(string)
		case "resolution":
			assign.Resolution, _ = value.(string)
		}
	}
	return nil
}

func (f *fakeHandoffRepo) CountWaitingBefore(_ context.Context, priority int8, queuedAt time.Time) (int, error) {
	count := 0
	for _, assign := range f.assigns {
		if assign.Status != model.AssignWaiting || assign.ID == 0 {
			continue
		}
		if assign.Priority > priority || (assign.Priority == priority && assign.QueuedAt.Before(queuedAt)) {
			count++
		}
	}
	return count, nil
}

func TestCanTransition_Guards(t *testing.T) {
	allowed := [][2]string{
		{model.SessionBot, model.SessionWaiting},
		{model.SessionWaiting, model.SessionChatting},
		{model.SessionChatting, model.SessionBot},
		{model.SessionChatting, model.SessionClosed},
	}
	for _, pair := range allowed {
		if !service.CanTransition(pair[0], pair[1]) {
			t.Fatalf("应允许 %s → %s", pair[0], pair[1])
		}
	}
	denied := [][2]string{
		{model.SessionBot, model.SessionChatting},     // 必须先排队
		{model.SessionWaiting, model.SessionBot},      // 未接入不能回到 bot
		{model.SessionClosed, model.SessionBot},       // 关闭不可复活
		{model.SessionChatting, model.SessionWaiting}, // 不能退回排队
		{"unknown", model.SessionBot},
	}
	for _, pair := range denied {
		if service.CanTransition(pair[0], pair[1]) {
			t.Fatalf("不应允许 %s → %s", pair[0], pair[1])
		}
	}
}

func TestHandoff_RequestIsIdempotent(t *testing.T) {
	repo := newFakeHandoffRepo()
	svc := service.NewHandoffService(repo, nil)
	ctx := context.Background()

	first, err := svc.Request(ctx, 1, model.HandoffUnresolved, 1)
	if err != nil {
		t.Fatalf("首次转人工失败: %v", err)
	}
	if first.QueuePosition != 1 {
		t.Fatalf("第一个排队位置应为 1，实际 %d", first.QueuePosition)
	}
	second, err := svc.Request(ctx, 1, model.HandoffUserRequest, 2)
	if err != nil {
		t.Fatalf("重复转人工应幂等: %v", err)
	}
	if second.AssignID != first.AssignID {
		t.Fatalf("重复触发不应产生新记录: %d vs %d", first.AssignID, second.AssignID)
	}
	if len(repo.assigns) != 1 {
		t.Fatalf("应只有一条分配记录，实际 %d", len(repo.assigns))
	}
	if repo.sessions[1].Status != model.SessionWaiting {
		t.Fatalf("会话应进入 agent_waiting，实际 %s", repo.sessions[1].Status)
	}
}

func TestHandoff_RequestRejectedWhileChatting(t *testing.T) {
	repo := newFakeHandoffRepo()
	repo.sessions[1].Status = model.SessionChatting
	svc := service.NewHandoffService(repo, nil)

	if _, err := svc.Request(context.Background(), 1, model.HandoffUnresolved, 1); !errors.Is(err, service.ErrAlreadyInService) {
		t.Fatalf("人工服务中再次排队应拒绝，实际 %v", err)
	}
}

func TestHandoff_AcceptAndFinishRound(t *testing.T) {
	repo := newFakeHandoffRepo()
	svc := service.NewHandoffService(repo, nil)
	ctx := context.Background()

	ticket, _ := svc.Request(ctx, 1, model.HandoffUnresolved, 1)
	assign, err := svc.Accept(ctx, ticket.AssignID, 7)
	if err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	if assign.Status != model.AssignAssigned || repo.sessions[1].Status != model.SessionChatting {
		t.Fatalf("接入后状态不对: assign=%s session=%s", assign.Status, repo.sessions[1].Status)
	}

	if err := svc.FinishRound(ctx, 1, "已指导用户作废重开", "resolved"); err != nil {
		t.Fatalf("结束当轮失败: %v", err)
	}
	if repo.sessions[1].Status != model.SessionBot {
		t.Fatalf("结束当轮后应回到 bot（机器人优先），实际 %s", repo.sessions[1].Status)
	}
	for _, item := range repo.assigns {
		if item.Status != model.AssignClosed || item.Summary == "" {
			t.Fatalf("分配记录应关闭并写小结: %+v", item)
		}
	}

	// 回到 bot 后可以再次转人工（新一轮）
	if _, err := svc.Request(ctx, 1, model.HandoffUnresolved, 1); err != nil {
		t.Fatalf("回到 bot 后应可再次转人工: %v", err)
	}
}

func TestHandoff_AcceptTwiceRejected(t *testing.T) {
	repo := newFakeHandoffRepo()
	svc := service.NewHandoffService(repo, nil)
	ctx := context.Background()
	ticket, _ := svc.Request(ctx, 1, model.HandoffUnresolved, 1)

	if _, err := svc.Accept(ctx, ticket.AssignID, 7); err != nil {
		t.Fatalf("首次接入失败: %v", err)
	}
	if _, err := svc.Accept(ctx, ticket.AssignID, 8); !errors.Is(err, service.ErrInvalidTransition) {
		t.Fatalf("同一排队记录不能被两个坐席接入，实际 %v", err)
	}
}

// ---------- ChatService 集成：人工期间停答 + 未命中自动转人工 ----------

type fakeHandoffController struct {
	status   string
	requests int
	ticket   *service.HandoffTicket
}

func (f *fakeHandoffController) Status(context.Context, uint64) (string, error) {
	return f.status, nil
}

func (f *fakeHandoffController) Request(context.Context, uint64, string, int8) (*service.HandoffTicket, error) {
	f.requests++
	if f.ticket != nil {
		return f.ticket, nil
	}
	return &service.HandoffTicket{AssignID: 1, SessionID: 1, Status: model.AssignWaiting, QueuePosition: 1}, nil
}

type emptySearcherForHandoff struct{}

func (emptySearcherForHandoff) Retrieve(context.Context, client.RetrieveRequest) (*client.RetrieveResult, error) {
	return &client.RetrieveResult{}, nil
}

func newHandoffChatService(t *testing.T, searcher retriever.Searcher, controller *fakeHandoffController) (*service.ChatService, *chatFakeRepo, *capturingGenerator) {
	t.Helper()
	retriever.Configure(searcher)
	t.Cleanup(func() { retriever.Configure(nil) })
	repo := newChatFakeRepo()
	generator := &capturingGenerator{}
	cfg := config.RetrievalConfig{RecallTopK: 20, RerankTopN: 3, HistoryRounds: 6, HandoffThreshold: 0.2}
	svc := service.NewChatService(generator, repo, cfg, nil).WithHandoff(controller)
	return svc, repo, generator
}

func TestChat_StopsLlmWhileAgentHandling(t *testing.T) {
	controller := &fakeHandoffController{status: model.SessionChatting}
	svc, _, generator := newHandoffChatService(t, emptySearcherForHandoff{}, controller)

	identity := &auth.Identity{LoggedIn: true, UserID: 9, Role: auth.RoleCustomer}
	rc, _ := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	result, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "customer", Question: "还能再问一个吗", SessionKey: "h-1", Identity: identity,
	})
	if err != nil {
		t.Fatalf("人工期间提问不应报错: %v", err)
	}
	if generator.calls != 0 {
		t.Fatal("人工服务期间机器人不得调用 LLM（否则人机抢答）")
	}
	if result.Stream != nil {
		t.Fatal("人工服务期间不应返回生成流")
	}
	if result.SessionStatus != model.SessionChatting {
		t.Fatalf("应回传 agent_chatting，实际 %s", result.SessionStatus)
	}
}

func TestChat_AutoHandoffWhenUnresolved(t *testing.T) {
	controller := &fakeHandoffController{status: model.SessionBot}
	svc, _, generator := newHandoffChatService(t, emptySearcherForHandoff{}, controller)

	identity := &auth.Identity{LoggedIn: true, UserID: 9, Role: auth.RoleCustomer}
	rc, _ := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	result, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "customer", Question: "会员积分怎么兑换机票", SessionKey: "h-2", Identity: identity,
	})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if controller.requests != 1 {
		t.Fatalf("未命中应触发一次转人工，实际 %d", controller.requests)
	}
	if result.Handoff == nil || result.SessionStatus != model.SessionWaiting {
		t.Fatalf("应返回排队票据并置 agent_waiting: %+v", result)
	}
	if generator.calls != 0 || result.Stream != nil {
		t.Fatal("转人工后不应再生成机器人答案")
	}
}

func TestChat_NoHandoffWhenMatched(t *testing.T) {
	controller := &fakeHandoffController{status: model.SessionBot}
	svc, _, generator := newHandoffChatService(t, chatSearcher{}, controller)

	identity := &auth.Identity{LoggedIn: true, UserID: 3, Role: auth.RoleStaff, DeptID: 2}
	rc, _ := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	result, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "staff", Question: "年假几天", SessionKey: "h-3", Identity: identity,
	})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if controller.requests != 0 {
		t.Fatal("命中时不得转人工")
	}
	if result.Handoff != nil {
		t.Fatal("命中时不应返回排队票据")
	}
	if generator.calls != 1 {
		t.Fatalf("命中时应调用一次生成，实际 %d", generator.calls)
	}
}
