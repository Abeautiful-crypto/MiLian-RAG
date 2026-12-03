// Package pkg_test 是 internal/pkg 层的组合测试：
// 配置加载（YAML + 环境变量覆盖）与结构化日志（含 request_id）。
package pkg_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/logger"
)

func TestConfig_PkgEntryLoadsDefaults(t *testing.T) {
	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("加载默认配置失败: %v", err)
	}
	if cfg.Server.Port != 8080 {
		t.Fatalf("默认端口应为 8080，实际 %d", cfg.Server.Port)
	}
	if cfg.Server.ShutdownTimeout != 30*time.Second {
		t.Fatalf("默认优雅关闭超时应为 30s，实际 %v", cfg.Server.ShutdownTimeout)
	}
	if cfg.Retrieval.RerankTopN != 3 {
		t.Fatalf("重排 TopN 默认必须为 3，实际 %d", cfg.Retrieval.RerankTopN)
	}
}

func TestConfig_EnvOverridesYAMLAtPkgLevel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  port: 8080\n"), 0o600); err != nil {
		t.Fatalf("写临时配置失败: %v", err)
	}
	t.Setenv("SERVER_PORT", "9091")

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if cfg.Server.Port != 9091 {
		t.Fatalf("环境变量必须覆盖 yaml，期望 9091，实际 %d", cfg.Server.Port)
	}
}

func TestLogger_PkgEntryEmitsJSONWithRequestID(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New("info", &buf)
	logger.WithRequestID(log, "rid-pkg").Info("ok", zap.String("doc_id", "10"))

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("日志必须是 JSON: %v", err)
	}
	if entry["request_id"] != "rid-pkg" || entry["doc_id"] != "10" {
		t.Fatalf("结构化字段缺失: %v", entry)
	}
}
