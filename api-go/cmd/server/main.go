// 命令 server 是 api-go 的入口：只做装配，不写业务。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/client"
	"github.com/milian/rag/api-go/internal/handler"
	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/database"
	"github.com/milian/rag/api-go/internal/pkg/logger"
	"github.com/milian/rag/api-go/internal/repository"
	"github.com/milian/rag/api-go/internal/retriever"
	"github.com/milian/rag/api-go/internal/service"
)

func main() {
	configPath := flag.String("config", "configs/config.yaml", "配置文件路径")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		os.Exit(1)
	}

	log := logger.New(cfg.Log.Level, os.Stdout)
	defer func() { _ = log.Sync() }()

	deps := &handler.Deps{Config: cfg, Log: log}

	db, err := database.NewMySQL(cfg.MySQL)
	if err != nil {
		if cfg.Server.Mode == "release" {
			log.Fatal("MySQL 不可用，拒绝启动", zapErr(err))
		}
		log.Warn("MySQL 不可用，服务以受限模式启动（健康检查会显示 down）", zapErr(err))
	} else {
		deps.DB = db
	}

	rdb, err := database.NewRedis(cfg.Redis)
	if err != nil {
		if cfg.Server.Mode == "release" {
			log.Fatal("Redis 不可用，拒绝启动", zapErr(err))
		}
		log.Warn("Redis 不可用，服务以受限模式启动（健康检查会显示 down）", zapErr(err))
	} else {
		deps.Redis = rdb
	}

	aiClient := client.NewAIClient(cfg.AI.BaseURL, cfg.AI.Token, cfg.AI.Timeout)
	deps.AI = aiClient

	if deps.DB != nil {
		deps.Auth = service.NewAuthService(deps.DB, cfg.JWT.Secret, cfg.JWT.Expire)

		taskRepo := repository.NewTaskRepo(deps.DB)
		docRepo := repository.NewDocumentRepo(deps.DB)
		kbRepo := repository.NewKBRepo(deps.DB)
		auditRepo := repository.NewAuditRepo(deps.DB)

		deps.Audit = service.NewAuditService(auditRepo)
		deps.Tasks = service.NewTaskService(taskRepo, docRepo, aiClient, log)
		deps.KB = service.NewKBService(kbRepo, deps.Audit, aiClient, deps.Tasks, log)

		chatRepo := repository.NewChatRepo(deps.DB)
		handoffRepo := repository.NewHandoffRepo(deps.DB)
		handoffSvc := service.NewHandoffService(handoffRepo, log).
			WithQueue(handoffRepo).
			WithMessages(chatRepo)
		deps.Chat = service.NewChatService(aiClient, chatRepo, cfg.Retrieval, log).WithHandoff(handoffSvc)
		deps.Handoff = handoffSvc
		deps.Stats = service.NewStatsService(repository.NewStatsRepo(deps.DB))
		retriever.Configure(aiClient)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 向量化任务执行器（进程内队列，接口语义与 asynq 一致）
	var worker *service.TaskWorker
	if deps.Tasks != nil {
		worker = service.NewTaskWorker(deps.Tasks, log, 64)
		worker.Start(ctx, 2)
		deps.Tasks.SetEnqueuer(worker.Enqueue)
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           handler.NewRouter(deps),
		ReadHeaderTimeout: cfg.Server.ReadTimeout,
		// SSE 需要长连接：不设置 WriteTimeout，由上游 ctx 与客户端断开控制。
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Info("api-go 启动", zapInt("port", cfg.Server.Port), zapStr("mode", cfg.Server.Mode))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("HTTP 服务异常退出", zapErr(err))
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	log.Info("收到退出信号，开始优雅关闭", zapInt64("timeout_ms", cfg.Server.ShutdownTimeout.Milliseconds()))
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("优雅关闭失败", zapErr(err))
	}
	if worker != nil {
		worker.Wait()
	}
	log.Info("已退出")
}

func zapErr(err error) zap.Field           { return zap.Error(err) }
func zapInt(k string, v int) zap.Field     { return zap.Int(k, v) }
func zapStr(k, v string) zap.Field         { return zap.String(k, v) }
func zapInt64(k string, v int64) zap.Field { return zap.Int64(k, v) }
