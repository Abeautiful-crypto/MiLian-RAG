<template>
  <div class="page">
    <header class="page__head">
      <div>
        <h2>审计日志</h2>
        <p class="sub">管理端写操作与检索测试均留痕（who / action / target / ip）</p>
      </div>
      <el-button @click="load">刷新</el-button>
    </header>

    <el-card shadow="never">
      <el-table :data="rows" v-loading="loading" empty-text="暂无审计记录">
        <el-table-column prop="created_at" label="时间" width="190">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column prop="user_name" label="操作人" width="140" />
        <el-table-column prop="action" label="动作" width="160" />
        <el-table-column prop="target_type" label="对象类型" width="120" />
        <el-table-column prop="target_id" label="对象" width="120" />
        <el-table-column prop="detail" label="详情" min-width="220" />
        <el-table-column prop="ip" label="IP" width="140" />
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'

import { fetchAuditLogs } from '@/api/kb'

const rows = ref<Record<string, unknown>[]>([])
const loading = ref(false)

function formatTime(value: unknown) {
  if (!value) return '-'
  return new Date(String(value)).toLocaleString('zh-CN', { hour12: false })
}

async function load() {
  loading.value = true
  try {
    const result = await fetchAuditLogs({ page: 1, page_size: 50 })
    if (result.code === 0) {
      rows.value = result.data.items
    }
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.page__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}
h2 {
  margin: 0;
  font-size: 18px;
  color: #263041;
}
.sub {
  margin: 6px 0 0;
  font-size: 13px;
  color: #8a95a5;
}
</style>
