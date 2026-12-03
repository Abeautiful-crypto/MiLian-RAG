package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
	"github.com/milian/rag/api-go/internal/retriever"
	"github.com/milian/rag/api-go/internal/service"
)

const (
	noAnswerText = "未检索到相关内容，建议联系人工客服（400-800-1234）"
	sseDone      = "data: [DONE]\n\n"
)

type chatRequest struct {
	AppType    string `json:"app_type"`
	Question   string `json:"question"`
	SessionID  string `json:"session_id"`
	CategoryID uint64 `json:"category_id"`
}

func writeSSE(c *gin.Context, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", data)
	if flusher, ok := c.Writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

func writeRaw(c *gin.Context, raw string) {
	_, _ = c.Writer.WriteString(raw)
	if flusher, ok := c.Writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

// ChatStream 处理 POST /api/v1/chat/stream（SSE）。
func ChatStream(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errcode.CodeBadRequest, "请求体格式不正确")
			return
		}
		req.AppType = strings.ToLower(strings.TrimSpace(req.AppType))
		if req.AppType == "" {
			req.AppType = model.AppTypeCustomer
		}
		identity := auth.FromContext(c.Request.Context())
		// 两端都要求登录：员工端 AC-12；客服端 AC-14（账号用于会话归属与转人工识别）
		if req.AppType == model.AppTypeStaff && (identity == nil || !identity.LoggedIn) {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		if req.AppType == model.AppTypeCustomer && (identity == nil || !identity.LoggedIn) {
			response.Fail(c, errcode.CodeUnauthorized, "请先登录后提问")
			return
		}
		if identity != nil {
			identity.AppType = req.AppType
		}

		rc, err := retriever.FromCtx(c.Request.Context())
		if err != nil {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}

		ctx := c.Request.Context()
		result, err := d.Chat.Ask(ctx, rc, service.AskRequest{
			AppType:    req.AppType,
			Question:   strings.TrimSpace(req.Question),
			SessionKey: req.SessionID,
			Identity:   identity,
			RequestID:  response.RequestID(c),
			CategoryID: req.CategoryID,
		})
		if err != nil {
			if errors.Is(err, service.ErrEmptyQuestion) {
				response.Fail(c, errcode.CodeBadRequest, "问题不能为空")
				return
			}
			d.Log.Error("chat ask failed", zap.Error(err), zap.String("request_id", response.RequestID(c)))
			response.Fail(c, errcode.CodeInternal, "")
			return
		}

		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache, no-transform")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)

		writeSSE(c, gin.H{
			"type":              "refs",
			"refs":              result.Refs,
			"session_id":        result.SessionKey,
			"degraded":          result.Degraded,
			"blocked_count":     len(result.BlockedIDs),
			"recall_count":      result.RecallCount,
			"filter_expr":       result.FilterExpr,
			"visible_top_score": result.VisibleTopScore,
			"blocked_top_score": result.BlockedTopScore,
			"session_status":    result.SessionStatus,
			"handoff":           result.Handoff,
		})

		answer := ""
		status := model.MessageOK

		if result.Stream == nil {
			switch {
			case result.Handoff != nil:
				answer = handoffText(result.Handoff)
				writeSSE(c, gin.H{"type": "delta", "delta": answer})
				writeSSE(c, gin.H{"type": "handoff", "handoff": result.Handoff})
			case result.SessionStatus == model.SessionChatting:
				answer = "人工客服已接入，正在为您处理，请稍候…"
				writeSSE(c, gin.H{"type": "delta", "delta": answer})
			case result.SessionStatus == model.SessionWaiting:
				answer = "正在为您转接人工客服，请稍候…"
				writeSSE(c, gin.H{"type": "delta", "delta": answer})
			default:
				answer = noAnswerText
				writeSSE(c, gin.H{"type": "delta", "delta": noAnswerText})
			}
		} else {
			answer, status = relayStream(ctx, c, result.Stream, d)
		}

		writeSSE(c, gin.H{
			"type":          "meta",
			"degraded":      result.Degraded,
			"blocked_count": len(result.BlockedIDs),
			"latency_ms":    result.LatencyMS,
			"status":        status,
		})
		writeRaw(c, sseDone)

		// 客户端断开后仍要落库：用独立 ctx
		finalCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := d.Chat.Finalize(finalCtx, result.SessionID, answer, result.Refs, status, result.Degraded); err != nil {
			d.Log.Warn("finalize message failed", zap.Error(err))
		}
	}
}

