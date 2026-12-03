<template>
  <div class="dashboard">
    <section class="cards">
      <div v-for="card in cards" :key="card.label" class="card">
        <p class="card__label">{{ card.label }}</p>
        <p class="card__value">{{ card.value }}</p>
        <p class="card__hint">{{ card.hint }}</p>
      </div>
    </section>

    <section class="panel">
      <h3>快速开始</h3>
      <ol class="steps">
        <li>在「客服知识库 / 员工手册 / 工作资料」新增条目并上传文档</li>
        <li>选择切片策略提交向量化，等待任务状态变为「已入库」</li>
        <li>用「检索测试」验证权限过滤：客户身份问内部制度应显示已拦截</li>
      </ol>
      <p class="tip">提示：客服库条目只能是 public；机密条目需要选择部门。</p>
    </section>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'

import http, { type ApiBody } from '@/utils/http'

interface Stats {
  documents: number
  chunks: number
  tasks_running: number
  tasks_failed: number
}

const stats = ref<Stats | null>(null)

const cards = ref([
  { label: '知识条目', value: '-', hint: '三个知识库合计' },
  { label: '已入库切片', value: '-', hint: 'MySQL 与 Milvus 应一致' },
  { label: '处理中任务', value: '-', hint: '解析 / 切片 / 向量化' },
  { label: '失败任务', value: '-', hint: '可在任务页重跑' },
])

onMounted(async () => {
  try {
    const { data } = await http.get<ApiBody<Stats>>('/admin/stats')
    if (data.code === 0 && data.data) {
      stats.value = data.data
      cards.value = [
        { label: '知识条目', value: String(data.data.documents), hint: '三个知识库合计' },
        { label: '已入库切片', value: String(data.data.chunks), hint: 'MySQL 与 Milvus 应一致' },
        { label: '处理中任务', value: String(data.data.tasks_running), hint: '解析 / 切片 / 向量化' },
        { label: '失败任务', value: String(data.data.tasks_failed), hint: '可在任务页重跑' },
      ]
    }
  } catch {
    // 后端未启动时保持占位，不阻塞页面
  }
})
</script>

<style scoped>
.cards {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}
.card {
  background: #fff;
  border: 1px solid #eef2f8;
  border-radius: 12px;
  padding: 18px 20px;
}
.card__label {
  margin: 0;
  color: #8a95a5;
  font-size: 13px;
}
.card__value {
  margin: 8px 0 4px;
  font-size: 26px;
  font-weight: 700;
  color: #263041;
}
.card__hint {
  margin: 0;
  color: #9aa6b6;
  font-size: 12px;
}
.panel {
  margin-top: 20px;
  background: #fff;
  border: 1px solid #eef2f8;
  border-radius: 12px;
  padding: 20px 24px;
}
.panel h3 {
  margin: 0 0 12px;
  font-size: 15px;
  color: #263041;
}
.steps {
  margin: 0;
  padding-left: 20px;
  color: #3c4257;
  font-size: 14px;
  line-height: 2;
}
.tip {
  margin: 12px 0 0;
  color: #2b5fd9;
  background: #eef3ff;
  border-radius: 8px;
  padding: 10px 12px;
  font-size: 13px;
}
</style>
