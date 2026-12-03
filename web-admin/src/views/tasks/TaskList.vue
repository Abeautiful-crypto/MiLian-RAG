<template>
  <div class="page">
    <header class="page__head">
      <div>
        <h2>向量化任务</h2>
        <p class="sub">每 2s 轮询一次；处理中/待处理时自动刷新，全部结束后停止</p>
      </div>
      <el-button @click="load">刷新</el-button>
    </header>

    <el-card shadow="never">
      <el-table :data="tasks" v-loading="loading" empty-text="暂无向量化任务">
        <el-table-column prop="id" label="任务" width="80" />
        <el-table-column prop="doc_id" label="条目" width="80" />
        <el-table-column prop="strategy" label="策略" width="110" />
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="进度" min-width="180">
          <template #default="{ row }">
            <el-progress :percentage="row.progress" :status="progressStatus(row.status)" />
          </template>
        </el-table-column>
        <el-table-column prop="retry_count" label="重试" width="80" />
        <el-table-column label="失败原因" min-width="220">
          <template #default="{ row }">
            <span v-if="row.error_msg" class="error-text">{{ row.error_msg }}</span>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="updated_at" label="更新时间" width="180">
          <template #default="{ row }">{{ formatTime(row.updated_at) }}</template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'

import { fetchTasks, type TaskItem } from '@/api/kb'
import { startPolling, stopPolling } from '@/utils/polling'

const PAGE_POLL_ID = -1

const tasks = ref<TaskItem[]>([])
const loading = ref(false)

function statusType(status: string) {
  switch (status) {
    case '已入库':
      return 'success'
    case '处理中':
      return 'primary'
    case '失败':
      return 'danger'
    default:
      return 'info'
  }
}

function progressStatus(status: string) {
  if (status === '失败') return 'exception'
  if (status === '已入库') return 'success'
  return undefined
}

function formatTime(value: string) {
  if (!value) return '-'
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

async function load(): Promise<boolean> {
  loading.value = true
  try {
    const result = await fetchTasks({ page: 1, page_size: 50 })
    if (result.code === 0) {
      tasks.value = result.data.items
    }
    const running = tasks.value.some((task) => task.status === '处理中' || task.status === '待处理')
    if (!running) {
      stopPolling(PAGE_POLL_ID)
    }
    return !running
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await load()
  startPolling(PAGE_POLL_ID, async () => {
    const done = await load()
    return done
  })
})

onBeforeUnmount(() => stopPolling(PAGE_POLL_ID))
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
.error-text {
  color: #e05252;
  font-size: 13px;
}
.muted {
  color: #b7c0cd;
}
</style>
