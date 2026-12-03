/** 坐席工作台纯逻辑（可单测）。 */

export const AGENT_REFRESH_MS = 3000

export interface QueueLike {
  priority: number
  wait_seconds: number
  queued_at: string
}

/** 队列展示顺序：优先级高的在前，同级等待更久的在前（与服务端排序一致，前端再稳一次）。 */
export function sortQueue<T extends QueueLike>(items: T[]): T[] {
  return [...items].sort((a, b) => {
    if (b.priority !== a.priority) return b.priority - a.priority
    return b.wait_seconds - a.wait_seconds
  })
}

export function formatWait(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '-'
  if (seconds < 60) return `${Math.floor(seconds)} 秒`
  const minutes = Math.floor(seconds / 60)
  const rest = Math.floor(seconds % 60)
  return rest > 0 ? `${minutes} 分 ${rest} 秒` : `${minutes} 分`
}

export function priorityLabel(priority: number): { text: string; type: 'danger' | 'warning' | 'info' } {
  if (priority >= 2) return { text: '高', type: 'danger' }
  if (priority === 1) return { text: '中', type: 'warning' }
  return { text: '低', type: 'info' }
}

/** 结束会话前必须有小结（constraints.md §转人工铁律 7）。 */
export function canFinish(summary: string): boolean {
  return summary.trim().length >= 2
}
