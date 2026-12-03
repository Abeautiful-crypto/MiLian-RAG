package model_test

import (
	"errors"
	"testing"

	"github.com/milian/rag/api-go/internal/model"
)

func TestTransition_LegalMoves(t *testing.T) {
	legal := [][2]model.Status{
		{model.StatusPending, model.StatusRunning},
		{model.StatusRunning, model.StatusDone},
		{model.StatusRunning, model.StatusFailed},
		{model.StatusFailed, model.StatusPending},
		{model.StatusDone, model.StatusInvalid},
		{model.StatusPending, model.StatusInvalid},
		{model.StatusFailed, model.StatusInvalid},
	}
	for _, pair := range legal {
		if err := model.Transition(pair[0], pair[1]); err != nil {
			t.Fatalf("%s -> %s 应合法，实际报错: %v", pair[0], pair[1], err)
		}
	}
}

func TestTransition_IllegalMovesRejected(t *testing.T) {
	illegal := [][2]model.Status{
		{model.StatusInvalid, model.StatusDone}, // 已失效不可回已入库（红线）
		{model.StatusInvalid, model.StatusPending},
		{model.StatusPending, model.StatusDone}, // 跳过处理中
		{model.StatusDone, model.StatusRunning},
		{model.StatusFailed, model.StatusDone}, // 失败必须回待处理后重试
	}
	for _, pair := range illegal {
		err := model.Transition(pair[0], pair[1])
		if err == nil {
			t.Fatalf("%s -> %s 必须被守卫拒绝", pair[0], pair[1])
		}
		if !errors.Is(err, model.ErrInvalidTransition) {
			t.Fatalf("错误类型应为 ErrInvalidTransition，实际 %v", err)
		}
	}
}

func TestTransition_SameStatusIsNoop(t *testing.T) {
	if err := model.Transition(model.StatusDone, model.StatusDone); err != nil {
		t.Fatalf("同态迁移应为幂等无操作: %v", err)
	}
}

func TestRetryBackoff_IsExponential(t *testing.T) {
	if got := model.RetryBackoff(1); got != 1 {
		t.Fatalf("首次重试应 1s，实际 %d", got)
	}
	if got := model.RetryBackoff(2); got != 4 {
		t.Fatalf("第二次重试应 4s，实际 %d", got)
	}
	if got := model.RetryBackoff(3); got != 16 {
		t.Fatalf("第三次重试应 16s，实际 %d", got)
	}
}

func TestShouldRetry_StopsAfterThree(t *testing.T) {
	if !model.ShouldRetry(0) || !model.ShouldRetry(2) || !model.ShouldRetry(3) {
		t.Fatal("最多允许 3 次重试（1s/4s/16s）")
	}
	if model.ShouldRetry(4) {
		t.Fatal("重试 3 次后必须停止")
	}
}

func TestTransitionDocument_AllowsReingest(t *testing.T) {
	// 条目修改后重置为待处理（F2.7），但已失效不能直接回已入库
	if err := model.TransitionDocument(model.StatusDone, model.StatusPending); err != nil {
		t.Fatalf("已入库应可重置为待处理: %v", err)
	}
	if err := model.TransitionDocument(model.StatusInvalid, model.StatusPending); err != nil {
		t.Fatalf("已失效应可重新排队: %v", err)
	}
	if err := model.TransitionDocument(model.StatusInvalid, model.StatusDone); err == nil {
		t.Fatal("已失效不可直接回已入库")
	}
}

func TestScopeAndKbTypeValidation(t *testing.T) {
	if !model.ValidateKbType(model.KbService) || !model.ValidateKbType(model.KbWork) {
		t.Fatal("合法 kb_type 不应被判非法")
	}
	if model.ValidateKbType("manual") {
		t.Fatal("非法 kb_type 必须拒绝")
	}
	if !model.ValidateScope(model.ScopeConfidential) {
		t.Fatal("confidential 是合法 scope")
	}
	if model.ValidateScope("private") {
		t.Fatal("非法 scope 必须拒绝")
	}
	if !model.ScopeLocked(model.KbService) {
		t.Fatal("客服库必须锁定 scope=public")
	}
	if model.ScopeLocked(model.KbHandbook) {
		t.Fatal("员工手册库不应锁定 scope")
	}
}

func TestTask_IsActive(t *testing.T) {
	cases := []struct {
		status model.Status
		active bool
	}{
		{model.StatusPending, true},
		{model.StatusRunning, true},
		{model.StatusDone, false},
		{model.StatusFailed, false},
		{model.StatusInvalid, false},
	}
	for _, tc := range cases {
		task := &model.Task{Status: tc.status}
		if task.IsActive() != tc.active {
			t.Fatalf("%s 的 active 期望 %v", tc.status, tc.active)
		}
	}
}
