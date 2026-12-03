package handler

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
	"github.com/milian/rag/api-go/internal/service"
)

// ListTasks 处理 GET /api/v1/tasks（5 态 + error_msg + 进度）。
func ListTasks(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, pageSize := pagination(c)
		docID, _ := strconv.ParseUint(c.Query("doc_id"), 10, 64)
		items, total, err := d.Tasks.List(c.Request.Context(), c.Query("status"), docID, page, pageSize)
		if err != nil {
			d.Log.Error("list tasks failed", zap.Error(err))
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, gin.H{"items": items, "total": total, "page": page, "page_size": pageSize})
	}
}

// GetTask 处理 GET /api/v1/tasks/:id（轮询单任务）。
func GetTask(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			response.Fail(c, errcode.CodeBadRequest, "id 不合法")
			return
		}
		task, err := d.Tasks.Get(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, service.ErrTaskNotFound) {
				response.Fail(c, errcode.CodeNotFound, "资源不存在")
				return
			}
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, task)
	}
}

// RetryTask 处理 POST /api/v1/tasks/:id/retry（失败任务重试，前端"重试"按钮）。
func RetryTask(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || id == 0 {
			response.Fail(c, errcode.CodeBadRequest, "id 不合法")
			return
		}
		result, err := d.Tasks.Retry(c.Request.Context(), id)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrTaskNotFound):
				response.Fail(c, errcode.CodeNotFound, "资源不存在")
			case errors.Is(err, service.ErrTaskNotRetryable):
				response.Fail(c, errcode.CodeConflict, "只有失败的任务可以重试")
			case errors.Is(err, service.ErrSourceMissing):
				response.Fail(c, errcode.CodeConflict, "源文件已丢失，请删除该条目后重新上传")
			default:
				d.Log.Error("retry task failed", zap.Error(err))
				response.Fail(c, errcode.CodeInternal, "")
			}
			return
		}
		response.OK(c, result)
	}
}
