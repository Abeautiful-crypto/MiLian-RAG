<template>
  <ChatPanel
    app-type="staff"
    :title="categoryName ? `${categoryName} · 制度问答` : '员工手册助手'"
    :subtitle="categoryName ? '已限定在该分类内检索' : '按可见范围检索 · 引用可溯源'"
    :category-id="categoryId"
    :category-name="categoryName"
  >
    <template #action>
      <button class="back-btn" @click="$router.push('/staff')">返回</button>
    </template>
  </ChatPanel>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

import ChatPanel from '@/components/ChatPanel.vue'

const route = useRoute()

const categoryId = computed(() => Number(route.query.category_id || 0))
const categoryName = computed(() => String(route.query.category || ''))
</script>

<style scoped>
.back-btn {
  background: transparent;
  border: none;
  color: #fff;
  font-size: 14px;
}
</style>
