import { describe, expect, it } from 'vitest'
import { parseSSE } from './sse'

describe('parseSSE', () => {
  it('解析 delta 与 refs 帧', () => {
    const { events, rest } = parseSSE(
      'data: {"type":"delta","delta":"年假"}\n\ndata: {"type":"refs","refs":[{"chunk_id":"1_1"}]}\n\n',
    )
    expect(rest).toBe('')
    expect(events).toHaveLength(2)
    expect(events[0]).toMatchObject({ type: 'delta', delta: '年假' })
    expect(events[1].type).toBe('refs')
    expect(events[1].refs?.[0].chunk_id).toBe('1_1')
  })

  it('识别 [DONE]', () => {
    const { events } = parseSSE('data: [DONE]\n\n')
    expect(events).toEqual([{ type: 'done' }])
  })

  it('半包留在 rest，不丢数据', () => {
    const { events, rest } = parseSSE('data: {"type":"delta","delta":"年')
    expect(events).toHaveLength(0)
    expect(rest).toBe('data: {"type":"delta","delta":"年')

    const next = parseSSE(`${rest}假"}\n\n`)
    expect(next.events[0]).toMatchObject({ type: 'delta', delta: '年假' })
    expect(next.rest).toBe('')
  })

  it('错误帧带 message 与 request_id', () => {
    const { events } = parseSSE('data: {"type":"error","message":"服务暂时不可用","request_id":"r1"}\n\n')
    expect(events[0]).toMatchObject({ type: 'error', message: '服务暂时不可用', request_id: 'r1' })
  })

  it('忽略非 data 行与空块', () => {
    const { events } = parseSSE(': heartbeat\n\ndata: {"type":"meta","degraded":true}\n\n')
    expect(events).toHaveLength(1)
    expect(events[0]).toMatchObject({ type: 'meta', degraded: true })
  })

  it('非法 JSON 退化为 raw 事件', () => {
    const { events } = parseSSE('data: not-json\n\n')
    expect(events[0].type).toBe('raw')
  })
})
