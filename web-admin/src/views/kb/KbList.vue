<template>
  <div class="page">
    <header class="page__head">
      <div>
        <h2>{{ title }}</h2>
        <p class="sub">{{ subtitle }}</p>
      </div>
      <el-button type="primary" @click="openCreate">新增条目</el-button>
    </header>

    <el-card shadow="never">
      <div class="toolbar">
        <el-select v-model="statusFilter" placeholder="全部状态" clearable style="width: 160px" @change="load">
          <el-option v-for="item in STATUSES" :key="item" :label="item" :value="item" />
        </el-select>
        <el-input v-model="keyword" placeholder="按标题搜索" clearable style="width: 240px" @change="load" />
      </div>

      <el-table :data="documents" v-loading="loading" empty-text="还没有知识条目，先上传一份制度文档试试">
        <el-table-column prop="title" label="标题" min-width="220" />
        <el-table-column prop="scope" label="可见范围" width="120">
          <template #default="{ row }">
            <el-tag :type="scopeType(row.scope)" size="small">{{ scopeLabel(row.scope) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="chunk_count" label="切片数" width="90" />
        <el-table-column prop="current_version" label="版本" width="80" />
        <el-table-column prop="updated_at" label="更新时间" width="180">
          <template #default="{ row }">{{ formatTime(row.updated_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="submit(row)">向量化</el-button>
            <el-button link type="primary" @click="viewChunks(row)">切片</el-button>
            <el-popconfirm title="删除后将清理向量并置为已失效，确认？" @confirm="remove(row)">
              <template #reference>
                <el-button link type="danger">删除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="createVisible" title="新增知识条目" width="560px">
      <el-form :model="form" label-width="96px">
        <el-form-item label="标题" required>
          <el-input v-model="form.title" maxlength="120" show-word-limit placeholder="例如：员工手册 2026 版" />
        </el-form-item>
        <el-form-item label="可见范围">
          <el-select v-model="form.scope" :disabled="scopeLocked" style="width: 200px">
            <el-option label="公开（public）" value="public" />
            <el-option label="员工（staff）" value="staff" :disabled="scopeLocked" />
            <el-option label="机密（confidential）" value="confidential" :disabled="scopeLocked" />
          </el-select>
          <span v-if="scopeLocked" class="hint">客服库仅支持公开范围</span>
        </el-form-item>
        <el-form-item v-if="form.scope === 'confidential'" label="所属部门">
          <el-select v-model="form.dept_id" style="width: 200px" placeholder="必选">
            <el-option v-for="dept in DEPTS" :key="dept.id" :label="dept.name" :value="dept.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="分类">
          <el-select v-model="form.category_id" style="width: 200px" placeholder="请选择">
            <el-option v-for="item in categories" :key="item.id" :label="item.name" :value="item.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="正文">
          <el-input v-model="form.content" type="textarea" :rows="6" placeholder="支持 Markdown 标题（#）用于标题层级切片" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="create">保存并入队</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="chunkVisible" title="切片预览" size="520px">
      <el-empty v-if="!chunks.length" description="暂无切片，先提交向量化" />
      <div v-for="chunk in chunks" :key="chunk.seq" class="chunk">
        <p class="chunk__head">
          #{{ chunk.seq }}
          <span v-if="chunk.section_path" class="chunk__path">{{ chunk.section_path }}</span>
          <el-tag v-if="chunk.is_image_text" size="small" type="warning">图片识别</el-tag>
        </p>
        <p class="chunk__body">{{ chunk.content }}</p>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'

import {
  createDocument,
  deleteDocument,
  fetchCategories,
  fetchChunks,
  fetchDocuments,
  submitIngest,
  type Category,
  type ChunkItem,
  type KbDocument,
  type KbType,
  type Scope,
} from '@/api/kb'

const props = defineProps<{ kbType: KbType }>()

const STATUSES = ['待处理', '处理中', '已入库', '失败', '已失效']
const DEPTS = [
  { id: 1, name: '信息技术部' },
  { id: 2, name: '人力资源部' },
  { id: 3, name: '财务部' },
  { id: 4, name: '市场部' },
  { id: 5, name: '客服中心' },
]

const titles: Record<string, string> = {
  service: '客服知识库',
  handbook: '员工手册',
  work: '工作资料',
}
const subtitles: Record<string, string> = {
  service: '对外公开内容，检索时仅返回 public 范围（scope 锁定）',
  handbook: '8 个制度分类；机密条目需指定部门',
  work: '报告 / 项目文档 / 会议纪要',
}

const title = computed(() => titles[props.kbType] ?? '知识库')
const subtitle = computed(() => subtitles[props.kbType] ?? '')
const scopeLocked = computed(() => props.kbType === 'service')

const documents = ref<KbDocument[]>([])
const categories = ref<Category[]>([])
const chunks = ref<ChunkItem[]>([])
const loading = ref(false)
const saving = ref(false)
const statusFilter = ref('')
const keyword = ref('')
const createVisible = ref(false)
const chunkVisible = ref(false)

const form = reactive({
  title: '',
  scope: 'public' as Scope,
  dept_id: 0,
  category_id: 0,
  content: '',
})

function scopeLabel(scope: string) {
  return { public: '公开', staff: '员工', confidential: '机密' }[scope] ?? scope
}

function scopeType(scope: string) {
  return scope === 'public' ? 'success' : scope === 'staff' ? 'primary' : 'danger'
}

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

function formatTime(value: string) {
  if (!value) return '-'
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

async function load() {
  loading.value = true
  try {
    const result = await fetchDocuments({
      kb_type: props.kbType,
      status: statusFilter.value,
      keyword: keyword.value,
      page: 1,
      page_size: 50,
    })
    if (result.code === 0) {
      documents.value = result.data.items
    } else {
      ElMessage.error(result.message)
    }
  } finally {
    loading.value = false
  }
}

async function loadCategories() {
  const result = await fetchCategories(props.kbType)
  if (result.code === 0) {
    categories.value = result.data.items
  }
}

function openCreate() {
  form.title = ''
  form.scope = 'public'
  form.dept_id = 0
  form.category_id = categories.value[0]?.id ?? 0
  form.content = ''
  createVisible.value = true
}

async function create() {
  if (!form.title.trim() || !form.content.trim()) {
    ElMessage.warning('标题与正文不能为空')
    return
  }
  saving.value = true
  try {
    const result = await createDocument({
      title: form.title.trim(),
      kb_type: props.kbType,
      scope: scopeLocked.value ? 'public' : form.scope,
      dept_id: form.dept_id,
      category_id: form.category_id,
      content: form.content,
    })
    if (result.code === 0) {
      ElMessage.success('已创建并提交向量化')
      createVisible.value = false
      await load()
    } else {
      ElMessage.error(result.message)
    }
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '创建失败')
  } finally {
    saving.value = false
  }
}

async function submit(row: KbDocument) {
  const result = await submitIngest(row.id)
  if (result.code === 0) {
    ElMessage.success(result.data.deduplicated ? '已有处理中任务' : '已提交向量化')
    await load()
  } else {
    ElMessage.error(result.message)
  }
}

async function viewChunks(row: KbDocument) {
  const result = await fetchChunks(row.id)
  if (result.code === 0) {
    chunks.value = result.data.items
    chunkVisible.value = true
  }
}

async function remove(row: KbDocument) {
  const result = await deleteDocument(row.id)
  if (result.code === 0) {
    ElMessage.success('已删除并清理向量')
    await load()
  } else {
    ElMessage.error(result.message)
  }
}

onMounted(async () => {
  await loadCategories()
  await load()
})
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
  color: #8a95a5;
  font-size: 13px;
}
.toolbar {
  display: flex;
  gap: 12px;
  margin-bottom: 14px;
}
.hint {
  margin-left: 10px;
  color: #9aa6b6;
  font-size: 12px;
}
.chunk {
  border-bottom: 1px dashed #eef2f8;
  padding: 12px 0;
}
.chunk__head {
  margin: 0 0 6px;
  font-size: 13px;
  color: #5c6672;
  display: flex;
  align-items: center;
  gap: 8px;
}
.chunk__path {
  color: #3b6cf5;
}
.chunk__body {
  margin: 0;
  font-size: 14px;
  line-height: 1.7;
  color: #3c4257;
  white-space: pre-wrap;
}
</style>
