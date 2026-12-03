import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

import { getToken } from '@/stores/staffAuth'
import { resolveAuthGuard } from './guard'

const STAFF_ROUTES = new Set(['staff-home', 'staff-chat'])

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
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
})

router.beforeEach((to) => {
  const isStaff = STAFF_ROUTES.has(String(to.name))
  return resolveAuthGuard({
    requiresAuth: Boolean(to.meta.requiresAuth),
    isPublic: Boolean(to.meta.public),
    token: getToken(),
    fullPath: to.fullPath,
    loginRoute: isStaff ? 'staff-login' : 'customer-login',
  })
})

export default router
