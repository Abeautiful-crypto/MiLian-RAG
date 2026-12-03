package handler

import (
	"context"
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
	"github.com/milian/rag/api-go/internal/service"
)

// KBService 是 handler 依赖的条目服务接口（便于单测替换）。
type KBService interface {
	Create(ctx context.Context, input service.CreateDocumentInput, operator *auth.Identity) (*service.CreateDocumentResult, error)
	Update(ctx context.Context, id uint64, input service.UpdateDocumentInput, operator *auth.Identity) (*service.CreateDocumentResult, error)
	Delete(ctx context.Context, id uint64, operator *auth.Identity) error
	Get(ctx context.Context, id uint64) (*model.Document, error)
	List(ctx context.Context, filter service.ListFilter) ([]model.Document, int64, error)
	Chunks(ctx context.Context, id uint64) ([]model.Chunk, error)
	Categories(ctx context.Context, kbType string) ([]model.Category, error)
}

// ListDocuments 处理 GET /api/v1/kb/documents。
func ListDocuments(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, pageSize := pagination(c)
		filter := service.ListFilter{
			KbType:   c.Query("kb_type"),
			Status:   c.Query("status"),
			Scope:    c.Query("scope"),
			Keyword:  c.Query("keyword"),
			Page:     page,
			PageSize: pageSize,
		}
		if filter.KbType == "" {
			response.Fail(c, errcode.CodeBadRequest, "kb_type 必填")
			return
		}
		items, total, err := d.KB.List(c.Request.Context(), filter)
		if err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, gin.H{"items": items, "total": total, "page": page, "page_size": pageSize})
	}
}

// CreateDocument 处理 POST /api/v1/kb/documents（客服库 scope 锁定 public）。
func CreateDocument(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input service.CreateDocumentInput
		if err := c.ShouldBindJSON(&input); err != nil {
			response.Fail(c, errcode.CodeBadRequest, "请求体格式不正确")
			return
		}
		result, err := d.KB.Create(c.Request.Context(), input, auth.FromContext(c.Request.Context()))
		if err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, result)
	}
}

// UpdateDocument 处理 PUT /api/v1/kb/documents/:id。
func UpdateDocument(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		var input service.UpdateDocumentInput
		if err := c.ShouldBindJSON(&input); err != nil {
			response.Fail(c, errcode.CodeBadRequest, "请求体格式不正确")
			return
		}
		result, err := d.KB.Update(c.Request.Context(), id, input, auth.FromContext(c.Request.Context()))
		if err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, result)
	}
}

// DeleteDocument 处理 DELETE /api/v1/kb/documents/:id。
func DeleteDocument(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		if err := d.KB.Delete(c.Request.Context(), id, auth.FromContext(c.Request.Context())); err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, gin.H{"ok": true})
	}
}

// GetDocument 处理 GET /api/v1/kb/documents/:id。
func GetDocument(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		doc, err := d.KB.Get(c.Request.Context(), id)
		if err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, doc)
	}
}

// ListChunks 处理 GET /api/v1/kb/documents/:id/chunks。
func ListChunks(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		chunks, err := d.KB.Chunks(c.Request.Context(), id)
		if err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, gin.H{"items": chunks, "total": len(chunks)})
	}
}

// ListCategories 处理 GET /api/v1/kb/categories。
func ListCategories(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		categories, err := d.KB.Categories(c.Request.Context(), c.Query("kb_type"))
		if err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, gin.H{"items": categories, "total": len(categories)})
	}
}

type ingestRequest struct {
	Strategy  string  `json:"strategy"`
	ChunkSize int     `json:"chunk_size"`
	Overlap   int     `json:"overlap"`
	MaxLevel  int     `json:"max_level"`
	Threshold float64 `json:"threshold"`
}

// SubmitIngest 处理 POST /api/v1/kb/documents/:id/ingest（幂等）。
func SubmitIngest(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		var req ingestRequest
		_ = c.ShouldBindJSON(&req) // 允许空 body
		if req.Strategy == "" {
			req.Strategy = "recursive"
		}
		operator := auth.FromContext(c.Request.Context())
		params := map[string]any{}
		if req.ChunkSize > 0 {
			params["chunk_size"] = req.ChunkSize
		}
		if req.Overlap >= 0 {
			params["overlap"] = req.Overlap
		}
		if req.MaxLevel > 0 {
			params["max_level"] = req.MaxLevel
		}
		if req.Threshold > 0 {
			params["threshold"] = req.Threshold
		}
		result, err := d.Tasks.Submit(c.Request.Context(), id, operator.UserID, req.Strategy, params)
		if err != nil {
			failKB(c, d, err)
			return
		}
		response.OK(c, result)
	}
}

func failKB(c *gin.Context, d *Deps, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidTitle),
		errors.Is(err, service.ErrInvalidKbType),
		errors.Is(err, service.ErrInvalidScope),
		errors.Is(err, service.ErrScopeLocked),
		errors.Is(err, service.ErrDeptRequired):
		response.Fail(c, errcode.CodeBadRequest, err.Error())
	case errors.Is(err, service.ErrDocNotFound), errors.Is(err, service.ErrDocumentNotFound):
		response.Fail(c, errcode.CodeNotFound, "资源不存在")
	case errors.Is(err, model.ErrInvalidTransition):
		response.Fail(c, errcode.CodeConflict, "当前状态不允许该操作")
	case errors.Is(err, service.ErrVectorCleanFail):
		response.Fail(c, errcode.CodeInternal, "删除向量失败，请稍后重试")
	default:
		d.Log.Error("kb handler error", zap.Error(err), zap.String("request_id", response.RequestID(c)))
		response.Fail(c, errcode.CodeInternal, "")
	}
}

func parseID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, errcode.CodeBadRequest, "id 不合法")
		return 0, false
	}
	return id, true
}

func pagination(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return page, pageSize
}
