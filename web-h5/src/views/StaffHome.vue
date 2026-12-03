<template>
  <div class="h5-page">
    <header class="h5-header">
      <div>
        <div class="h5-header__title">员工手册</div>
        <div class="h5-header__sub">{{ store.displayName }} · {{ store.deptName }}</div>
      </div>
      <button class="link-btn" @click="onLogout">登出</button>
    </header>

    <div class="h5-body">
      <div class="welcome">
        <h2>有什么可以帮你？</h2>
        <p>制度、流程、工作资料都可以直接问，答案会标注来源条款。</p>
        <button class="ask-btn" @click="$router.push('/staff/chat')">直接提问</button>
      </div>

      <p class="section-title">制度分类（8 个）</p>
      <div class="category-grid">
        <div v-for="item in HANDBOOK_CATEGORIES" :key="item.id" class="category-card" @click="openChat(item.name)">
          <span class="category-card__icon">{{ item.icon }}</span>
          {{ item.name }}
        </div>
      </div>

      <p class="section-title">工作资料</p>
      <div class="category-grid">
        <div v-for="item in WORK_CATEGORIES" :key="item.id" class="category-card" @click="openChat(item.name)">
          <span class="category-card__icon">{{ item.icon }}</span>
          {{ item.name }}
        </div>
      </div>

      <p class="notice notice--info">
        机密条目仅显示本部门可见内容；{{ store.deptName }} 之外的机密条款不会出现在检索结果中。
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'

import { HANDBOOK_CATEGORIES, WORK_CATEGORIES } from '@/router/guard'
import { useStaffAuthStore } from '@/stores/staffAuth'

const store = useStaffAuthStore()
const router = useRouter()

function openChat(category: string) {
  void router.push({ name: 'staff-chat', query: { category } })
}

async function onLogout() {
  store.logout()
  await router.replace({ name: 'staff-login' })
}
</script>

<style scoped>
.link-btn {
  background: transparent;
  border: none;
  color: #fff;
  font-size: 14px;
}
.ask-btn {
  margin-top: 12px;
  padding: 8px 16px;
  border-radius: 18px;
  border: none;
  background: #fff;
  color: #3b6cf5;
  font-size: 14px;
  font-weight: 600;
}
</style>
