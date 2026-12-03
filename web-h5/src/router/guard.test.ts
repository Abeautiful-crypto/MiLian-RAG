import { describe, expect, it } from 'vitest'
import { HANDBOOK_CATEGORIES, resolveAuthGuard, resolveStaffGuard, WORK_CATEGORIES } from './guard'

describe('resolveAuthGuard', () => {
  it('客服端未登录跳客服登录页并带 redirect', () => {
    expect(
      resolveAuthGuard({ requiresAuth: true, token: null, fullPath: '/', loginRoute: 'customer-login' }),
    ).toEqual({ name: 'customer-login', query: { redirect: '/' } })
  })

  it('客服端已登录放行', () => {
    expect(resolveAuthGuard({ requiresAuth: true, token: 'jwt', fullPath: '/', loginRoute: 'customer-login' })).toBe(true)
  })

  it('登录页本身公开', () => {
    expect(
      resolveAuthGuard({ requiresAuth: false, isPublic: true, token: null, fullPath: '/login', loginRoute: 'customer-login' }),
    ).toBe(true)
  })
})

describe('resolveStaffGuard', () => {
  it('未登录访问手册跳登录并带 redirect', () => {
    expect(
      resolveStaffGuard({ requiresAuth: true, token: null, fullPath: '/staff/chat' }),
    ).toEqual({ name: 'staff-login', query: { redirect: '/staff/chat' } })
  })

  it('登录页公开可访问', () => {
    expect(
      resolveStaffGuard({ requiresAuth: false, isPublic: true, token: null, fullPath: '/staff/login' }),
    ).toBe(true)
  })

  it('已登录放行', () => {
    expect(resolveStaffGuard({ requiresAuth: true, token: 'jwt', fullPath: '/staff' })).toBe(true)
  })

  it('客服端路由不要求登录', () => {
    expect(resolveStaffGuard({ requiresAuth: false, isPublic: true, token: null, fullPath: '/' })).toBe(true)
  })
})

describe('分类清单', () => {
  it('制度分类为 8 个', () => {
    expect(HANDBOOK_CATEGORIES).toHaveLength(8)
    expect(HANDBOOK_CATEGORIES.map((item) => item.name)).toContain('假期管理')
  })

  it('工作资料类型包含报告/项目文档/会议纪要', () => {
    expect(WORK_CATEGORIES.map((item) => item.name)).toEqual(['报告', '项目文档', '会议纪要'])
  })
})
