<template>
  <div class="layout">
    <aside class="sidebar">
      <div class="sidebar__brand">
        <span class="logo">米</span>
        <span class="name">知识库管理端</span>
      </div>
      <el-menu :default-active="activeMenu" class="menu" background-color="#263041" text-color="#c7d0de"
        active-text-color="#ffffff" router>
        <el-menu-item v-for="item in menu" :key="item.name" :index="resolvePath(item.name)">
          {{ item.title }}
        </el-menu-item>
      </el-menu>
    </aside>

    <section class="main">
      <header class="topbar">
        <div class="crumb">{{ currentTitle }}</div>
        <div class="user">
          <el-tag size="small" effect="plain">{{ roleLabel }}</el-tag>
          <span class="user__name">{{ store.displayName || '未登录' }}</span>
          <el-button link type="primary" @click="onLogout">退出</el-button>
        </div>
      </header>
      <main class="content">
        <!-- 按路径重建：避免 /kb/service → /kb/handbook 复用同一实例导致数据串库 -->
        <router-view :key="$route.fullPath" />
      </main>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { menuForRole } from '@/router/guard'
import { useAuthStore } from '@/stores/auth'

const store = useAuthStore()
const route = useRoute()
const router = useRouter()

const menu = computed(() => menuForRole(store.role))
const activeMenu = computed(() => route.path)

const roleLabel = computed(() => {
  switch (store.role) {
    case 'admin':
      return '管理员'
    case 'editor':
      return '编辑'
    default:
      return '访客'
  }
})

const currentTitle = computed(() => {
  const found = menu.value.find((item) => resolvePath(item.name) === route.path)
  if (found) return found.title
  return route.name === 'dashboard' ? '概览' : '知识库管理'
})

function resolvePath(name: string): string {
  if (name === 'dashboard') return '/'
  if (name.startsWith('kb-')) return `/kb/${name.slice(3)}`
  return `/${name}`
}

async function onLogout() {
  store.logout()
  await router.replace({ name: 'login' })
}
</script>

<style scoped>
.layout {
  display: flex;
  min-height: 100vh;
  background: #f6f8fc;
}
.sidebar {
  width: 220px;
  background: #263041;
  color: #fff;
  flex-shrink: 0;
}
.sidebar__brand {
  height: 56px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 18px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
}
.logo {
  width: 28px;
  height: 28px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  background: linear-gradient(135deg, #3b6cf5, #7b8ff0);
  font-weight: 700;
}
.name {
  font-size: 14px;
  font-weight: 600;
}
.menu {
  border-right: none;
}
.main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.topbar {
  height: 56px;
  background: #fff;
  border-bottom: 1px solid #eef2f8;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 24px;
}
.crumb {
  font-size: 14px;
  color: #263041;
  font-weight: 600;
}
.user {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
  color: #5c6672;
}
.content {
  padding: 24px;
}
</style>
