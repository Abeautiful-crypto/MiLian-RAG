package service_test

import (
	"context"
	"testing"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/retriever"
	"github.com/milian/rag/api-go/internal/service"
)

type fakeAuditRepo struct {
	writes    []service.AuditEntry
	listCalls []struct{ page, pageSize int }
}

func (f *fakeAuditRepo) Write(_ context.Context, entry service.AuditEntry) error {
	f.writes = append(f.writes, entry)
	return nil
}

func (f *fakeAuditRepo) List(_ context.Context, _ string, _ uint64, page, pageSize int) ([]service.AuditEntry, int64, error) {
	f.listCalls = append(f.listCalls, struct{ page, pageSize int }{page, pageSize})
	return nil, 0, nil
}

func TestAudit_RecordPersistsWhoActionTargetIP(t *testing.T) {
	repo := &fakeAuditRepo{}
	svc := service.NewAuditService(repo)

	entry := service.AuditEntry{
		UserID: 1, UserName: "系统管理员", Action: "kb.delete",
		TargetType: "document", TargetID: "10", IP: "10.0.0.8", Detail: "删除旧制度",
	}
	if err := svc.Record(context.Background(), entry); err != nil {
		t.Fatalf("写审计失败: %v", err)
	}
	if len(repo.writes) != 1 {
		t.Fatalf("应落一条审计，实际 %d", len(repo.writes))
	}
	got := repo.writes[0]
	if got.UserID != 1 || got.Action != "kb.delete" || got.TargetID != "10" || got.IP != "10.0.0.8" {
		t.Fatalf("审计字段不完整: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("审计必须带服务端时间")
	}
}

func TestAudit_ListClampsPagination(t *testing.T) {
	repo := &fakeAuditRepo{}
	svc := service.NewAuditService(repo)

	if _, _, err := svc.List(context.Background(), "", 0, 0, 999); err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(repo.listCalls) != 1 || repo.listCalls[0].page != 1 || repo.listCalls[0].pageSize != 20 {
		t.Fatalf("分页应被夹到 page=1/page_size=20，实际 %+v", repo.listCalls)
	}
}

func TestAudit_NilServiceIsSafe(t *testing.T) {
	var svc *service.AuditService
	if err := svc.Record(context.Background(), service.AuditEntry{Action: "x"}); err != nil {
		t.Fatalf("nil 审计服务不应报错: %v", err)
	}
}

func TestRetrievalLog_ContainsBlockedIDs(t *testing.T) {
	svc, repo, _ := newChatServiceForTest(t)
	identity := &auth.Identity{LoggedIn: true, UserID: 7, Role: auth.RoleStaff, DeptID: 2}
	rc, err := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	if err != nil {
		t.Fatalf("构造检索器失败: %v", err)
	}
	if _, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "staff", Question: "年假几天", SessionKey: "s-log", Identity: identity,
	}); err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if len(repo.logs) != 1 {
		t.Fatalf("每次检索必须写 retrieval_log，实际 %d 条", len(repo.logs))
	}
	entry := repo.logs[0]
	if entry.FilterExpr == "" {
		t.Fatal("retrieval_log 必须记录下推的 filter_expr")
	}
	if entry.RecallCount == 0 {
		t.Fatal("retrieval_log 必须记录 recall_count")
	}
}

type emptySearcher struct{}

func (emptySearcher) Retrieve(context.Context, client.RetrieveRequest) (*client.RetrieveResult, error) {
	return &client.RetrieveResult{}, nil
}

func TestRetrievalLog_NotFoundCaseStillLogged(t *testing.T) {
	repo := newChatFakeRepo()
	generator := &capturingGenerator{}
	cfg := config.RetrievalConfig{RecallTopK: 20, RerankTopN: 3, HistoryRounds: 6, RerankTimeoutMS: 600}
	svc := service.NewChatService(generator, repo, cfg, nil)
	retriever.Configure(emptySearcher{})
	t.Cleanup(func() { retriever.Configure(nil) })

	identity := &auth.Identity{LoggedIn: false, AnonID: "anon-x"}
	rc, _ := retriever.FromCtx(auth.WithContext(context.Background(), identity))
	if _, err := svc.Ask(context.Background(), rc, service.AskRequest{
		AppType: "customer", Question: "没有资料的问题", SessionKey: "s-empty", Identity: identity,
	}); err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if len(repo.logs) != 1 {
		t.Fatal("空召回也必须写 retrieval_log")
	}
	if generator.calls != 0 {
		t.Fatal("空召回不得调用 LLM")
	}
}
