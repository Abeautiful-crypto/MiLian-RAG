package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
)

// ListAuditLogs 处理 GET /api/v1/admin/audit-logs（仅 admin）。
func ListAuditLogs(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if d.Audit == nil {
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		page, pageSize := pagination(c)
		userID, _ := strconv.ParseUint(c.Query("user_id"), 10, 64)
		entries, total, err := d.Audit.List(c.Request.Context(), c.Query("action"), userID, page, pageSize)
		if err != nil {
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, gin.H{"items": entries, "total": total, "page": page, "page_size": pageSize})
	}
}
