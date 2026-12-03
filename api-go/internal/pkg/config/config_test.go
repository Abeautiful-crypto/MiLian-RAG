package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/milian/rag/api-go/internal/pkg/config"
)

func TestConfig_Defaults(t *testing.T) {
	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("加载默认配置失败: %v", err)
	}
	if cfg.Server.Port != 8080 {
		t.Fatalf("默认端口应为 8080，实际 %d", cfg.Server.Port)
	}
	if cfg.Retrieval.RecallTopK != 20 || cfg.Retrieval.RerankTopN != 3 {
		t.Fatalf("检索默认值不对: recall=%d rerank=%d", cfg.Retrieval.RecallTopK, cfg.Retrieval.RerankTopN)
	}
	if cfg.Server.ShutdownTimeout != 30*time.Second {
		t.Fatalf("优雅关闭超时应为 30s，实际 %v", cfg.Server.ShutdownTimeout)
	}
}

func TestConfig_EnvOverridesYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := []byte("server:\n  port: 8080\n  mode: debug\nmysql:\n  max_open: 10\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("写临时配置失败: %v", err)
	}

	t.Setenv("SERVER_PORT", "9090")
	t.Setenv("MYSQL_MAX_OPEN", "77")
	t.Setenv("JWT_EXPIRE", "15m")

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	if cfg.Server.Port != 9090 {
		t.Fatalf("环境变量应覆盖 yaml：期望 9090，实际 %d", cfg.Server.Port)
	}
	if cfg.MySQL.MaxOpen != 77 {
		t.Fatalf("环境变量应覆盖 yaml：期望 77，实际 %d", cfg.MySQL.MaxOpen)
	}
	if cfg.JWT.Expire != 15*time.Minute {
		t.Fatalf("环境变量应覆盖 yaml：期望 15m，实际 %v", cfg.JWT.Expire)
	}
}

func TestConfig_InvalidYAMLReturnsError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(path, []byte("server: [unclosed\n"), 0o600); err != nil {
		t.Fatalf("写临时配置失败: %v", err)
	}
	if _, err := config.Load(path); err == nil {
		t.Fatal("非法 YAML 应返回错误")
	}
}
