/** 转人工相关的纯逻辑（可单测，不依赖组件）。 */

export const AGENT_POLL_INTERVAL_MS = 3000

export type SessionStatus = 'bot' | 'agent_waiting' | 'agent_chatting' | 'closed' | ''

/** 只有排队/人工服务中才需要轮询坐席消息；回到 bot 后停止。 */
export function shouldPollAgent(status: string): boolean {
  return status === 'agent_waiting' || status === 'agent_chatting'
}

export interface IncomingMessage {
  id: number
  role: string
  content: string
}

/** 从会话消息里挑出"新的坐席消息"，并写入 seen 去重集合（避免重复追加）。 */
export function pickNewAgentMessages(items: IncomingMessage[], seen: Set<number>): IncomingMessage[] {
  const picked: IncomingMessage[] = []
  for (const item of items) {
    if (item.role !== 'agent' || seen.has(item.id)) continue
    seen.add(item.id)
    picked.push(item)
  }
  return picked
}
