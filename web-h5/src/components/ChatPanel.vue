<template>
  <div class="h5-page">
    <header class="h5-header">
      <div>
        <div class="h5-header__title">{{ title }}</div>
        <div class="h5-header__sub">{{ subtitle }}</div>
      </div>
      <slot name="action" />
    </header>

    <div ref="scrollRef" class="h5-body">
      <div v-if="showWelcome" class="welcome">
        <h2>你好，我是米连智能助手</h2>
        <p>只依据企业知识库回答，答案可溯源；未检索到会直接告诉你。</p>
        <p v-if="categoryName" class="welcome__scope">当前分类：{{ categoryName }}（检索已收敛到该分类）</p>
      </div>

      <div v-for="(message, index) in messages" :key="index" class="bubble" :class="`bubble--${message.role}`">
        <div class="bubble__content" :class="{ 'bubble__content--agent': message.agent }">
          <div v-if="message.agent" class="agent-tag">人工客服</div>
          <span>{{ message.content || (message.status === 'streaming' ? '正在检索…' : '') }}</span>
          <div v-if="message.refs.length" class="refs">
            <div class="refs__title">参考来源（{{ message.refs.length }} 条）· 本回答基于 {{ message.refs.length }} 条资料</div>
            <div
              v-for="(ref, refIndex) in message.refs"
              :key="ref.chunk_id"
              class="ref-item"
              @click="toggleRef(ref.chunk_id)"
            >
              [{{ refIndex + 1 }}] 《{{ ref.title }}》<span v-if="ref.section_path"> · {{ ref.section_path }}</span>
              <span v-if="expandedRef === ref.chunk_id" class="ref-item__meta">{{ ref.content }}</span>
            </div>
          </div>
        </div>
      </div>

      <div v-if="notice" class="notice" :class="`notice--${noticeType}`">{{ notice }}</div>

      <div v-if="showWelcome && suggestions.length" class="suggestions">
        <button v-for="item in suggestions" :key="item" class="suggestion" @click="send(item)">{{ item }}</button>
      </div>
    </div>

    <footer class="h5-footer">
      <div class="chat-input">
        <textarea
          v-model="input"
          rows="1"
          :disabled="streaming"
          :placeholder="placeholder"
          @keydown.enter.exact.prevent="send()"
        />
        <button v-if="!streaming" class="send-btn" :disabled="!input.trim()" @click="send()">发送</button>
        <button v-else class="send-btn" @click="stop">停止</button>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref } from 'vue'

import { getToken } from '@/stores/staffAuth'
import { AGENT_POLL_INTERVAL_MS, pickNewAgentMessages, shouldPollAgent } from '@/utils/handoff'
import http, { type ApiBody } from '@/utils/http'
import { streamChat, type RefItem } from '@/utils/sse'

interface Message {
  role: 'user' | 'assistant'
  content: string
  refs: RefItem[]
  status: 'streaming' | 'done' | 'interrupted' | 'failed'
  /** true 表示这条是人工坐席说的（视觉上与机器人区分） */
  agent?: boolean
}

const props = withDefaults(
  defineProps<{
    appType: 'customer' | 'staff'
    suggestions?: string[]
    title?: string
    subtitle?: string
    categoryId?: number
    categoryName?: string
  }>(),
  {
    suggestions: () => [],
    title: '米连智能客服',
    subtitle: '答案仅依据公开知识库',
    categoryId: 0,
    categoryName: '',
  },
)

const messages = ref<Message[]>([])
const input = ref('')
const streaming = ref(false)
const notice = ref('')
const noticeType = ref<'info' | 'warn' | 'error'>('info')
const expandedRef = ref('')
const scrollRef = ref<HTMLElement | null>(null)
let sessionId = ''
let controller: AbortController | null = null
let pollTimer: number | null = null
const seenAgentIds = new Set<number>()

/** 排队/人工期间轮询坐席消息（复用 /chat/sessions/:id/messages，不新增长连接） */
function startAgentPoll(sessionKey: string) {
  if (pollTimer || !sessionKey) return
  pollTimer = window.setInterval(async () => {
    try {
      const { data } = await http.get<ApiBody<{ items: { id: number; role: string; content: string }[] }>>(
        `/chat/sessions/${sessionKey}/messages`,
      )
      if (data.code !== 0) return
      for (const item of pickNewAgentMessages(data.data.items, seenAgentIds)) {
        messages.value.push({ role: 'assistant', content: item.content, refs: [], status: 'done', agent: true })
      }
      scrollToBottom()
    } catch {
      // 轮询失败不打扰用户，下一轮继续
    }
  }, AGENT_POLL_INTERVAL_MS)
}

