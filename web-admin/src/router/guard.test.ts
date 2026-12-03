import { describe, expect, it } from 'vitest'
import { menuForRole, resolveGuard } from './guard'

describe('resolveGuard', () => {
  it('未登录访问受保护路由跳登录并带 redirect', () => {
    const result = resolveGuard({
      requiresAuth: true,
      token: null,
      role: null,
      fullPath: '/kb/service',
    })
    expect(result).toEqual({ name: 'login', query: { redirect: '/kb/service' } })
  })

  it('公开路由无需登录即可访问', () => {
    expect(
      resolveGuard({ requiresAuth: false, isPublic: true, token: null, role: null, fullPath: '/login' }),
    ).toBe(true)
  })

  it('已登录但角色不符跳 403', () => {
    const result = resolveGuard({
      requiresAuth: true,
      roles: ['admin'],
      token: 'jwt',
      role: 'editor',
      fullPath: '/retrieval-test',
    })
    expect(result).toEqual({ name: 'forbidden' })
  })

  it('admin 可访问受限路由', () => {
    expect(
      resolveGuard({
        requiresAuth: true,
        roles: ['admin'],
        token: 'jwt',
        role: 'admin',
        fullPath: '/audit',
      }),
    ).toBe(true)
  })

  it('已登录且路由不限制角色时放行', () => {
    expect(
      resolveGuard({ requiresAuth: true, token: 'jwt', role: 'staff', fullPath: '/dashboard' }),
    ).toBe(true)
  })
})

describe('menuForRole', () => {
  it('editor 看不到检索测试与审计日志', () => {
    const names = menuForRole('editor').map((item) => item.name)
    expect(names).toContain('kb-service')
    expect(names).not.toContain('retrieval-test')
    expect(names).not.toContain('audit')
  })

  it('admin 可见全部菜单', () => {
    const names = menuForRole('admin').map((item) => item.name)
    expect(names).toEqual(
      expect.arrayContaining(['dashboard', 'kb-service', 'kb-handbook', 'kb-work', 'tasks', 'retrieval-test', 'audit']),
    )
  })

  it('未知角色无菜单', () => {
    expect(menuForRole(null)).toHaveLength(0)
    expect(menuForRole('guest')).toHaveLength(0)
  })
})
