import http, { type ApiBody } from '@/utils/http'

export interface AgentQueueItem {
  assign_id: number
  session_id: number
  session_key: string
  customer_name: string
  app_type: string
  title: string
  reason: string
  priority: number
  queued_at: string
  wait_seconds: number
}

export interface AgentMessage {
  id: number
  seq: number
  role: 'user' | 'assistant' | 'agent'
  content: string
  status: string
  created_at: string
}

export async function fetchAgentQueue() {
  const { data } = await http.get<ApiBody<{ items: AgentQueueItem[]; total: number }>>('/agent/queue')
  return data
}

export async function acceptAssign(assignId: number) {
  const { data } = await http.post<ApiBody<{ session_id: number; seat_id: number }>>(
    `/agent/assigns/${assignId}/accept`,
  )
  return data
}

export async function fetchAgentMessages(sessionId: number) {
  const { data } = await http.get<ApiBody<{ items: AgentMessage[]; total: number }>>(
    `/agent/sessions/${sessionId}/messages`,
  )
  return data
}

export async function sendAgentReply(sessionId: number, content: string) {
  const { data } = await http.post<ApiBody<AgentMessage>>(`/agent/sessions/${sessionId}/reply`, { content })
  return data
}

export async function finishRound(sessionId: number, summary: string, resolution: string) {
  const { data } = await http.post<ApiBody<{ status: string }>>(`/agent/sessions/${sessionId}/finish`, {
    summary,
    resolution,
  })
  return data
}

export async function closeSession(sessionId: number, summary: string, resolution: string) {
  const { data } = await http.post<ApiBody<{ status: string }>>(`/agent/sessions/${sessionId}/close`, {
    summary,
    resolution,
  })
  return data
}
