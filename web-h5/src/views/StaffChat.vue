<template>
  <ChatPanel app-type="staff" title="员工手册助手" subtitle="按可见范围检索 · 引用可溯源">
    <template #action>
      <button class="back-btn" @click="$router.push('/staff')">返回</button>
    </template>
  </ChatPanel>
</template>

<script setup lang="ts">
import ChatPanel from '@/components/ChatPanel.vue'
</script>

<style scoped>
.back-btn {
  background: transparent;
  border: none;
  color: #fff;
  font-size: 14px;
}
</style>
