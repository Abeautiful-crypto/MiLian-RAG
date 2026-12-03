import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

import { getRole, getToken } from '@/utils/session'
import { resolveGuard } from './guard'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/Login.vue'),
    meta: { public: true },
  },
  {
    path: '/',
    component: () => import('@/views/Layout.vue'),
    meta: { requiresAuth: true },
    children: [
      { path: '', name: 'dashboard', component: () => import('@/views/Dashboard.vue') },
      {
        path: 'kb/:kbType(service|handbook|work)',
        name: 'kb',
        component: () => import('@/views/kb/KbList.vue'),
        props: true,
        meta: { roles: ['admin', 'editor'] },
      },
      {
        path: 'tasks',
        name: 'tasks',
        component: () => import('@/views/tasks/TaskList.vue'),
        meta: { roles: ['admin', 'editor'] },
      },
      {
        path: 'retrieval-test',
        name: 'retrieval-test',
        component: () => import('@/views/retrieval/RetrievalTest.vue'),
        meta: { roles: ['admin'] },
      },
      {
        path: 'agent',
        name: 'agent',
        component: () => import('@/views/agent/AgentConsole.vue'),
        meta: { roles: ['admin'] },
      },
      {
        path: 'audit',
        name: 'audit',
        component: () => import('@/views/audit/AuditLog.vue'),
        meta: { roles: ['admin'] },
      },
      { path: '403', name: 'forbidden', component: () => import('@/views/Forbidden.vue') },
      { path: ':pathMatch(.*)*', name: 'not-found', component: () => import('@/views/NotFound.vue') },
    ],
  },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
})

router.beforeEach((to) => {
  const target = to.matched[to.matched.length - 1]
  return resolveGuard({
    requiresAuth: Boolean(target?.meta.requiresAuth ?? to.meta.requiresAuth),
    isPublic: Boolean(to.meta.public),
    roles: (to.meta.roles as string[] | undefined) ?? undefined,
    token: getToken(),
    role: getRole(),
    fullPath: to.fullPath,
  })
})

export default router
