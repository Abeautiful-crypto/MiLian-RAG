package retriever_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/retriever"
)

type fakeSearcher struct {
	response *client.RetrieveResult
	err      error
	lastReq  *client.RetrieveRequest
	calls    int
}

func (f *fakeSearcher) Retrieve(_ context.Context, req client.RetrieveRequest) (*client.RetrieveResult, error) {
	f.calls++
	f.lastReq = &req
	if f.err != nil {
		return nil, f.err
	}
	return f.response, nil
}

func withIdentity(id *auth.Identity) context.Context {
	return auth.WithContext(context.Background(), id)
}

func configure(t *testing.T, searcher retriever.Searcher) {
	t.Helper()
	retriever.Configure(searcher)
	t.Cleanup(func() { retriever.Configure(nil) })
}

func TestFromCtx_AnonymousHardcodesServicePublic(t *testing.T) {
	configure(t, &fakeSearcher{})
	// 即使请求里带了 kb_type/scope，身份仍是匿名客服（参数不可信）
	ctx := withIdentity(&auth.Identity{LoggedIn: false, AppType: auth.AppCustomer, AnonID: "a1"})

	r, err := retriever.FromCtx(ctx)
	if err != nil {
		t.Fatalf("客服匿名应可构造检索器: %v", err)
	}
	filter := r.Filter()
	if len(filter.KbTypes) != 1 || filter.KbTypes[0] != "service" {
		t.Fatalf("客服端 kb_type 必须硬编码 service，实际 %v", filter.KbTypes)
	}
	if len(filter.Scopes) != 1 || filter.Scopes[0] != "public" {
		t.Fatalf("客服端 scope 必须硬编码 public，实际 %v", filter.Scopes)
	}
	if filter.AllowConfidential {
		t.Fatal("客服端不得允许 confidential")
	}
}

func TestFromCtx_StaffIncludesDeptAndConfidential(t *testing.T) {
	configure(t, &fakeSearcher{})
	ctx := withIdentity(&auth.Identity{UserID: 3, Role: auth.RoleStaff, DeptID: 2, LoggedIn: true})

	r, err := retriever.FromCtx(ctx)
	if err != nil {
		t.Fatalf("员工应可构造检索器: %v", err)
	}
	filter := r.Filter()
	if strings.Join(filter.KbTypes, ",") != "handbook,work" {
		t.Fatalf("员工端 kb_type 应含 handbook/work，实际 %v", filter.KbTypes)
	}
	if !filter.AllowConfidential || filter.DeptID != 2 {
		t.Fatalf("员工端应允许本部门机密，实际 %+v", filter)
	}
}

func TestFromCtx_AdminCanCrossKb(t *testing.T) {
	configure(t, &fakeSearcher{})
	ctx := withIdentity(&auth.Identity{UserID: 1, Role: auth.RoleAdmin, DeptID: 1, LoggedIn: true})

	r, _ := retriever.FromCtx(ctx)
	filter := r.Filter()
	if len(filter.KbTypes) != 3 {
		t.Fatalf("管理端应可跨三个知识库，实际 %v", filter.KbTypes)
	}
}

func TestFromCtx_RequiresIdentity(t *testing.T) {
	if _, err := retriever.FromCtx(context.Background()); !errors.Is(err, retriever.ErrUnauthenticated) {
		t.Fatalf("无身份必须拒绝检索，实际 %v", err)
	}
}

func TestFilterExpr_CustomerShape(t *testing.T) {
	filter := retriever.Filter{KbTypes: []string{"service"}, Scopes: []string{"public"}}
	expr := filter.FilterExpr()
	if expr != `kb_type in ["service"] and scope in ["public"]` {
		t.Fatalf("客户过滤表达式不对: %s", expr)
	}
}

func TestFilterExpr_StaffShape(t *testing.T) {
	filter := retriever.Filter{
		KbTypes:           []string{"handbook", "work"},
		Scopes:            []string{"public", "staff"},
		DeptID:            2,
		AllowConfidential: true,
	}
	expr := filter.FilterExpr()
	want := `kb_type in ["handbook","work"] and (scope in ["public","staff"] or (scope == "confidential" and dept_id == 2))`
	if expr != want {
		t.Fatalf("员工过滤表达式不对:\n got=%s\nwant=%s", expr, want)
	}
}

func TestRetrieve_PushesFilterAndReturnsItems(t *testing.T) {
	searcher := &fakeSearcher{response: &client.RetrieveResult{
		Items: []client.RetrieveItem{
			{ChunkID: "1_1", DocID: "1", Content: "年假五天", Metadata: map[string]any{"kb_type": "service", "scope": "public"}},
		},
		BlockedIDs: []string{"2_1"},
		Backend:    "milvus",
	}}
	configure(t, searcher)
	r, _ := retriever.FromCtx(withIdentity(&auth.Identity{LoggedIn: false, AppType: auth.AppCustomer}))

	result, err := r.Retrieve(context.Background(), "年假几天", 20)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if searcher.lastReq.FilterExpr != `kb_type in ["service"] and scope in ["public"]` {
		t.Fatalf("过滤必须下推，实际 %s", searcher.lastReq.FilterExpr)
	}
	if result.RecallCount != 1 || len(result.BlockedIDs) != 1 {
		t.Fatalf("结果统计不对: %+v", result)
	}
}

