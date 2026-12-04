import axios from 'axios'

import router from '@/router'
import { resolveLoginRoute } from '@/router/guard'
import { getToken, clearToken } from '@/stores/staffAuth'

export interface ApiBody<T> {
  code: number
  message: string
  data: T
  request_id: string
}

const http = axios.create({
  baseURL: import.meta.env.VITE_API_BASE || '/api/v1',
  timeout: 15000,
})

http.interceptors.request.use((config) => {
  const token = getToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

http.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error?.response?.status === 401) {
      clearToken()
      const current = router.currentRoute.value
      if (current.meta.requiresAuth) {
        void router.replace({ name: resolveLoginRoute(String(current.name)), query: { redirect: current.fullPath } })
      }
    }
    return Promise.reject(error)
  },
)

export default http
