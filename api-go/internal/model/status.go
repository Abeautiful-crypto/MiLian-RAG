package model

import "fmt"

// Status 是知识条目 / 向量化任务的五态（与 MySQL 枚举值严格一致）。
type Status string

// 五个状态（禁止魔法字符串，统一走常量）。
const (
	StatusPending Status = "待处理"
	StatusRunning Status = "处理中"
	StatusDone    Status = "已入库"
	StatusFailed  Status = "失败"
	StatusInvalid Status = "已失效"
)

// ErrInvalidTransition 非法状态迁移（409）。
var ErrInvalidTransition = fmt.Errorf("非法的状态迁移")

// allowedTransitions 五态迁移表：已失效是终态，不可回已入库（铁律-7）。
var allowedTransitions = map[Status][]Status{
	StatusPending: {StatusRunning, StatusInvalid},
	StatusRunning: {StatusDone, StatusFailed, StatusInvalid},
	StatusFailed:  {StatusPending, StatusInvalid},
	StatusDone:    {StatusInvalid},
	StatusInvalid: {},
}

// CanTransition 判断迁移是否合法。
func CanTransition(from, to Status) bool {
	for _, candidate := range allowedTransitions[from] {
		if candidate == to {
			return true
		}
	}
	return false
}

// Transition 守卫状态迁移；非法迁移返回错误，绝不静默改状态。
func Transition(from, to Status) error {
	if from == to {
		return nil
	}
	if !CanTransition(from, to) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, from, to)
	}
	return nil
}

// RetryBackoff 返回第 attempt 次重试的等待时间（1s/4s/16s）。
func RetryBackoff(attempt int) int {
	switch attempt {
	case 1:
		return 1
	case 2:
		return 4
	default:
		return 16
	}
}

// MaxRetry 是最多重试次数（失败后可再试 3 次，退避 1s/4s/16s）。
const MaxRetry = 3

// ShouldRetry 判断"已失败 attempt 次"后是否还能重试。
func ShouldRetry(attempt int) bool { return attempt <= MaxRetry }
