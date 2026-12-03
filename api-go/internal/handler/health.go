package handler

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/milian/rag/api-go/internal/pkg/response"
)

// Version 服务版本（P1 基线）。
const Version = "0.1.0"

// Health 返回存活与依赖概览。依赖不可用时 status 仍为 ok（存活探针语义），
// 具体依赖状态在 deps 中给出，供运维与验收排查。
func Health(d *Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		deps := gin.H{"mysql": "unknown", "redis": "unknown"}
		if d.DB != nil {
			if sqlDB, err := d.DB.DB(); err == nil {
				ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
				if err := sqlDB.PingContext(ctx); err == nil {
					deps["mysql"] = "up"
				} else {
					deps["mysql"] = "down"
				}
				cancel()
			} else {
				deps["mysql"] = "down"
			}
		}
		if d.Redis != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
			if err := d.Redis.Ping(ctx).Err(); err == nil {
				deps["redis"] = "up"
			} else {
				deps["redis"] = "down"
			}
			cancel()
		}
		response.OK(c, gin.H{
			"status":  "ok",
			"service": "api-go",
			"version": Version,
			"deps":    deps,
		})
	}
}