function stopAgentPoll() {
  if (pollTimer) {
    window.clearInterval(pollTimer)
    pollTimer = null
  }
}

onBeforeUnmount(() => {
  stopAgentPoll()
  controller?.abort()
})

const showWelcome = computed(() => messages.value.length === 0)
const placeholder = computed(() =>
  props.appType === 'staff' ? '问制度、流程、工作资料…' : '请输入您的问题…',
)

function scrollToBottom() {
  void nextTick(() => {
    if (scrollRef.value) {
      scrollRef.value.scrollTop = scrollRef.value.scrollHeight
    }
  })
}

function toggleRef(chunkId: string) {
  expandedRef.value = expandedRef.value === chunkId ? '' : chunkId
}

function stop() {
  controller?.abort()
}

async function send(text?: string) {
  const question = (text ?? input.value).trim()
  if (!question || streaming.value) return
  input.value = ''
  notice.value = ''
  messages.value.push({ role: 'user', content: question, refs: [], status: 'done' })
  const assistant = reactive<Message>({ role: 'assistant', content: '', refs: [], status: 'streaming' })
  messages.value.push(assistant)
  streaming.value = true
  scrollToBottom()

  const slowTimer = window.setTimeout(() => {
    if (!assistant.content) {
      notice.value = '正在检索知识库…'
      noticeType.value = 'info'
    }
  }, 3000)

  controller = new AbortController()
  let blockedCount = 0
  let blockedTopScore = 0
  let handedOff = false
  try {
    await streamChat({
      appType: props.appType,
      question,
      sessionId,
      token: getToken(),
      signal: controller.signal,
      categoryId: props.categoryId,
      onEvent(event) {
        if (event.type === 'refs') {
          assistant.refs = event.refs || []
          sessionId = (event.session_id as string) || sessionId
          blockedCount = Number(event.blocked_count || 0)
          blockedTopScore = Number((event.blocked_top_score as number) || 0)
          if (event.handoff) {
            handedOff = true
          }
          const status = String(event.session_status || '')
          if (shouldPollAgent(status)) {
            startAgentPoll(sessionId)
          } else if (status === 'bot' || status === 'closed') {
            stopAgentPoll()
          }
        } else if (event.type === 'handoff') {
          handedOff = true
          startAgentPoll(sessionId)
        } else if (event.type === 'delta') {
          assistant.content += event.delta || ''
          notice.value = ''
          scrollToBottom()
        } else if (event.type === 'meta') {
          if (event.degraded) {
            notice.value = '检索服务降级，回答可能不完整'
            noticeType.value = 'warn'
          }
        } else if (event.type === 'error') {
          notice.value = `服务暂时不可用，请稍后重试（${event.request_id || '-'}）`
          noticeType.value = 'error'
          assistant.status = 'failed'
        } else if (event.type === 'done') {
          assistant.status = 'done'
        }
      },
    })
    if (assistant.status === 'streaming') {
      assistant.status = 'done'
    }
    // 三态文案：已转人工 / 无权 / 未命中（互斥，避免同一轮出现矛盾提示）
    if (handedOff) {
      notice.value = ''
    } else if (!assistant.refs.length && blockedCount > 0 && blockedTopScore >= 0.3) {
      notice.value = `检索到 ${blockedCount} 条仅限内部查阅的内容，当前身份不可见`
      noticeType.value = 'warn'
    } else if (!assistant.refs.length && assistant.status === 'done') {
      notice.value = '知识库里暂时没有这方面的内容，建议换个问法'
      noticeType.value = 'info'
    }
  } catch (error) {
    if (controller.signal.aborted) {
      assistant.status = 'interrupted'
      notice.value = '已停止生成，以上为已输出内容'
      noticeType.value = 'info'
    } else {
      const message = error instanceof Error ? error.message : ''
      assistant.status = 'failed'
      if (message.includes('401') || message.includes('登录')) {
        notice.value = '登录已过期，请重新登录'
        noticeType.value = 'warn'
        window.setTimeout(() => {
          window.location.href = `${import.meta.env.BASE_URL}login`
        }, 1200)
      } else {
        notice.value = '服务暂时不可用，请稍后重试'
        noticeType.value = 'error'
      }
    }
  } finally {
    window.clearTimeout(slowTimer)
    streaming.value = false
    scrollToBottom()
  }
}
</script>
