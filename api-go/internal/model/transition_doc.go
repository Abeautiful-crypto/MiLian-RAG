package model

import "fmt"

// documentTransitions 是知识条目的状态迁移表。
// 与任务状态机的差异：条目修改后允许 `已入库 -> 待处理`（重新入库），
// 但 `已失效 -> 已入库` 依然禁止（必须先回待处理并重新入队）。
var documentTransitions = map[Status][]Status{
	StatusPending: {StatusRunning, StatusInvalid},
	StatusRunning: {StatusDone, StatusFailed, StatusInvalid},
	StatusFailed:  {StatusPending, StatusInvalid},
	StatusDone:    {StatusPending, StatusInvalid},
	StatusInvalid: {StatusPending},
}

// TransitionDocument 守卫条目的状态迁移（对应 FR-12 / F2.7）。
func TransitionDocument(from, to Status) error {
	if from == to {
		return nil
	}
	for _, candidate := range documentTransitions[from] {
		if candidate == to {
			return nil
		}
	}
	return fmt.Errorf("%w: document %s -> %s", ErrInvalidTransition, from, to)
}
