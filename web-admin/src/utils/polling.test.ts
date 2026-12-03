import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { MIN_INTERVAL_MS, pollingCount, startPolling, stopAllPolling, stopPolling } from './polling'

describe('task polling', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    stopAllPolling()
  })

  afterEach(() => {
    stopAllPolling()
    vi.useRealTimers()
  })

  it('轮询间隔不低于 2s', () => {
    expect(MIN_INTERVAL_MS).toBeGreaterThanOrEqual(2000)
  })

  it('同一 taskId 只有一个定时器', async () => {
    const tick = vi.fn().mockResolvedValue(false)
    startPolling(1, tick)
    startPolling(1, tick)
    startPolling(1, tick)
    expect(pollingCount()).toBe(1)
    await vi.advanceTimersByTimeAsync(MIN_INTERVAL_MS)
    expect(tick).toHaveBeenCalledTimes(1)
  })

  it('任务完成后停止轮询', async () => {
    const tick = vi.fn().mockResolvedValue(true)
    startPolling(2, tick)
    await vi.advanceTimersByTimeAsync(MIN_INTERVAL_MS)
    expect(pollingCount()).toBe(0)
  })

  it('stopPolling 可主动停止', async () => {
    const tick = vi.fn().mockResolvedValue(false)
    startPolling(3, tick)
    stopPolling(3)
    await vi.advanceTimersByTimeAsync(MIN_INTERVAL_MS * 3)
    expect(tick).not.toHaveBeenCalled()
  })
})
