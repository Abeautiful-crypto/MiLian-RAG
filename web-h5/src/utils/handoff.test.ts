import { describe, expect, it } from 'vitest'
import { AGENT_POLL_INTERVAL_MS, pickNewAgentMessages, shouldPollAgent } from './handoff'

describe('shouldPollAgent', () => {
  it('排队中与人工服务中需要轮询', () => {
    expect(shouldPollAgent('agent_waiting')).toBe(true)
    expect(shouldPollAgent('agent_chatting')).toBe(true)
  })

  it('机器人服务与已关闭不需要轮询', () => {
    expect(shouldPollAgent('bot')).toBe(false)
    expect(shouldPollAgent('closed')).toBe(false)
    expect(shouldPollAgent('')).toBe(false)
  })

  it('轮询间隔不低于 3s', () => {
    expect(AGENT_POLL_INTERVAL_MS).toBeGreaterThanOrEqual(3000)
  })
})

describe('pickNewAgentMessages', () => {
  const items = [
    { id: 1, role: 'user', content: '发票能改吗' },
    { id: 2, role: 'assistant', content: '知识库没有' },
    { id: 3, role: 'agent', content: '您好，我是人工客服' },
    { id: 4, role: 'agent', content: '可以作废重开' },
  ]

  it('只挑坐席消息，忽略用户与机器人', () => {
    const picked = pickNewAgentMessages(items, new Set())
    expect(picked.map((item) => item.id)).toEqual([3, 4])
  })

  it('同一条坐席消息不会重复追加', () => {
    const seen = new Set<number>()
    const first = pickNewAgentMessages(items, seen)
    const second = pickNewAgentMessages(items, seen)
    expect(first).toHaveLength(2)
    expect(second).toHaveLength(0)
  })

  it('新增消息会被追加', () => {
    const seen = new Set<number>([3])
    const picked = pickNewAgentMessages(items, seen)
    expect(picked.map((item) => item.id)).toEqual([4])
  })
})
