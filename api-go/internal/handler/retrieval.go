package handler

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
	"github.com/milian/rag/api-go/internal/retriever"
	"github.com/milian/rag/api-go/internal/service"
)

type retrievalTestRequest struct {
	Query    string `json:"query" binding:"required,max=500"`
	Identity string `json:"identity"`
	DeptID   uint64 `json:"dept_id"`
	TopK     int    `json:"top_k"`
}

// RetrievalTest 处理 POST /api/v1/admin/retrieval-test（AC-11 证据来源）。
//
// 仅 admin 可调用；用请求里的身份模拟客户/员工，**被拦截项只回数量与 ID，不回标题与摘要**。
func RetrievalTest(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req retrievalTestRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errcode.CodeBadRequest, "请求体格式不正确")
			return
		}
		identity := strings.ToLower(strings.TrimSpace(req.Identity))
		if identity == "" {
			identity = "customer"
		}
		if identity != "customer" && identity != "staff" {
			response.Fail(c, errcode.CodeBadRequest, "identity 只支持 customer / staff")
			return
		}

		simulated := &auth.Identity{AppType: identity}
		if identity == "staff" {
			simulated.LoggedIn = true
			simulated.Role = auth.RoleStaff
			simulated.DeptID = req.DeptID
		}
		ctx := auth.WithContext(c.Request.Context(), simulated)
		rc, err := retriever.FromCtx(ctx)
		if err != nil {
			response.Fail(c, errcode.CodeInternal, "")
			return
		}

		start := time.Now()
		result, err := rc.Retrieve(ctx, req.Query, req.TopK)
		latency := int(time.Since(start).Milliseconds())
		if err != nil {
			d.Log.Error("retrieval test failed", zap.Error(err))
			response.Fail(c, errcode.CodeInternal, "")
			return
		}

		// 审计：管理端检索必须留痕（谁能查到什么）
		if d.Audit != nil {
			operator := auth.FromContext(c.Request.Context())
			entry := service.AuditEntry{
				Action: "retrieval.test", TargetType: "retrieval", TargetID: identity,
				Detail: "identity=" + identity + " blocked=" + itoa(len(result.BlockedIDs)),
				IP:     c.ClientIP(),
			}
			if operator != nil {
				entry.UserID = operator.UserID
				entry.UserName = operator.UserName
			}
			_ = d.Audit.Write(c.Request.Context(), entry)
		}

		rerankCount := len(result.Items)
		if rerankCount > 3 {
			rerankCount = 3
		}
		response.OK(c, gin.H{
			"identity":      identity,
			"dept_id":       req.DeptID,
			"filter_expr":   result.FilterExpr,
			"recall_count":  result.RecallCount,
			"rerank_count":  rerankCount,
			"blocked_count": len(result.BlockedIDs),
			"blocked_ids":   result.BlockedIDs,
			"degraded":      result.Degraded,
			"latency_ms":    latency,
			"refs":          result.Items,
		})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 8)
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
