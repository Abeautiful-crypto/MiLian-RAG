import { describe, expect, it } from 'vitest'
import {
  AGENT_REFRESH_MS, NOTICE_TOAST_MS, canFinish, canUseAgentConsole, formatWait,
  priorityLabel, reasonText, sortQueue,
} from './service'
import { resolveLoginRoute } from '@/router/guard'

describe('sortQueue', () => {
  it('优先级高在前、同级等待久在前，且不改原数组', () => {
    const input = [
      { priority: 1, wait_seconds: 10 },
      { priority: 2, wait_seconds: 5 },
      { priority: 1, wait_seconds: 90 },
    ]
    expect(sortQueue(input).map((item) => item.wait_seconds)).toEqual([5, 90, 10])
    expect(input[0].wait_seconds).toBe(10)
  })
})

describe('formatWait / priorityLabel / reasonText', () => {
  it('等待时长', () => {
    expect(formatWait(45)).toBe('45 秒')
    expect(formatWait(90)).toBe('1 分 30 秒')
    expect(formatWait(-1)).toBe('-')
  })
  it('优先级与原因', () => {
    expect(priorityLabel(2).text).toBe('高')
    expect(priorityLabel(0).text).toBe('低')
    expect(reasonText('user_request')).toBe('用户主动转人工')
    expect(reasonText('')).toBe('机器人未命中')
  })
})

describe('canFinish / canUseAgentConsole', () => {
  it('小结为空不能结束', () => {
    expect(canFinish('')).toBe(false)
    expect(canFinish(' ')).toBe(false)
    expect(canFinish('已解答')).toBe(true)
  })
  it('只有管理员和客服中心员工能进坐席工作台，普通员工只能看员工手册', () => {
    expect(canUseAgentConsole('admin', 1)).toBe(true)
    expect(canUseAgentConsole('staff', 5)).toBe(true)
    expect(canUseAgentConsole('staff', 1)).toBe(false)
    expect(canUseAgentConsole('customer', 0)).toBe(false)
  })
  it('轮询间隔不低于 3s', () => {
    expect(AGENT_REFRESH_MS).toBeGreaterThanOrEqual(3000)
  })
  it('操作反馈是短时轻提示，不做常驻色块', () => {
    expect(NOTICE_TOAST_MS).toBeGreaterThan(0)
    expect(NOTICE_TOAST_MS).toBeLessThanOrEqual(3000)
  })
})

describe('resolveLoginRoute', () => {
  it('客服中心、员工手册、客户问答三套登录页互不串用', () => {
    expect(resolveLoginRoute('service-center')).toBe('service-login')
    expect(resolveLoginRoute('staff-home')).toBe('staff-login')
    expect(resolveLoginRoute('staff-chat')).toBe('staff-login')
    expect(resolveLoginRoute('customer-chat')).toBe('customer-login')
  })
})
