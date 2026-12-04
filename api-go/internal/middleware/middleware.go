// Package middleware 提供 request_id、panic 恢复、访问日志、JWT 鉴权与 RBAC。
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
	"github.com/milian/rag/api-go/internal/pkg/response"
)

// HeaderRequestID 入站请求可携带的 request_id。
const HeaderRequestID = "X-Request-Id"

// HeaderAppType 标识调用端：customer / staff / admin。
const HeaderAppType = "X-App-Type"

// HeaderAnonID 标识匿名客服会话主体。
const HeaderAnonID = "X-Anon-Id"

// RequestID 生成或透传 request_id，写入上下文与响应头。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader(HeaderRequestID)
		if rid == "" || len(rid) > 64 {
			rid = newID()
		}
		c.Set(response.RequestIDKey, rid)
		c.Header(HeaderRequestID, rid)
		c.Next()
	}
}

// Recovery 把 panic 转成 500，并带 request_id（铁律-13）。
func Recovery(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				rid := response.RequestID(c)
				log.Error("panic recovered",
					zap.Any("panic", rec),
					zap.String("request_id", rid),
					zap.String("path", c.Request.URL.Path),
				)
				response.Fail(c, errcode.CodeInternal, "")
			}
		}()
		c.Next()
	}
}

// AccessLog 输出结构化访问日志（不打印问题/答案全文）。
func AccessLog(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info("http_access",
			zap.String("request_id", response.RequestID(c)),
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Int64("latency_ms", time.Since(start).Milliseconds()),
		)
	}
}

// Auth 强制登录：无 Token / 过期 / 篡改一律 401。
func Auth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := identityFromToken(c, secret)
		if err != nil {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		if appType := c.GetHeader(HeaderAppType); appType != "" {
			id.AppType = appType
		}
		c.Request = c.Request.WithContext(auth.WithContext(c.Request.Context(), id))
		c.Next()
	}
}

// OptionalAuth 有 Token 则解析，无则按匿名客服身份继续（只用于客服 H5 问答）。
func OptionalAuth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := identityFromToken(c, secret)
		if err != nil {
			appType := c.GetHeader(HeaderAppType)
			if appType == "" {
				appType = auth.AppCustomer
			}
			anonID := c.GetHeader(HeaderAnonID)
			if anonID == "" {
				anonID = newID()
			}
			c.Header(HeaderAnonID, anonID)
			id = &auth.Identity{LoggedIn: false, AppType: appType, AnonID: anonID}
		} else if appType := c.GetHeader(HeaderAppType); appType != "" {
			id.AppType = appType
		}
		c.Request = c.Request.WithContext(auth.WithContext(c.Request.Context(), id))
		c.Next()
	}
}

// RequireRole 校验角色，非授权角色返回 403（不泄露资源存在性）。
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(c *gin.Context) {
		id := auth.FromContext(c.Request.Context())
		if id == nil || !id.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		if _, ok := allowed[id.Role]; !ok {
			response.Fail(c, errcode.CodeForbidden, "")
			return
		}
		c.Next()
	}
}

// agentDeptID 是 sys_dept 中「客服中心」的 id（见 deploy/sql/schema.sql）。
const agentDeptID = 5

// RequireAgent 校验坐席权限：管理员，或客服中心部门的员工。
// 普通员工（如信息技术部）仍可登录员工手册，但不能操作人工排队。
func RequireAgent() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := auth.FromContext(c.Request.Context())
		if id == nil || !id.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		if !id.IsAdmin() && !(id.Role == auth.RoleStaff && id.DeptID == agentDeptID) {
			response.Fail(c, errcode.CodeForbidden, "仅客服中心坐席可操作")
			return
		}
		c.Next()
	}
}

// RequireLogin 要求已登录（员工手册端）。
func RequireLogin() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := auth.FromContext(c.Request.Context())
		if id == nil || !id.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		c.Next()
	}
}

func identityFromToken(c *gin.Context, secret string) (*auth.Identity, error) {
	header := c.GetHeader("Authorization")
	if header == "" || !strings.HasPrefix(header, "Bearer ") {
		return nil, jwtx.ErrInvalidToken
	}
	tokenString := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	claims, err := jwtx.Parse(secret, tokenString)
	if err != nil {
		return nil, err
	}
	return &auth.Identity{
		UserID:   claims.UserID,
		UserName: claims.UserName,
		Role:     claims.Role,
		DeptID:   claims.DeptID,
		LoggedIn: true,
		AppType:  auth.AppAdmin,
	}, nil
}

// NoRoute 统一 404。
func NoRoute() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusNotFound, response.Body{
			Code:      errcode.CodeNotFound,
			Message:   errcode.DefaultMessage(errcode.CodeNotFound),
			Data:      nil,
			RequestID: response.RequestID(c),
		})
	}
}

func newID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "00000000000000000000000000000000"
	}
	return hex.EncodeToString(buf)
}

// NewRequestID 暴露给测试与非 HTTP 场景使用。
func NewRequestID() string { return newID() }
