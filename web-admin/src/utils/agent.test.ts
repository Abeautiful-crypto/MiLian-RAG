import { describe, expect, it } from 'vitest'
import { AGENT_REFRESH_MS, canFinish, formatWait, priorityLabel, sortQueue } from './agent'

describe('sortQueue', () => {
  it('优先级高的在前，同级等待久的在前', () => {
    const sorted = sortQueue([
      { priority: 1, wait_seconds: 10, queued_at: 'a' },
      { priority: 2, wait_seconds: 5, queued_at: 'b' },
      { priority: 1, wait_seconds: 90, queued_at: 'c' },
    ])
    expect(sorted.map((item) => item.queued_at)).toEqual(['b', 'c', 'a'])
  })

  it('不修改原数组', () => {
    const input = [
      { priority: 0, wait_seconds: 1, queued_at: 'x' },
      { priority: 2, wait_seconds: 0, queued_at: 'y' },
    ]
    sortQueue(input)
    expect(input[0].queued_at).toBe('x')
  })
})

describe('formatWait', () => {
  it('分钟与秒两种口径', () => {
    expect(formatWait(45)).toBe('45 秒')
    expect(formatWait(90)).toBe('1 分 30 秒')
    expect(formatWait(120)).toBe('2 分')
  })

  it('非法值返回占位', () => {
    expect(formatWait(-1)).toBe('-')
    expect(formatWait(Number.NaN)).toBe('-')
  })
})

describe('priorityLabel', () => {
  it('映射三档', () => {
    expect(priorityLabel(2).text).toBe('高')
    expect(priorityLabel(1).text).toBe('中')
    expect(priorityLabel(0).text).toBe('低')
  })
})

describe('canFinish', () => {
  it('小结少于 2 个字不允许结束', () => {
    expect(canFinish('')).toBe(false)
    expect(canFinish(' ')).toBe(false)
    expect(canFinish('已解答')).toBe(true)
  })

  it('刷新间隔不小于 3s', () => {
    expect(AGENT_REFRESH_MS).toBeGreaterThanOrEqual(3000)
  })
})
