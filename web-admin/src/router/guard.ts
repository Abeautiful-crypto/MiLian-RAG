import type { RouteLocationRaw } from 'vue-router'

/** 守卫输入：全部显式传入，便于单测（不读全局状态）。 */
export interface GuardInput {
  /** 路由是否需要登录 */
  requiresAuth: boolean
  /** 公开路由（登录页） */
  isPublic?: boolean
  /** 允许的角色；为空表示任意登录用户 */
  roles?: string[]
  token: string | null
  role: string | null
  fullPath: string
}

/**
 * 路由守卫的纯函数实现（体验层拦截；真正的权限在后端）。
 * - 未登录访问受保护路由 → 登录页，携带 redirect
 * - 角色不匹配 → 403（不提示具体资源）
 */
export function resolveGuard(input: GuardInput): true | RouteLocationRaw {
  if (input.isPublic || !input.requiresAuth) {
    return true
  }
  if (!input.token) {
    return { name: 'login', query: { redirect: input.fullPath } }
  }
  if (input.roles && input.roles.length > 0) {
    if (!input.role || !input.roles.includes(input.role)) {
      return { name: 'forbidden' }
    }
  }
  return true
}

/** 按角色生成导航项（F1.5 断言：左侧导航按 role 渲染）。 */
export interface MenuItem {
  name: string
  title: string
  roles: string[]
}

export const MENU_ITEMS: MenuItem[] = [
  { name: 'dashboard', title: '概览', roles: ['admin', 'editor'] },
  { name: 'kb-service', title: '客服知识库', roles: ['admin', 'editor'] },
  { name: 'kb-handbook', title: '员工手册', roles: ['admin', 'editor'] },
  { name: 'kb-work', title: '工作资料', roles: ['admin', 'editor'] },
  { name: 'tasks', title: '向量化任务', roles: ['admin', 'editor'] },
  { name: 'agent', title: '客服工作台', roles: ['admin'] },
  { name: 'retrieval-test', title: '检索测试', roles: ['admin'] },
  { name: 'audit', title: '审计日志', roles: ['admin'] },
]

export function menuForRole(role: string | null): MenuItem[] {
  if (!role) return []
  return MENU_ITEMS.filter((item) => item.roles.includes(role))
}
