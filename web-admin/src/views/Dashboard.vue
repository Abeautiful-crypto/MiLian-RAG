<template>
  <div class="dashboard">
    <section class="cards">
      <div v-for="card in cards" :key="card.label" class="card">
        <p class="card__label">{{ card.label }}</p>
        <p class="card__value" :class="{ 'card__value--warn': card.warn }">{{ card.value }}</p>
        <p class="card__hint">{{ card.hint }}</p>
      </div>
    </section>

    <section class="panel">
      <h3>各知识库条目数</h3>
      <div class="kb-row">
        <div v-for="item in byKbType" :key="item.kb_type" class="kb-chip">
          <span class="kb-chip__name">{{ KB_LABEL[item.kb_type] || item.kb_type }}</span>
          <span class="kb-chip__count">{{ item.count }}</span>
        </div>
      </div>
    </section>

    <section class="panel">
      <h3>快速开始</h3>
      <ol class="steps">
        <li>在「客服知识库 / 员工手册 / 工作资料」点击「新增条目」，可上传 PDF / Word / Excel / 图片或直接粘贴正文</li>
        <li>保存后自动入队，在「向量化任务」看进度；失败可点「重试」</li>
        <li>用「检索测试」验证权限过滤：客户身份问内部制度应显示已拦截</li>
      </ol>
      <p class="tip">提示：客服库条目只能是 public；机密条目需要选择部门。</p>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

import http, { type ApiBody } from '@/utils/http'

interface KbCount {
  kb_type: string
  count: number
}

interface Stats {
  document_count: number
  chunk_count: number
  running_tasks: number
  failed_tasks: number
  search_today: number
  blocked_today: number
  by_kb_type: KbCount[]
}

const KB_LABEL: Record<string, string> = {
  service: '客服知识库',
  handbook: '员工手册',
  work: '工作资料',
}

const stats = ref<Stats | null>(null)
const loading = ref(false)

const byKbType = computed(() => stats.value?.by_kb_type ?? [])

const cards = computed(() => {
  const data = stats.value
  const show = (value?: number) => (data ? String(value ?? 0) : '-')
  return [
    { label: '知识条目', value: show(data?.document_count), hint: '三个知识库合计' },
    { label: '已入库切片', value: show(data?.chunk_count), hint: 'MySQL 与 Milvus 应一致' },
    { label: '处理中任务', value: show(data?.running_tasks), hint: '解析 / 切片 / 向量化' },
    { label: '失败任务', value: show(data?.failed_tasks), hint: '可在任务页重试', warn: (data?.failed_tasks ?? 0) > 0 },
    { label: '今日检索', value: show(data?.search_today), hint: '含客服与员工端' },
    { label: '今日拦截', value: show(data?.blocked_today), hint: '越权候选被过滤的次数', warn: (data?.blocked_today ?? 0) > 0 },
  ]
})

async function load() {
  loading.value = true
  try {
    const { data } = await http.get<ApiBody<Stats>>('/admin/stats')
    if (data.code === 0) {
      stats.value = data.data
    }
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.cards {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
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
.card__value--warn {
  color: #e05252;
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
  margin: 0 0 14px;
  font-size: 15px;
  color: #263041;
}
.kb-row {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
}
.kb-chip {
  display: flex;
  align-items: center;
  gap: 10px;
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 10px 16px;
  background: #f8fbff;
}
.kb-chip__name {
  font-size: 13px;
  color: #5c6672;
}
.kb-chip__count {
  font-size: 18px;
  font-weight: 700;
  color: #3b6cf5;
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
