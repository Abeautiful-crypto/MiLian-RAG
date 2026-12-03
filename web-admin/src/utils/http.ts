import axios, { type AxiosInstance } from 'axios'
import { ElMessage } from 'element-plus'

import router from '@/router'
import { clearSession, getToken } from './session'

export interface ApiBody<T> {
  code: number
  message: string
  data: T
  request_id: string
}

const http: AxiosInstance = axios.create({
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
    const status = error?.response?.status
    if (status === 401) {
      clearSession()
      const redirect = router.currentRoute.value.fullPath
      void router.replace({ name: 'login', query: { redirect } })
    } else if (status === 403) {
      // 不显示资源名，避免泄露存在性
      ElMessage.error('无权访问')
    } else if (status >= 500) {
      ElMessage.error(`服务暂时不可用，请稍后重试（${error?.response?.data?.request_id || '-'}）`)
    }
    return Promise.reject(error)
  },
)

export default http
