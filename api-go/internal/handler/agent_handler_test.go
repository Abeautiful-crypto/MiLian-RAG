package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/handler"
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
	"github.com/milian/rag/api-go/internal/service"
)

type agentFakeRepo struct {
	sessions map[uint64]*model.ChatSession
	assigns  map[uint64]*model.ChatAssign
	messages []model.ChatMessage
	seq      uint64
	now      time.Time
}

func newAgentFakeRepo() *agentFakeRepo {
	base := time.Now().Add(-90 * time.Second)
	return &agentFakeRepo{
		sessions: map[uint64]*model.ChatSession{
			1: {ID: 1, SessionKey: "s-1", AppType: model.AppTypeCustomer, UserID: 9, Status: model.SessionBot},
		},
		assigns: map[uint64]*model.ChatAssign{},
		now:     base,
	}
}

func (f *agentFakeRepo) GetSession(_ context.Context, id uint64) (*model.ChatSession, error) {
	session, ok := f.sessions[id]
	if !ok {
		return nil, nil
	}
	copied := *session
	return &copied, nil
}

func (f *agentFakeRepo) UpdateSession(_ context.Context, id uint64, status string, seatID uint64) error {
	if session, ok := f.sessions[id]; ok {
		session.Status = status
		session.SeatID = seatID
	}
	return nil
}

func (f *agentFakeRepo) FindActiveAssign(_ context.Context, sessionID uint64) (*model.ChatAssign, error) {
	for _, assign := range f.assigns {
		if assign.SessionID == sessionID && assign.Status != model.AssignClosed {
			copied := *assign
			return &copied, nil
		}
	}
	return nil, nil
}

func (f *agentFakeRepo) GetAssign(_ context.Context, id uint64) (*model.ChatAssign, error) {
	assign, ok := f.assigns[id]
	if !ok {
		return nil, nil
	}
	copied := *assign
	return &copied, nil
}

func (f *agentFakeRepo) CreateAssign(_ context.Context, assign *model.ChatAssign) error {
	f.seq++
	assign.ID = f.seq
	if assign.QueuedAt.IsZero() {
		assign.QueuedAt = f.now
	}
	copied := *assign
	f.assigns[assign.ID] = &copied
	return nil
}

func (f *agentFakeRepo) UpdateAssign(_ context.Context, id uint64, fields map[string]any) error {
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
		}
	}
	return nil
}

func (f *agentFakeRepo) CountWaitingBefore(_ context.Context, _ int8, _ time.Time) (int, error) {
	return 0, nil
}

func (f *agentFakeRepo) ListQueue(_ context.Context, _ int) ([]service.QueueRow, error) {
	rows := make([]service.QueueRow, 0, len(f.assigns))
	for _, assign := range f.assigns {
		if assign.Status != model.AssignWaiting {
			continue
		}
		session := f.sessions[assign.SessionID]
		rows = append(rows, service.QueueRow{
			AssignID:     assign.ID,
			SessionID:    assign.SessionID,
			SessionKey:   session.SessionKey,
			CustomerName: "林小满",
			AppType:      session.AppType,
			Title:        "发票抬头能改吗",
			Reason:       assign.Reason,
			Priority:     assign.Priority,
			QueuedAt:     assign.QueuedAt,
		})
	}
	return rows, nil
}

func (f *agentFakeRepo) AppendMessage(_ context.Context, sessionID uint64, role, content, _ string, status string, _ bool) (*model.ChatMessage, error) {
	message := model.ChatMessage{SessionID: sessionID, Seq: len(f.messages) + 1, Role: role, Content: content, Status: status}
	f.messages = append(f.messages, message)
	return &message, nil
}

func (f *agentFakeRepo) ListMessages(_ context.Context, _ string) ([]model.ChatMessage, error) {
	return f.messages, nil
}

func newAgentRouter(t *testing.T, repo *agentFakeRepo) http.Handler {
	t.Helper()
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "test-secret"
	cfg.JWT.Expire = time.Hour
	svc := service.NewHandoffService(repo, zap.NewNop()).WithQueue(repo).WithMessages(repo)
	return handler.NewRouter(&handler.Deps{Config: cfg, Log: zap.NewNop(), Handoff: svc})
}

