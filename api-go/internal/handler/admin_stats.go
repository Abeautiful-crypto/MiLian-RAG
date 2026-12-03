package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
)

// AdminStats 处理 GET /api/v1/admin/stats（概览卡片数据）。
func AdminStats(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if d.Stats == nil {
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		data, err := d.Stats.Overview(c.Request.Context())
		if err != nil {
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, data)
	}
}