// handoffText 生成用户可见的转人工提示（含排位）。
func handoffText(ticket *service.HandoffTicket) string {
	position := ticket.QueuePosition
	if position <= 0 {
		position = 1
	}
	return fmt.Sprintf("这个问题我先帮您转给人工客服，当前排在第 %d 位，接入后会在这里回复您，不用重复描述～", position)
}

// relayStream 透传上游 delta 帧并累计已输出内容。
func relayStream(ctx context.Context, c *gin.Context, stream interface{ Read([]byte) (int, error) }, d *Deps) (string, string) {
	defer func() {
		if closer, ok := stream.(interface{ Close() error }); ok {
			_ = closer.Close()
		}
	}()

	var builder strings.Builder
	status := model.MessageOK
	reader := bufio.NewReaderSize(stream, 4096)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "data:") {
				payload := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
				if payload == "[DONE]" {
					break
				}
				var frame struct {
					Type    string `json:"type"`
					Delta   string `json:"delta"`
					Message string `json:"message"`
				}
				if json.Unmarshal([]byte(payload), &frame) == nil {
					switch frame.Type {
					case "delta":
						builder.WriteString(frame.Delta)
						writeSSE(c, gin.H{"type": "delta", "delta": frame.Delta})
					case "error":
						status = model.MessageFailed
						writeSSE(c, gin.H{"type": "error", "message": frame.Message, "request_id": response.RequestID(c)})
					}
				}
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				status = model.MessageInterrupted
			} else if status != model.MessageFailed {
				status = model.MessageInterrupted
			}
			d.Log.Info("stream ended",
				zap.String("request_id", response.RequestID(c)),
				zap.String("status", status),
				zap.Int("answer_len", builder.Len()),
			)
			break
		}
	}
	return builder.String(), status
}

// ChatSessions 处理 GET /api/v1/chat/sessions。
func ChatSessions(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		appType := c.DefaultQuery("app_type", model.AppTypeCustomer)
		sessions, err := d.Chat.Sessions(c.Request.Context(), appType, auth.FromContext(c.Request.Context()))
		if err != nil {
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, gin.H{"items": sessions, "total": len(sessions)})
	}
}

// ChatMessages 处理 GET /api/v1/chat/sessions/:id/messages。
func ChatMessages(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionKey := c.Param("id")
		if sessionKey == "" {
			response.Fail(c, errcode.CodeBadRequest, "session_id 必填")
			return
		}
		messages, err := d.Chat.Messages(c.Request.Context(), sessionKey, auth.FromContext(c.Request.Context()))
		if err != nil {
			if errors.Is(err, service.ErrSessionDenied) {
				response.Fail(c, errcode.CodeNotFound, "资源不存在")
				return
			}
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, gin.H{"items": messages, "total": len(messages)})
	}
}

// ChatCategories 处理 GET /api/v1/chat/categories（员工端分类目录，只返回名称与 ID，不含内容）。
func ChatCategories(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if d.KB == nil {
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		payload := gin.H{}
		for _, kbType := range []string{model.KbHandbook, model.KbWork} {
			items, err := d.KB.Categories(c.Request.Context(), kbType)
			if err != nil {
				response.Fail(c, errcode.CodeInternal, "")
				return
			}
			payload[kbType] = items
		}
		response.OK(c, payload)
	}
}

// Suggestions 处理 GET /api/v1/chat/suggestions。
func Suggestions(_ *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		appType := c.DefaultQuery("app_type", model.AppTypeCustomer)
		items := []string{
			"年假怎么申请？",
			"报销流程是什么？",
			"试用期多长时间？",
			"加班有调休吗？",
		}
		if appType == model.AppTypeCustomer {
			items = []string{
				"怎么申请退款？",
				"发票怎么开？",
				"配送需要多久？",
				"如何联系人工客服？",
			}
		}
		response.OK(c, gin.H{"items": items})
	}
}
