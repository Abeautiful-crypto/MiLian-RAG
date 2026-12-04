// Package handler 负责路由、参数绑定与响应输出；业务逻辑在 service。
package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/middleware"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/service"
)

// Deps 是 handler 依赖集合（显式注入，便于测试替换）。
type Deps struct {
	Config  *config.Config
	Log     *zap.Logger
	DB      *gorm.DB
	Redis   *redis.Client
	Auth    *service.AuthService
	KB      KBService
	Tasks   *service.TaskService
	Audit   *service.AuditService
	Chat    *service.ChatService
	Stats   *service.StatsService
	Handoff *service.HandoffService
	AI      *client.AIClient
}

// NewRouter 组装中间件与路由。
func NewRouter(d *Deps) *gin.Engine {
	gin.SetMode(d.Config.Server.Mode)
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.Recovery(d.Log), middleware.AccessLog(d.Log))
	r.NoRoute(middleware.NoRoute())

	api := r.Group("/api/v1")
	api.GET("/healthz", Health(d))

	authGroup := api.Group("/auth")
	authGroup.POST("/login", Login(d))
	authGroup.POST("/register", Register(d))
	authGroup.GET("/me", middleware.Auth(d.Config.JWT.Secret), Me(d))

	// 管理端写作能力：admin / editor（staff 无权）
	adminWrite := []gin.HandlerFunc{
		middleware.Auth(d.Config.JWT.Secret),
		middleware.RequireRole(auth.RoleAdmin, auth.RoleEditor),
	}
	kb := api.Group("/kb", adminWrite...)
	kb.GET("/documents", ListDocuments(d))
	kb.POST("/documents", CreateDocument(d))
	kb.GET("/documents/:id", GetDocument(d))
	kb.PUT("/documents/:id", UpdateDocument(d))
	kb.DELETE("/documents/:id", DeleteDocument(d))
	kb.GET("/documents/:id/chunks", ListChunks(d))
	kb.GET("/categories", ListCategories(d))
	kb.POST("/documents/:id/ingest", SubmitIngest(d))

	taskGroup := api.Group("/tasks", adminWrite...)
	taskGroup.GET("", ListTasks(d))
	taskGroup.GET("/:id", GetTask(d))
	taskGroup.POST("/:id/retry", RetryTask(d))

	// 问答：客服端匿名、员工端需登录（由 handler 二次校验 staff）
	chat := api.Group("/chat", middleware.OptionalAuth(d.Config.JWT.Secret))
	chat.POST("/stream", ChatStream(d))
	chat.GET("/sessions", ChatSessions(d))
	chat.GET("/sessions/:id/messages", ChatMessages(d))
	chat.GET("/suggestions", Suggestions(d))
	chat.GET("/categories", ChatCategories(d))

	// 管理端检索测试页（仅 admin，用于证明权限过滤生效）
	adminGroup := api.Group("/admin",
		middleware.Auth(d.Config.JWT.Secret),
		middleware.RequireRole(auth.RoleAdmin),
	)
	adminGroup.POST("/retrieval-test", RetrievalTest(d))
	adminGroup.GET("/audit-logs", ListAuditLogs(d))
	adminGroup.GET("/stats", AdminStats(d))

	// 坐席工作台（FR-25）：管理员 + 客服中心部门员工（sys_staff.dept_id=5）
	agentGroup := api.Group("/agent",
		middleware.Auth(d.Config.JWT.Secret),
		middleware.RequireAgent(),
	)
	agentGroup.GET("/queue", AgentQueue(d))
	agentGroup.POST("/assigns/:id/accept", AgentAccept(d))
	agentGroup.GET("/sessions/:id/messages", AgentMessages(d))
	agentGroup.POST("/sessions/:id/reply", AgentReply(d))
	agentGroup.POST("/sessions/:id/finish", AgentFinish(d))
	agentGroup.POST("/sessions/:id/close", AgentClose(d))

	return r
}
