import { defineStore } from 'pinia'

import http, { type ApiBody } from '@/utils/http'

const TOKEN_KEY = 'milian_staff_token'
const USER_KEY = 'milian_staff_user'

export interface StaffUser {
  id: number
  name: string
  role: string
  dept_id: number
  dept_name?: string
}

export function getToken(): string | null {
  return sessionStorage.getItem(TOKEN_KEY)
}

export function clearToken(): void {
  sessionStorage.removeItem(TOKEN_KEY)
  sessionStorage.removeItem(USER_KEY)
}

export function getUser(): StaffUser | null {
  const raw = sessionStorage.getItem(USER_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as StaffUser
  } catch {
    return null
  }
}

export const useStaffAuthStore = defineStore('staffAuth', {
  state: () => ({ token: getToken(), user: getUser(), loading: false }),
  getters: {
    isLoggedIn: (state) => Boolean(state.token),
    displayName: (state) => state.user?.name ?? '',
    deptName: (state) => state.user?.dept_name ?? '本部门',
  },
  actions: {
    async login(username: string, password: string) {
      this.loading = true
      try {
        const { data } = await http.post<ApiBody<{ token: string; user: StaffUser }>>('/auth/login', {
          username,
          password,
        })
        if (data.code !== 0) throw new Error(data.message || '登录失败')
        this.token = data.data.token
        this.user = data.data.user
        sessionStorage.setItem(TOKEN_KEY, data.data.token)
        sessionStorage.setItem(USER_KEY, JSON.stringify(data.data.user))
      } finally {
        this.loading = false
      }
    },
    async register(username: string, password: string, nickname: string) {
      this.loading = true
      try {
        const { data } = await http.post<ApiBody<{ token: string; user: StaffUser }>>('/auth/register', {
          username,
          password,
          nickname,
        })
        if (data.code !== 0) throw new Error(data.message || '注册失败')
        this.token = data.data.token
        this.user = data.data.user
        sessionStorage.setItem(TOKEN_KEY, data.data.token)
        sessionStorage.setItem(USER_KEY, JSON.stringify(data.data.user))
      } finally {
        this.loading = false
      }
    },
    logout() {
      this.token = null
      this.user = null
      clearToken()
    },
  },
})
