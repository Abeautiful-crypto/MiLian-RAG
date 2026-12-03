/** 任务轮询：同一 taskId 只允许一个定时器，间隔 ≥2s（禁止打爆后端）。 */

export const MIN_INTERVAL_MS = 2000
export const MAX_INTERVAL_MS = 10000

const timers = new Map<number, number>()

export type PollTick = () => Promise<boolean> | boolean

/** 启动轮询；done 返回 true 时自动停止。同 taskId 重复调用会被忽略。 */
export function startPolling(taskId: number, tick: PollTick, intervalMs = MIN_INTERVAL_MS): void {
  if (timers.has(taskId)) return
  const interval = Math.max(MIN_INTERVAL_MS, Math.min(intervalMs, MAX_INTERVAL_MS))
  const run = async () => {
    let finished = false
    try {
      finished = await tick()
    } catch {
      finished = false
    }
    if (finished) {
      stopPolling(taskId)
      return
    }
    timers.set(taskId, window.setTimeout(run, interval))
  }
  timers.set(taskId, window.setTimeout(run, interval))
}

export function stopPolling(taskId: number): void {
  const timer = timers.get(taskId)
  if (timer) {
    window.clearTimeout(timer)
  }
  timers.delete(taskId)
}

export function stopAllPolling(): void {
  for (const timer of timers.values()) {
    window.clearTimeout(timer)
  }
  timers.clear()
}

export function pollingCount(): number {
  return timers.size
}
