/** SSE 解析（纯函数，可单测）：按空行切帧，半包留在 rest 拼下一次。 */

export type SSEEventType = 'refs' | 'delta' | 'meta' | 'error' | 'done' | 'raw'

export interface SSEEvent {
  type: SSEEventType
  delta?: string
  refs?: RefItem[]
  message?: string
  request_id?: string
  session_id?: string
  degraded?: boolean
  blocked_count?: number
  [key: string]: unknown
}

export interface RefItem {
  chunk_id: string
  doc_id: string
  title: string
  version?: string
  section_path?: string
  content: string
  score?: number
}

export interface ParseResult {
  events: SSEEvent[]
  rest: string
}

export function parseSSE(buffer: string): ParseResult {
  const events: SSEEvent[] = []
  let rest = buffer
  let index = rest.indexOf('\n\n')
  while (index >= 0) {
    const block = rest.slice(0, index)
    rest = rest.slice(index + 2)
    for (const line of block.split('\n')) {
      const trimmed = line.trim()
      if (!trimmed.startsWith('data:')) continue
      const payload = trimmed.slice(5).trim()
      if (!payload) continue
      if (payload === '[DONE]') {
        events.push({ type: 'done' })
        continue
      }
      try {
        const parsed = JSON.parse(payload) as SSEEvent
        events.push({ ...parsed, type: (parsed.type as SSEEventType) || 'raw' })
      } catch {
        events.push({ type: 'raw', delta: payload })
      }
    }
    index = rest.indexOf('\n\n')
  }
  return { events, rest }
}

export interface StreamOptions {
  baseURL?: string
  appType: 'customer' | 'staff'
  question: string
  sessionId?: string
  token?: string | null
  anonId?: string
  signal?: AbortSignal
  /** 制度分类 ID：员工端从分类入口进来时收敛检索范围 */
  categoryId?: number
  onEvent: (event: SSEEvent) => void
}

export function ensureAnonId(): string {
  const key = 'milian_anon_id'
  let value = localStorage.getItem(key)
  if (!value) {
    value = `anon_${Math.random().toString(36).slice(2)}${Date.now().toString(36)}`
    localStorage.setItem(key, value)
  }
  return value
}

/** 消费后端 SSE（fetch + ReadableStream，不用 EventSource：它不支持 POST/Header）。 */
export async function streamChat(options: StreamOptions): Promise<void> {
  const base = options.baseURL || '/api/v1'
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (options.appType === 'staff' && options.token) {
    headers.Authorization = `Bearer ${options.token}`
  }
  if (options.appType === 'customer') {
    headers['X-Anon-Id'] = options.anonId || ensureAnonId()
    headers['X-App-Type'] = 'customer'
  } else {
    headers['X-App-Type'] = 'staff'
  }

  const response = await fetch(`${base}/chat/stream`, {
    method: 'POST',
    headers,
    body: JSON.stringify({
      app_type: options.appType,
      question: options.question,
      session_id: options.sessionId || '',
      category_id: options.categoryId || 0,
    }),
    signal: options.signal,
  })

  if (!response.ok || !response.body) {
    const text = await response.text().catch(() => '')
    throw new Error(text || `请求失败（${response.status}）`)
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8')
  let buffer = ''
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    const { events, rest } = parseSSE(buffer)
    buffer = rest
    for (const event of events) {
      options.onEvent(event)
    }
  }
  if (buffer.trim()) {
    const { events } = parseSSE(`${buffer}\n\n`)
    for (const event of events) {
      options.onEvent(event)
    }
  }
}
