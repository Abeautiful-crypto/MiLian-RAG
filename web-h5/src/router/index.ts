import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

import { getToken } from '@/stores/staffAuth'
import { resolveAuthGuard, resolveLoginRoute } from './guard'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'customer-login',
    component: () => import('@/views/CustomerLogin.vue'),
    meta: { public: true },
  },
  {
    path: '/',
    name: 'customer-chat',
    component: () => import('@/views/CustomerChat.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/staff/login',
    name: 'staff-login',
    component: () => import('@/views/StaffLogin.vue'),
    meta: { public: true },
  },
  {
    path: '/staff',
    name: 'staff-home',
    component: () => import('@/views/StaffHome.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/staff/chat',
    name: 'staff-chat',
    component: () => import('@/views/StaffChat.vue'),
    meta: { requiresAuth: true },
  },
  // 客服中心：独立登录页 + 独立工作台，不与员工手册共用页面
  {
    path: '/service/login',
    name: 'service-login',
    component: () => import('@/views/ServiceLogin.vue'),
    meta: { public: true },
  },
  {
    path: '/service',
    name: 'service-center',
    component: () => import('@/views/ServiceCenter.vue'),
    meta: { requiresAuth: true },
  },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
})

router.beforeEach((to) => {
  return resolveAuthGuard({
    requiresAuth: Boolean(to.meta.requiresAuth),
    isPublic: Boolean(to.meta.public),
    token: getToken(),
    fullPath: to.fullPath,
    loginRoute: resolveLoginRoute(String(to.name)),
  })
})

export default router