func TestRetrieve_RejectsOutOfScopeItem(t *testing.T) {
	searcher := &fakeSearcher{response: &client.RetrieveResult{
		Items: []client.RetrieveItem{
			{ChunkID: "9_1", DocID: "9", Content: "机密薪酬", Metadata: map[string]any{"kb_type": "handbook", "scope": "confidential", "dept_id": float64(3)}},
		},
	}}
	configure(t, searcher)
	r, _ := retriever.FromCtx(withIdentity(&auth.Identity{LoggedIn: false, AppType: auth.AppCustomer}))

	if _, err := r.Retrieve(context.Background(), "薪酬", 20); err == nil {
		t.Fatal("越权结果必须被拦截（双保险）")
	}
}

func TestRetrieve_EmptyQueryRejected(t *testing.T) {
	configure(t, &fakeSearcher{})
	r, _ := retriever.FromCtx(withIdentity(&auth.Identity{LoggedIn: false}))
	if _, err := r.Retrieve(context.Background(), "   ", 20); err == nil {
		t.Fatal("空问题必须拒绝")
	}
}

func TestRetrieve_SearcherErrorPropagates(t *testing.T) {
	configure(t, &fakeSearcher{err: errors.New("ai-service 超时")})
	r, _ := retriever.FromCtx(withIdentity(&auth.Identity{LoggedIn: false}))
	if _, err := r.Retrieve(context.Background(), "年假", 20); err == nil {
		t.Fatal("上游错误必须向上传播")
	}
}

func TestFilterExpr_WithCategory(t *testing.T) {
	filter := retriever.Filter{
		KbTypes: []string{"handbook"}, Scopes: []string{"public", "staff"},
		DeptID: 2, AllowConfidential: true, CategoryID: 7,
	}
	if expr := filter.FilterExpr(); !strings.Contains(expr, "category_id == 7") {
		t.Fatalf("分类必须下推到检索，实际 %s", expr)
	}
}

func TestWithCategory_OnlyNarrowsScope(t *testing.T) {
	configure(t, &fakeSearcher{})
	base, err := retriever.FromCtx(withIdentity(&auth.Identity{LoggedIn: false, AppType: auth.AppCustomer}))
	if err != nil {
		t.Fatalf("构造检索器失败: %v", err)
	}
	scoped := base.WithCategory(7)

	if scoped.Filter().CategoryID != 7 {
		t.Fatalf("分类未生效: %+v", scoped.Filter())
	}
	if len(scoped.Filter().KbTypes) != 1 || scoped.Filter().KbTypes[0] != "service" {
		t.Fatalf("分类不得放宽知识库范围: %+v", scoped.Filter())
	}
	if base.Filter().CategoryID != 0 {
		t.Fatal("WithCategory 不得修改原实例")
	}
}

func TestWithCategory_ZeroIsNoop(t *testing.T) {
	configure(t, &fakeSearcher{})
	base, _ := retriever.FromCtx(withIdentity(&auth.Identity{LoggedIn: false}))
	if base.WithCategory(0).Filter().CategoryID != 0 {
		t.Fatal("category_id=0 应保持不限")
	}
}

func TestFromCtx_CustomerRoleStaysPublicOnly(t *testing.T) {
	configure(t, &fakeSearcher{})
	// 登录的客户账号（role=customer）不得因"已登录"获得员工权限
	ctx := withIdentity(&auth.Identity{UserID: 9, Role: auth.RoleCustomer, LoggedIn: true})

	r, err := retriever.FromCtx(ctx)
	if err != nil {
		t.Fatalf("客户登录后应可构造检索器: %v", err)
	}
	filter := r.Filter()
	if len(filter.KbTypes) != 1 || filter.KbTypes[0] != "service" {
		t.Fatalf("客户账号 kb_type 必须只有 service，实际 %v", filter.KbTypes)
	}
	if len(filter.Scopes) != 1 || filter.Scopes[0] != "public" {
		t.Fatalf("客户账号 scope 必须只有 public，实际 %v", filter.Scopes)
	}
	if filter.AllowConfidential {
		t.Fatal("客户账号绝不能允许 confidential")
	}
	if got := filter.FilterExpr(); got != `kb_type in ["service"] and scope in ["public"]` {
		t.Fatalf("客户过滤表达式不对: %s", got)
	}
}
