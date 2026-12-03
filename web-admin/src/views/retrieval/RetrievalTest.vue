<template>
  <div class="page">
    <header class="page__head">
      <div>
        <h2>检索测试</h2>
        <p class="sub">以客户 / 员工身份检索，验证三级权限过滤（AC-11 越权证据来源）</p>
      </div>
    </header>

    <el-card shadow="never">
      <el-form label-width="96px">
        <el-form-item label="模拟身份">
          <el-radio-group v-model="identity">
            <el-radio-button value="customer">客户（匿名）</el-radio-button>
            <el-radio-button value="staff">员工</el-radio-button>
          </el-radio-group>
          <el-select v-if="identity === 'staff'" v-model="deptId" style="width: 180px; margin-left: 12px">
            <el-option v-for="dept in DEPTS" :key="dept.id" :label="dept.name" :value="dept.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="问句">
          <el-input v-model="query" type="textarea" :rows="2" placeholder="例如：年假有几天？" />
        </el-form-item>
        <el-form-item label="示例">
          <div class="samples">
            <el-button v-for="item in SAMPLES" :key="item" size="small" @click="run(item)">{{ item }}</el-button>
          </div>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="loading" @click="run()">执行检索</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card v-if="result" shadow="never" class="result">
      <div class="stats">
        <el-tag type="info">召回 {{ result.recall_count }} 条</el-tag>
        <el-tag type="primary">重排 {{ result.rerank_count }} 条</el-tag>
        <el-tag :type="result.blocked_count > 0 ? 'warning' : 'success'">
          已拦截 {{ result.blocked_count }} 条（无权查阅）
        </el-tag>
        <el-tag type="info">{{ result.latency_ms }} ms</el-tag>
        <el-tag v-if="result.degraded" type="danger">降级</el-tag>
      </div>
      <p class="filter">下推过滤表达式：{{ result.filter_expr }}</p>

      <el-empty v-if="!result.refs.length" description="本次检索没有可见结果（被拦截内容不展示标题与摘要）" />
      <div v-for="(ref, index) in result.refs" :key="ref.chunk_id" class="ref">
        <p class="ref__head">[{{ index + 1 }}] {{ ref.chunk_id }} · {{ ref.metadata.section_path || '无章节' }}</p>
        <p class="ref__body">{{ ref.content }}</p>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'

import { retrievalTest } from '@/api/kb'

const DEPTS = [
  { id: 1, name: '信息技术部' },
  { id: 2, name: '人力资源部' },
  { id: 3, name: '财务部' },
]

const SAMPLES = ['年假有几天？', '薪酬结构是怎么规定的？', '怎么申请退款？']

interface Result {
  recall_count: number
  rerank_count: number
  blocked_count: number
  degraded: boolean
  latency_ms: number
  filter_expr: string
  refs: { chunk_id: string; content: string; metadata: Record<string, unknown> }[]
}

const identity = ref<'customer' | 'staff'>('customer')
const deptId = ref(2)
const query = ref('年假有几天？')
const loading = ref(false)
const result = ref<Result | null>(null)

async function run(sample?: string) {
  const text = (sample ?? query.value).trim()
  if (!text) {
    ElMessage.warning('请输入问句')
    return
  }
  query.value = text
  loading.value = true
  try {
    const response = await retrievalTest({
      query: text,
      identity: identity.value,
      dept_id: identity.value === 'staff' ? deptId.value : 0,
      top_k: 20,
    })
    if (response.code === 0) {
      result.value = response.data as Result
    } else {
      ElMessage.error(response.message)
    }
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '检索失败')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.page__head {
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
.samples {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.result {
  margin-top: 16px;
}
.stats {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.filter {
  margin: 12px 0;
  font-size: 12px;
  color: #8a95a5;
  word-break: break-all;
}
.ref {
  border-top: 1px dashed #eef2f8;
  padding: 10px 0;
}
.ref__head {
  margin: 0 0 6px;
  font-size: 13px;
  color: #3b6cf5;
}
.ref__body {
  margin: 0;
  font-size: 14px;
  line-height: 1.7;
  color: #3c4257;
  white-space: pre-wrap;
}
</style>