func doAgent(t *testing.T, router http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Buffer
	if body != nil {
		payload, _ := json.Marshal(body)
		reader = bytes.NewBuffer(payload)
	} else {
		reader = bytes.NewBuffer(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestAgentQueue_ReturnsWaitingWithWaitSeconds(t *testing.T) {
	repo := newAgentFakeRepo()
	repo.sessions[2] = &model.ChatSession{ID: 2, SessionKey: "s-2", AppType: model.AppTypeCustomer, Status: model.SessionBot}
	// 造两条排队
	repo.assigns[1] = &model.ChatAssign{ID: 1, SessionID: 1, Status: model.AssignWaiting, Priority: 1, Reason: "unresolved", QueuedAt: time.Now().Add(-90 * time.Second)}
	repo.assigns[2] = &model.ChatAssign{ID: 2, SessionID: 2, Status: model.AssignWaiting, Priority: 2, Reason: "user_request", QueuedAt: time.Now().Add(-10 * time.Second)}
	repo.sessions[1].Status = model.SessionWaiting
	repo.sessions[2].Status = model.SessionWaiting

	router := newAgentRouter(t, repo)
	w := doAgent(t, router, http.MethodGet, "/api/v1/agent/queue", nil, adminToken(t))
	if w.Code != http.StatusOK {
		t.Fatalf("队列应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	var parsed struct {
		Data struct {
			Items []struct {
				AssignID     uint64 `json:"assign_id"`
				CustomerName string `json:"customer_name"`
				WaitSeconds  int    `json:"wait_seconds"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(parsed.Data.Items) != 2 {
		t.Fatalf("应返回 2 条排队，实际 %d", len(parsed.Data.Items))
	}
	if parsed.Data.Items[0].CustomerName == "" || parsed.Data.Items[0].WaitSeconds < 80 {
		t.Fatalf("队列项缺少客户信息或等待时长: %+v", parsed.Data.Items[0])
	}
}

func TestAgentAccept_ThenReplyWritesAgentMessage(t *testing.T) {
	repo := newAgentFakeRepo()
	repo.assigns[1] = &model.ChatAssign{ID: 1, SessionID: 1, Status: model.AssignWaiting, Priority: 1, Reason: "unresolved", QueuedAt: time.Now()}
	repo.sessions[1].Status = model.SessionWaiting
	router := newAgentRouter(t, repo)
	seatToken := adminToken(t)

	accepted := doAgent(t, router, http.MethodPost, "/api/v1/agent/assigns/1/accept", nil, seatToken)
	if accepted.Code != http.StatusOK {
		t.Fatalf("接入应 200，实际 %d: %s", accepted.Code, accepted.Body.String())
	}
	if repo.sessions[1].Status != model.SessionChatting {
		t.Fatalf("接入后会话应 agent_chatting，实际 %s", repo.sessions[1].Status)
	}

	replied := doAgent(t, router, http.MethodPost, "/api/v1/agent/sessions/1/reply", map[string]string{
		"content": "可以改，请在原发票页面点作废重开",
	}, seatToken)
	if replied.Code != http.StatusOK {
		t.Fatalf("回复应 200，实际 %d: %s", replied.Code, replied.Body.String())
	}
	if len(repo.messages) != 1 || repo.messages[0].Role != model.RoleAgent {
		t.Fatalf("坐席回复必须落 agent 消息: %+v", repo.messages)
	}
}

func TestAgentReply_DeniedForOtherSeat(t *testing.T) {
	repo := newAgentFakeRepo()
	repo.sessions[1].Status = model.SessionChatting
	repo.sessions[1].SeatID = 999 // 已被别的坐席接入
	router := newAgentRouter(t, repo)

	w := doAgent(t, router, http.MethodPost, "/api/v1/agent/sessions/1/reply", map[string]string{"content": "hi"}, adminToken(t))
	if w.Code == http.StatusOK {
		t.Fatalf("非本人接入的会话必须拒绝，实际 %d", w.Code)
	}
	if len(repo.messages) != 0 {
		t.Fatal("越权回复不得写入消息")
	}
}

func TestAgentFinish_ReturnsToBot(t *testing.T) {
	repo := newAgentFakeRepo()
	repo.sessions[1].Status = model.SessionChatting
	repo.sessions[1].SeatID = 1
	repo.assigns[1] = &model.ChatAssign{ID: 1, SessionID: 1, Status: model.AssignAssigned, SeatID: 1, QueuedAt: time.Now()}
	router := newAgentRouter(t, repo)

	w := doAgent(t, router, http.MethodPost, "/api/v1/agent/sessions/1/finish", map[string]string{
		"summary": "已指导用户作废重开", "resolution": "resolved",
	}, adminToken(t))
	if w.Code != http.StatusOK {
		t.Fatalf("结束当轮应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	if repo.sessions[1].Status != model.SessionBot {
		t.Fatalf("结束后必须回到 bot（机器人优先），实际 %s", repo.sessions[1].Status)
	}
	if repo.assigns[1].Status != model.AssignClosed || repo.assigns[1].Summary == "" {
		t.Fatalf("分配记录应关闭并写小结: %+v", repo.assigns[1])
	}
}

func TestAgent_RequiresAdmin(t *testing.T) {
	repo := newAgentFakeRepo()
	router := newAgentRouter(t, repo)
	editorToken, _ := jwtx.Sign("test-secret", jwtx.Claims{UserID: 2, Role: auth.RoleEditor}, time.Hour)

	w := doAgent(t, router, http.MethodGet, "/api/v1/agent/queue", nil, editorToken)
	if w.Code != http.StatusForbidden {
		t.Fatalf("editor 不得访问坐席端，实际 %d", w.Code)
	}
}
