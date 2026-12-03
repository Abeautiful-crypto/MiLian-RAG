package handler

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
	"github.com/milian/rag/api-go/internal/service"
)

func failAgent(c *gin.Context, d *Deps, err error) {
	switch {
	case errors.Is(err, service.ErrSessionDenied), errors.Is(err, service.ErrAssignNotFound):
		response.Fail(c, errcode.CodeForbidden, "无权操作该会话")
	case errors.Is(err, service.ErrInvalidTransition):
		response.Fail(c, errcode.CodeConflict, err.Error())
	case errors.Is(err, service.ErrAlreadyInService):
		response.Fail(c, errcode.CodeConflict, "已有坐席正在服务")
	case errors.Is(err, service.ErrEmptyReply):
		response.Fail(c, errcode.CodeBadRequest, err.Error())
	default:
		if d != nil {
			d.Log.Error("agent action failed", zap.Error(err), zap.String("request_id", response.RequestID(c)))
		}
		response.Fail(c, errcode.CodeInternal, "")
	}
}

// AgentQueue 处理 GET /api/v1/agent/queue（待接入列表）。
func AgentQueue(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := d.Handoff.Queue(c.Request.Context(), 50)
		if err != nil {
			failAgent(c, d, err)
			return
		}
		response.OK(c, gin.H{"items": items, "total": len(items)})
	}
}

// AgentAccept 处理 POST /api/v1/agent/assigns/:id/accept（接入会话）。
func AgentAccept(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		assignID, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || assignID == 0 {
			response.Fail(c, errcode.CodeBadRequest, "id 不合法")
			return
		}
		identity := auth.FromContext(c.Request.Context())
		if identity == nil || !identity.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		assign, err := d.Handoff.Accept(c.Request.Context(), assignID, identity.UserID)
		if err != nil {
			failAgent(c, d, err)
			return
		}
		response.OK(c, assign)
	}
}

// AgentMessages 处理 GET /api/v1/agent/sessions/:id/messages。
func AgentMessages(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || sessionID == 0 {
			response.Fail(c, errcode.CodeBadRequest, "id 不合法")
			return
		}
		identity := auth.FromContext(c.Request.Context())
		if identity == nil || !identity.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		messages, err := d.Handoff.SessionMessages(c.Request.Context(), sessionID, identity.UserID)
		if err != nil {
			failAgent(c, d, err)
			return
		}
		response.OK(c, gin.H{"items": messages, "total": len(messages)})
	}
}

type agentReplyRequest struct {
	Content string `json:"content" binding:"required,max=2000"`
}

// AgentReply 处理 POST /api/v1/agent/sessions/:id/reply（坐席回复）。
func AgentReply(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || sessionID == 0 {
			response.Fail(c, errcode.CodeBadRequest, "id 不合法")
			return
		}
		var req agentReplyRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errcode.CodeBadRequest, "回复内容不能为空")
			return
		}
		identity := auth.FromContext(c.Request.Context())
		if identity == nil || !identity.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		message, err := d.Handoff.Reply(c.Request.Context(), sessionID, identity.UserID, req.Content)
		if err != nil {
			failAgent(c, d, err)
			return
		}
		response.OK(c, message)
	}
}

type agentFinishRequest struct {
	Summary    string `json:"summary" binding:"max=500"`
	Resolution string `json:"resolution" binding:"max=32"`
}

// AgentFinish 处理 POST /api/v1/agent/sessions/:id/finish（结束当轮 → 回到机器人优先）。
func AgentFinish(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || sessionID == 0 {
			response.Fail(c, errcode.CodeBadRequest, "id 不合法")
			return
		}
		var req agentFinishRequest
		_ = c.ShouldBindJSON(&req)
		identity := auth.FromContext(c.Request.Context())
		if identity == nil || !identity.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		// 只允许本人接入的会话
		if session, err := d.Handoff.Status(c.Request.Context(), sessionID); err != nil {
			failAgent(c, d, err)
			return
		} else if session != "agent_chatting" {
			failAgent(c, d, service.ErrInvalidTransition)
			return
		}
		if err := d.Handoff.FinishRound(c.Request.Context(), sessionID, req.Summary, req.Resolution); err != nil {
			failAgent(c, d, err)
			return
		}
		response.OK(c, gin.H{"session_id": sessionID, "status": "bot"})
	}
}

// AgentClose 处理 POST /api/v1/agent/sessions/:id/close（关闭会话）。
func AgentClose(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil || sessionID == 0 {
			response.Fail(c, errcode.CodeBadRequest, "id 不合法")
			return
		}
		var req agentFinishRequest
		_ = c.ShouldBindJSON(&req)
		if err := d.Handoff.Close(c.Request.Context(), sessionID, req.Summary, req.Resolution); err != nil {
			failAgent(c, d, err)
			return
		}
		response.OK(c, gin.H{"session_id": sessionID, "status": "closed"})
	}
}
