import { defineStore } from 'pinia'

import http, { type ApiBody } from '@/utils/http'
import { clearSession, getToken, getUser, saveSession, type SessionUser } from '@/utils/session'

interface LoginPayload {
  token: string
  expires_in: number
  user: SessionUser
}

export const useAuthStore = defineStore('auth', {
  state: () => ({
    token: getToken(),
    user: getUser() as SessionUser | null,
    loading: false,
  }),
  getters: {
    isLoggedIn: (state) => Boolean(state.token),
    role: (state) => state.user?.role ?? null,
    displayName: (state) => state.user?.name ?? '',
  },
  actions: {
    async login(username: string, password: string) {
      this.loading = true
      try {
        const { data } = await http.post<ApiBody<LoginPayload>>('/auth/login', { username, password })
        if (data.code !== 0) {
          throw new Error(data.message || '登录失败')
        }
        this.token = data.data.token
        this.user = data.data.user
        saveSession(data.data.token, data.data.user)
      } finally {
        this.loading = false
      }
    },
    logout() {
      this.token = null
      this.user = null
      clearSession()
    },
  },
})
