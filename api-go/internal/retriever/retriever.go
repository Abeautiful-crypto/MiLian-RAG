// Package retriever 是检索入口：权限过滤只能在这里决策，且构造函数不导出。
//
// 铁律-1/2：handler/service 只能通过 FromCtx 拿到实例，无法构造"无过滤"检索器；
// 客服端 filter 硬编码 service+public，忽略请求里的任何 kb_type/scope/dept_id。
package retriever

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
)

// ErrUnauthenticated 表示请求未经过鉴权中间件（无法确定身份）。
var ErrUnauthenticated = errors.New("未认证：检索必须在鉴权入口之后")

// Searcher 抽象 ai-service 检索能力（测试可替换）。
type Searcher interface {
	Retrieve(ctx context.Context, req client.RetrieveRequest) (*client.RetrieveResult, error)
}

// Filter 是权限过滤条件（由身份推导，不从请求参数读取）。
type Filter struct {
	KbTypes           []string
	Scopes            []string
	DeptID            uint64
	AllowConfidential bool
	// CategoryID > 0 时额外按制度分类收敛（只会更严格，不会放宽权限）
	CategoryID uint64
}

// Retriever 是带权限过滤的检索器（构造不导出）。
type Retriever struct {
	searcher Searcher
	filter   Filter
}

// Result 是检索结果。
type Result struct {
	Items           []client.RetrieveItem
	BlockedIDs      []string
	FilterExpr      string
	RecallCount     int
	Backend         string
	Degraded        bool
	VisibleTopScore float64
	BlockedTopScore float64
}

var defaultSearcher Searcher

// Configure 在启动时注入 ai-service 客户端（main 调用）。
func Configure(searcher Searcher) { defaultSearcher = searcher }

// newRetriever 不导出：跨包只能用 FromCtx。
func newRetriever(searcher Searcher, filter Filter) *Retriever {
	return &Retriever{searcher: searcher, filter: filter}
}

// FromCtx 按登录态构造检索器（唯一入口）。
func FromCtx(ctx context.Context) (*Retriever, error) {
	id := auth.FromContext(ctx)
	if id == nil {
		return nil, ErrUnauthenticated
	}
	if !id.LoggedIn {
		// 客服端：硬编码，忽略请求参数（AC-11 的基础）
		return newRetriever(defaultSearcher, Filter{
			KbTypes: []string{model.KbService},
			Scopes:  []string{model.ScopePublic},
		}), nil
	}
	// 登录的 C 端客户（客服 H5 账号）与匿名客服同样只能看 service+public，
	// 绝不能因为"登录了"就升级成员工权限（AC-11 / AC-14）。
	if id.Role == auth.RoleCustomer {
		return newRetriever(defaultSearcher, Filter{
			KbTypes: []string{model.KbService},
			Scopes:  []string{model.ScopePublic},
		}), nil
	}
	if id.IsAdmin() {
		// 管理端可跨库；仍然只允许显式构造（不暴露无过滤能力）
		return newRetriever(defaultSearcher, Filter{
			KbTypes: []string{model.KbService, model.KbHandbook, model.KbWork},
			Scopes:  []string{model.ScopePublic, model.ScopeStaff, model.ScopeConfidential},
			DeptID:  id.DeptID,
		}), nil
	}
	return newRetriever(defaultSearcher, Filter{
		KbTypes:           []string{model.KbHandbook, model.KbWork},
		Scopes:            []string{model.ScopePublic, model.ScopeStaff},
		DeptID:            id.DeptID,
		AllowConfidential: true,
	}), nil
}

// Filter 返回副本（防止外部改写）。
func (r *Retriever) Filter() Filter {
	copied := r.filter
	copied.KbTypes = append([]string(nil), r.filter.KbTypes...)
	copied.Scopes = append([]string(nil), r.filter.Scopes...)
	return copied
}

// FilterExpr 生成下推到向量检索的标量表达式。
func (f Filter) FilterExpr() string {
	parts := []string{fmt.Sprintf("kb_type in %s", quoteList(f.KbTypes))}
	if f.AllowConfidential {
		parts = append(parts, fmt.Sprintf(
			"(scope in %s or (scope == \"%s\" and dept_id == %d))",
			quoteList(f.Scopes), model.ScopeConfidential, f.DeptID,
		))
	} else {
		parts = append(parts, fmt.Sprintf("scope in %s", quoteList(f.Scopes)))
	}
	if f.CategoryID > 0 {
		parts = append(parts, fmt.Sprintf("category_id == %d", f.CategoryID))
	}
	return strings.Join(parts, " and ")
}

// WithCategory 返回附加分类条件的副本（分类只是收窄，不能放宽权限）。
func (r *Retriever) WithCategory(categoryID uint64) *Retriever {
	if categoryID == 0 {
		return r
	}
	cloned := *r
	cloned.filter = r.Filter()
	cloned.filter.CategoryID = categoryID
	return &cloned
}

// Retrieve 执行召回（过滤下推，不是查完再过滤）。
func (r *Retriever) Retrieve(ctx context.Context, query string, topK int) (*Result, error) {
	if r.searcher == nil {
		return nil, errors.New("检索器未初始化")
	}
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("问题不能为空")
	}
	if topK <= 0 || topK > 100 {
		topK = 20
	}
	expr := r.filter.FilterExpr()
	resp, err := r.searcher.Retrieve(ctx, client.RetrieveRequest{Query: query, FilterExpr: expr, TopK: topK})
	if err != nil {
		return nil, err
	}
	result := &Result{
		Items:           resp.Items,
		BlockedIDs:      resp.BlockedIDs,
		FilterExpr:      expr,
		RecallCount:     len(resp.Items),
		Backend:         resp.Backend,
		Degraded:        resp.Degraded,
		VisibleTopScore: resp.VisibleTopScore,
		BlockedTopScore: resp.BlockedTopScore,
	}
	// 双保险：本地/远端任何实现都必须只返回允许范围内的数据
	for _, item := range result.Items {
		if !r.allows(item) {
			return nil, fmt.Errorf("检索结果越权：chunk=%s（过滤表达式未生效）", item.ChunkID)
		}
	}
	return result, nil
}

func (r *Retriever) allows(item client.RetrieveItem) bool {
	kbType, _ := item.Metadata["kb_type"].(string)
	scope, _ := item.Metadata["scope"].(string)
	deptID, _ := item.Metadata["dept_id"].(float64)

	if !contains(r.filter.KbTypes, kbType) {
		return false
	}
	if contains(r.filter.Scopes, scope) {
		return true
	}
	return r.filter.AllowConfidential &&
		scope == model.ScopeConfidential &&
		uint64(deptID) == r.filter.DeptID
}

func contains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func quoteList(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, fmt.Sprintf("%q", value))
	}
	return "[" + strings.Join(quoted, ",") + "]"
}
