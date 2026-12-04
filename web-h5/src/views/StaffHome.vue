<template>
  <div class="h5-page">
    <header class="h5-header">
      <div>
        <div class="h5-header__title">员工手册</div>
        <div class="h5-header__sub">{{ store.displayName }} · {{ store.deptName }}</div>
      </div>
      <div class="header-actions">
        <button v-if="canUseAgentConsole" class="link-btn" @click="$router.push('/service')">客服中心</button>
        <button class="link-btn" @click="onLogout">登出</button>
      </div>
    </header>

    <div class="h5-body">
      <div class="welcome">
        <h2>有什么可以帮你？</h2>
        <p>制度、流程、工作资料都可以直接问，答案会标注来源条款。</p>
        <button class="ask-btn" @click="$router.push('/staff/chat')">全局提问</button>
      </div>

      <p class="section-title">制度分类（点进去只在该分类内检索）</p>
      <div class="category-grid">
        <div v-for="item in handbook" :key="item.id" class="category-card" @click="openChat(item)">
          <span class="category-card__icon">{{ item.icon }}</span>
          {{ item.name }}
        </div>
      </div>

      <p class="section-title">工作资料</p>
      <div class="category-grid">
        <div v-for="item in work" :key="item.id" class="category-card" @click="openChat(item)">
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
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'

import { HANDBOOK_CATEGORIES, WORK_CATEGORIES, type HandbookCategory } from '@/router/guard'
import { useStaffAuthStore } from '@/stores/staffAuth'
import http, { type ApiBody } from '@/utils/http'
import { canUseAgentConsole as canUseConsole } from '@/utils/service'

const store = useStaffAuthStore()
const router = useRouter()
const canUseAgentConsole = computed(() => {
  const user = store.user
  return Boolean(user && canUseConsole(user.role, user.dept_id))
})

const ICONS: Record<string, string> = {
  入职与试用: '👋',
  考勤管理: '🕘',
  假期管理: '🏖️',
  薪酬福利: '💰',
  绩效与晋升: '📈',
  培训发展: '🎓',
  保密与合规: '🔒',
  离职管理: '📤',
  报告: '📊',
  项目文档: '📁',
  会议纪要: '📝',
}

const handbook = ref<HandbookCategory[]>(HANDBOOK_CATEGORIES)
const work = ref<HandbookCategory[]>(WORK_CATEGORIES)

interface RawCategory {
  id: number
  kb_type: string
  name: string
}

function toCategory(item: RawCategory): HandbookCategory {
  return { id: item.id, name: item.name, icon: ICONS[item.name] || '📄' }
}

onMounted(async () => {
  try {
    const { data } = await http.get<ApiBody<{ handbook: RawCategory[]; work: RawCategory[] }>>(
      '/chat/categories',
    )
    if (data.code === 0 && data.data) {
      // 用后端真实分类 ID，保证分类检索命中数据库里的分类
      if (data.data.handbook?.length) handbook.value = data.data.handbook.map(toCategory)
      if (data.data.work?.length) work.value = data.data.work.map(toCategory)
    }
  } catch {
    // 接口不可用时回退到内置分类（仅用于展示）
  }
})

function openChat(item: HandbookCategory) {
  void router.push({ name: 'staff-chat', query: { category_id: String(item.id), category: item.name } })
}

async function onLogout() {
  store.logout()
  await router.replace({ name: 'staff-login' })
}
</script>

<style scoped>
.header-actions {
  display: flex;
  gap: 12px;
}
.link-btn {
  background: transparent;
  border: none;
  color: #fff;
  font-size: 13px;
  padding: 0;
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
