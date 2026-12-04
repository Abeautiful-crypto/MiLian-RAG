/** 客服中心工作台的纯逻辑（可单测）。 */

export const AGENT_REFRESH_MS = 3000
export const SERVICE_DEPT_ID = 5
/** 操作反馈轻提示的存活时长：短时自动消失，不做常驻色块 */
export const NOTICE_TOAST_MS = 2600

export interface QueueLike {
  priority: number
  wait_seconds: number
}

/** 队列：优先级高在前，同级等待久的在前（与服务端排序一致）。 */
export function sortQueue<T extends QueueLike>(items: T[]): T[] {
  return [...items].sort((a, b) => (b.priority - a.priority) || (b.wait_seconds - a.wait_seconds))
}

export function formatWait(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '-'
  if (seconds < 60) return `${Math.floor(seconds)} 秒`
  const minutes = Math.floor(seconds / 60)
  const rest = Math.floor(seconds % 60)
  return rest > 0 ? `${minutes} 分 ${rest} 秒` : `${minutes} 分`
}

export function priorityLabel(priority: number): { text: string; level: 'high' | 'mid' | 'low' } {
  if (priority >= 2) return { text: '高', level: 'high' }
  if (priority === 1) return { text: '中', level: 'mid' }
  return { text: '低', level: 'low' }
}

export function reasonText(reason: string): string {
  if (reason === 'user_request') return '用户主动转人工'
  if (reason === 'timeout') return '排队超时升级'
  return '机器人未命中'
}

/** 结束当轮必须写小结（constraints.md §转人工铁律 7）。 */
export function canFinish(summary: string): boolean {
  return summary.trim().length >= 2
}

/** 只有客服中心部门员工/管理员可进坐席工作台（与后端 RequireAgent 一致）。 */
export function canUseAgentConsole(role: string, deptId: number): boolean {
  return role === 'admin' || (role === 'staff' && deptId === SERVICE_DEPT_ID)
}
