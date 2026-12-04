import type { RouteLocationRaw } from 'vue-router'

export interface StaffGuardInput {
  requiresAuth: boolean
  isPublic?: boolean
  token: string | null
  fullPath: string
}

export interface AuthGuardInput extends StaffGuardInput {
  /** 未登录时跳转的登录页路由名（客服与员工各自不同） */
  loginRoute: string
}

/** 通用守卫：需要登录但无 token 时跳对应登录页并带 redirect。 */
export function resolveAuthGuard(input: AuthGuardInput): true | RouteLocationRaw {
  if (input.isPublic || !input.requiresAuth) {
    return true
  }
  if (!input.token) {
    return { name: input.loginRoute, query: { redirect: input.fullPath } }
  }
  return true
}

/** 员工端守卫（兼容旧调用）。 */
export function resolveStaffGuard(input: StaffGuardInput): true | RouteLocationRaw {
  return resolveAuthGuard({ ...input, loginRoute: 'staff-login' })
}

/** 三套登录页各自独立：客服中心 / 员工手册 / 客户问答。 */
export function resolveLoginRoute(routeName: string): string {
  if (routeName === 'service-center') return 'service-login'
  if (routeName === 'staff-home' || routeName === 'staff-chat') return 'staff-login'
  return 'customer-login'
}

/** 8 个制度分类 + 工作资料类型（FR-19）。 */
export interface HandbookCategory {
  id: number
  name: string
  icon: string
}

export const HANDBOOK_CATEGORIES: HandbookCategory[] = [
  { id: 1, name: '入职与试用', icon: '👋' },
  { id: 2, name: '考勤管理', icon: '🕘' },
  { id: 3, name: '假期管理', icon: '🏖️' },
  { id: 4, name: '薪酬福利', icon: '💰' },
  { id: 5, name: '绩效与晋升', icon: '📈' },
  { id: 6, name: '培训发展', icon: '🎓' },
  { id: 7, name: '保密与合规', icon: '🔒' },
  { id: 8, name: '离职管理', icon: '📤' },
]

export const WORK_CATEGORIES: HandbookCategory[] = [
  { id: 101, name: '报告', icon: '📊' },
  { id: 102, name: '项目文档', icon: '📁' },
  { id: 103, name: '会议纪要', icon: '📝' },
]
