package handler

import (
	"errors"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/errcode"
	"github.com/milian/rag/api-go/internal/pkg/response"
	"github.com/milian/rag/api-go/internal/service"
)

type loginRequest struct {
	Username string `json:"username" binding:"required,max=64"`
	Password string `json:"password" binding:"required,max=128"`
}

// Login 处理 POST /api/v1/auth/login。
func Login(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req loginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errcode.CodeBadRequest, "")
			return
		}
		result, err := d.Auth.Login(req.Username, req.Password)
		if err != nil {
			if errors.Is(err, service.ErrInvalidCredentials) || errors.Is(err, service.ErrUserDisabled) {
				// 不区分"用户不存在/密码错误/停用"，避免账号枚举。
				response.Fail(c, errcode.CodeUnauthorized, "用户名或密码错误")
				return
			}
			d.Log.Error("login failed", zap.Error(err), zap.String("request_id", response.RequestID(c)))
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, result)
	}
}

type registerRequest struct {
	Username string `json:"username" binding:"required,max=32"`
	Password string `json:"password" binding:"required,max=128"`
	Nickname string `json:"nickname" binding:"max=64"`
}

// Register 处理 POST /api/v1/auth/register（C 端客户自助注册，FR-26）。
func Register(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req registerRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Fail(c, errcode.CodeBadRequest, "请填写账号与密码")
			return
		}
		result, err := d.Auth.Register(req.Username, req.Password, req.Nickname)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrInvalidUsername), errors.Is(err, service.ErrInvalidPassword):
				response.Fail(c, errcode.CodeBadRequest, err.Error())
			case errors.Is(err, service.ErrUsernameTaken):
				response.Fail(c, errcode.CodeConflict, "用户名已被占用，换一个试试")
			default:
				d.Log.Error("register failed", zap.Error(err), zap.String("request_id", response.RequestID(c)))
				response.Fail(c, errcode.CodeInternal, "")
			}
			return
		}
		response.OK(c, result)
	}
}

// Me 处理 GET /api/v1/auth/me。
func Me(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := auth.FromContext(c.Request.Context())
		if id == nil || !id.LoggedIn {
			response.Fail(c, errcode.CodeUnauthorized, "")
			return
		}
		info, err := d.Auth.Me(id.UserID)
		if err != nil {
			if errors.Is(err, service.ErrUserNotFound) {
				response.Fail(c, errcode.CodeUnauthorized, "")
				return
			}
			response.Fail(c, errcode.CodeInternal, "")
			return
		}
		response.OK(c, info)
	}
}
