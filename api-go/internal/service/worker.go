package service

import (
	"context"
	"sync"

	"go.uber.org/zap"
)

// TaskWorker 是向量化任务的执行器（进程内队列 + 固定并发）。
//
// 说明：本期用进程内队列而非 asynq，原因是演示环境不引入额外中间件；
// 接口（Enqueue）与 asynq 语义一致，后续替换不影响调用方。
type TaskWorker struct {
	service *TaskService
	log     *zap.Logger
	queue   chan uint64
	wg      sync.WaitGroup
}

// NewTaskWorker 构造，buffer 为队列容量。
func NewTaskWorker(service *TaskService, log *zap.Logger, buffer int) *TaskWorker {
	if log == nil {
		log = zap.NewNop()
	}
	if buffer <= 0 {
		buffer = 64
	}
	return &TaskWorker{service: service, log: log, queue: make(chan uint64, buffer)}
}

// Start 启动 workers 个消费协程；ctx 取消后停止接收。
func (w *TaskWorker) Start(ctx context.Context, workers int) {
	if workers <= 0 {
		workers = 2
	}
	for i := 0; i < workers; i++ {
		w.wg.Add(1)
		go func(id int) {
			defer w.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case taskID, ok := <-w.queue:
					if !ok {
						return
					}
					if err := w.service.RunWithRetry(ctx, taskID); err != nil {
						w.log.Warn("task failed", zap.Uint64("task_id", taskID), zap.Int("worker", id), zap.Error(err))
					}
				}
			}
		}(i)
	}
}

// Enqueue 投递任务（队列满时丢弃并告警，避免阻塞 HTTP 请求）。
func (w *TaskWorker) Enqueue(taskID uint64) {
	select {
	case w.queue <- taskID:
	default:
		w.log.Warn("task queue full, dropped", zap.Uint64("task_id", taskID))
	}
}

// Wait 等待所有消费协程退出（优雅关闭用）。
func (w *TaskWorker) Wait() { w.wg.Wait() }
