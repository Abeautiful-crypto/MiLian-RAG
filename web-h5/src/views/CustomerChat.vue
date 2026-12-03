<template>
  <ChatPanel
    app-type="customer"
    title="米连智能客服"
    :subtitle="`${store.displayName || '已登录'} · 仅公开知识`"
    :suggestions="suggestions"
  >
    <template #action>
      <button class="link-btn" @click="onLogout">退出</button>
    </template>
  </ChatPanel>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'

import ChatPanel from '@/components/ChatPanel.vue'
import { useStaffAuthStore } from '@/stores/staffAuth'
import http, { type ApiBody } from '@/utils/http'

const store = useStaffAuthStore()
const router = useRouter()
const suggestions = ref<string[]>([])

onMounted(async () => {
  try {
    const { data } = await http.get<ApiBody<{ items: string[] }>>('/chat/suggestions', {
      params: { app_type: 'customer' },
    })
    if (data.code === 0) {
      suggestions.value = data.data.items
    }
  } catch {
    suggestions.value = ['怎么申请退款？', '发票怎么开？', '配送需要多久？']
  }
})

async function onLogout() {
  store.logout()
  await router.replace({ name: 'customer-login' })
}
</script>

<style scoped>
.link-btn {
  background: transparent;
  border: none;
  color: #fff;
  font-size: 14px;
}
</style>
