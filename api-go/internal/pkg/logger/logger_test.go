package logger_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"go.uber.org/zap"

	"github.com/milian/rag/api-go/internal/pkg/logger"
)

func TestLogger_JSONContainsRequestID(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New("info", &buf)
	logger.WithRequestID(log, "rid-abc").Info("检索完成", zap.Int("recall_count", 20))

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("日志不是合法 JSON: %v\n%s", err, buf.String())
	}
	if entry["request_id"] != "rid-abc" {
		t.Fatalf("日志缺少 request_id，实际 %v", entry["request_id"])
	}
	if entry["msg"] != "检索完成" {
		t.Fatalf("日志 msg 不对: %v", entry["msg"])
	}
	if entry["level"] != "info" {
		t.Fatalf("日志 level 不对: %v", entry["level"])
	}
	if entry["recall_count"].(float64) != 20 {
		t.Fatalf("日志结构化字段丢失: %v", entry["recall_count"])
	}
}

func TestLogger_LevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New("error", &buf)
	log.Info("不应输出")
	if buf.Len() != 0 {
		t.Fatalf("error 级别不应输出 info 日志，实际: %s", buf.String())
	}
	log.Error("应输出")
	if buf.Len() == 0 {
		t.Fatal("error 级别应输出 error 日志")
	}
}
