<template>
  <ChatPanel
    app-type="customer"
    title="米连智能客服"
    subtitle="免登录 · 仅公开知识"
    :suggestions="suggestions"
  />
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'

import ChatPanel from '@/components/ChatPanel.vue'
import http, { type ApiBody } from '@/utils/http'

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
</script>
