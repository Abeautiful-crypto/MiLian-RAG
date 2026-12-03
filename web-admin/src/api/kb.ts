import http, { type ApiBody } from '@/utils/http'

export type KbType = 'service' | 'handbook' | 'work'
export type Scope = 'public' | 'staff' | 'confidential'
export type DocStatus = '待处理' | '处理中' | '已入库' | '失败' | '已失效'

export interface KbDocument {
  id: number
  kb_type: KbType
  title: string
  category_id: number
  scope: Scope
  dept_id: number
  status: DocStatus
  current_version: string
  chunk_count: number
  updated_at: string
}

export interface Category {
  id: number
  kb_type: KbType
  name: string
}

export interface ChunkItem {
  seq: number
  content: string
  section_path: string
  token_count: number
  is_image_text: boolean
}

export interface TaskItem {
  id: number
  doc_id: number
  doc_version: string
  status: DocStatus
  progress: number
  strategy: string
  error_msg: string
  retry_count: number
  updated_at: string
}

export async function fetchDocuments(params: {
  kb_type: KbType
  page?: number
  page_size?: number
  status?: string
  keyword?: string
  category_id?: number
}) {
  const { data } = await http.get<ApiBody<{ items: KbDocument[]; total: number }>>('/kb/documents', { params })
  return data
}

export async function createDocument(payload: {
  title: string
  kb_type: KbType
  scope: Scope
  dept_id?: number
  category_id?: number
  content: string
  strategy?: string
}) {
  const { data } = await http.post<ApiBody<{ id: number; status: string; task_id?: number }>>('/kb/documents', payload)
  return data
}

export async function createDocumentWithFile(payload: {
  title: string
  kb_type: KbType
  scope: Scope
  dept_id?: number
  category_id?: number
  strategy?: string
  file: File
}) {
  const form = new FormData()
  form.append('title', payload.title)
  form.append('kb_type', payload.kb_type)
  form.append('scope', payload.scope)
  if (payload.dept_id) form.append('dept_id', String(payload.dept_id))
  if (payload.category_id) form.append('category_id', String(payload.category_id))
  form.append('strategy', payload.strategy || 'recursive')
  // 后端 multipart 字段名固定为 file
  form.append('file', payload.file)
  const { data } = await http.post<ApiBody<{ id: number; status: string; task_id?: number }>>(
    '/kb/documents',
    form,
  )
  return data
}

export async function deleteDocument(id: number) {
  const { data } = await http.delete<ApiBody<{ ok: boolean }>>(`/kb/documents/${id}`)
  return data
}

export async function submitIngest(id: number, strategy = 'recursive') {
  const { data } = await http.post<ApiBody<{ task_id: number; status: string; deduplicated: boolean }>>(
    `/kb/documents/${id}/ingest`,
    { strategy },
  )
  return data
}

export async function fetchChunks(id: number) {
  const { data } = await http.get<ApiBody<{ items: ChunkItem[]; total: number }>>(`/kb/documents/${id}/chunks`)
  return data
}

export async function fetchCategories(kbType: KbType) {
  const { data } = await http.get<ApiBody<{ items: Category[] }>>('/kb/categories', { params: { kb_type: kbType } })
  return data
}

export async function fetchTasks(params: { page?: number; page_size?: number; status?: string; doc_id?: number }) {
  const { data } = await http.get<ApiBody<{ items: TaskItem[]; total: number }>>('/tasks', { params })
  return data
}

export async function fetchTask(id: number) {
  const { data } = await http.get<ApiBody<TaskItem>>(`/tasks/${id}`)
  return data
}

export async function retryTask(id: number) {
  const { data } = await http.post<ApiBody<{ task_id: number; status: string }>>(`/tasks/${id}/retry`)
  return data
}

export interface AdminStats {
  document_count: number
  chunk_count: number
  running_tasks: number
  failed_tasks: number
  search_today: number
  blocked_today: number
  by_kb_type: { kb_type: string; count: number }[]
}

export async function fetchStats() {
  const { data } = await http.get<ApiBody<AdminStats>>('/admin/stats')
  return data
}

export async function retrievalTest(payload: {
  query: string
  identity: 'customer' | 'staff'
  dept_id?: number
  top_k?: number
}) {
  const { data } = await http.post<ApiBody<{
    identity: string
    filter_expr: string
    recall_count: number
    rerank_count: number
    blocked_count: number
    blocked_ids: string[]
    degraded: boolean
    latency_ms: number
    refs: { chunk_id: string; doc_id: string; content: string; score: number; metadata: Record<string, unknown> }[]
  }>>('/admin/retrieval-test', payload)
  return data
}

export async function fetchAuditLogs(params: { page?: number; page_size?: number; action?: string }) {
  const { data } = await http.get<ApiBody<{ items: Record<string, unknown>[]; total: number }>>(
    '/admin/audit-logs',
    { params },
  )
  return data
}
