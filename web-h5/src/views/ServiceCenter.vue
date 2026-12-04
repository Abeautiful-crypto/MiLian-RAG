<template>
  <div class="h5-page service">
    <header class="h5-header">
      <div>
        <div class="h5-header__title">客服中心</div>
        <div class="h5-header__sub">{{ store.displayName }} · 人工坐席</div>
      </div>
      <div class="header-actions">
        <button class="link-btn" @click="goStaff">员工手册</button>
        <button class="link-btn" @click="onLogout">登出</button>
      </div>
    </header>

    <div v-if="notice" class="toast" role="status">{{ notice }}</div>

    <div class="h5-body service__body">
      <section class="panel">
        <div class="panel__head">
          <span>待接入队列</span>
          <span class="badge">{{ queue.length }}</span>
        </div>
        <p v-if="!queue.length" class="empty">暂无排队，机器人能答的都不会到这里</p>
        <div
          v-for="item in sortedQueue"
          :key="item.assign_id"
          class="queue-item"
          :class="{ active: activeSession === item.session_id }"
        >
          <div class="queue-item__row">
            <strong>{{ item.customer_name }}</strong>
            <span class="tag" :class="`tag--${priorityLabel(item.priority).level}`">
              {{ priorityLabel(item.priority).text }}
            </span>
          </div>
          <p class="queue-item__title">{{ item.title || '（未填写问题）' }}</p>
          <p class="queue-item__meta">
            等待 {{ formatWait(item.wait_seconds) }} · {{ reasonText(item.reason) }}
          </p>
          <button class="btn btn--primary" :disabled="accepting === item.assign_id" @click="accept(item)">
            {{ accepting === item.assign_id ? '接入中…' : '接入' }}
          </button>
        </div>
      </section>

      <section v-if="activeSession" class="panel">
        <div class="panel__head">
          <span>会话 #{{ activeSession }} · {{ activeName }}</span>
          <button class="btn btn--ghost" @click="resetActive">收起</button>
        </div>

        <div ref="scrollRef" class="chat">
          <div v-for="message in messages" :key="message.id" class="msg" :class="`msg--${message.role}`">
            <span class="msg__who">{{ whoLabel(message.role) }}</span>
            <span class="msg__bubble">{{ message.content }}</span>
          </div>
          <p v-if="!messages.length" class="empty">还没有消息</p>
        </div>

        <div class="composer">
          <textarea v-model="replyText" rows="2" placeholder="回复用户…" @keydown.enter.exact.prevent="onReply" />
          <button class="btn btn--primary" :disabled="!replyText.trim() || sending" @click="onReply">
            {{ sending ? '发送中…' : '发送' }}
          </button>
        </div>

        <div class="finish">
          <input v-model="summary" placeholder="会话小结（结束必填）" />
          <button class="btn btn--primary" :disabled="!canFinish(summary)" @click="onFinish">结束当轮</button>
          <button class="btn btn--ghost" @click="onClose">关闭会话</button>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import {
  acceptAssign, closeSession, fetchAgentMessages, fetchAgentQueue, finishRound, sendAgentReply,
  type AgentMessage, type AgentQueueItem,
} from '@/api/agent'
import { useStaffAuthStore } from '@/stores/staffAuth'
import {
  AGENT_REFRESH_MS, NOTICE_TOAST_MS, canFinish, canUseAgentConsole,
  formatWait, priorityLabel, reasonText, sortQueue,
} from '@/utils/service'

const store = useStaffAuthStore()
const router = useRouter()
const queue = ref<AgentQueueItem[]>([])
const messages = ref<AgentMessage[]>([])
const activeSession = ref(0)
const activeName = ref('')
const replyText = ref('')
const summary = ref('')
const sending = ref(false)
const accepting = ref(0)
const notice = ref('')
const scrollRef = ref<HTMLElement | null>(null)

const sortedQueue = computed(() => sortQueue(queue.value))

let queueTimer: number | null = null
let messageTimer: number | null = null
let noticeTimer: number | null = null

// 操作反馈只做短时轻提示，2.6s 自动消失，不占用布局空间
watch(notice, (value) => {
  if (!value) return
  if (noticeTimer) window.clearTimeout(noticeTimer)
  noticeTimer = window.setTimeout(() => {
    notice.value = ''
  }, NOTICE_TOAST_MS)
})

function whoLabel(role: string) {
  if (role === 'user') return '客户'
  if (role === 'agent') return '我'
  return '机器人'
}

async function loadQueue() {
  try {
    const result = await fetchAgentQueue()
    if (result.code === 0) queue.value = result.data.items
  } catch {
    // 轮询失败静默
  }
}

async function loadMessages() {
  if (!activeSession.value) return
  try {
    const result = await fetchAgentMessages(activeSession.value)
    if (result.code === 0) {
      messages.value = result.data.items
      await nextTick()
      if (scrollRef.value) scrollRef.value.scrollTop = scrollRef.value.scrollHeight
    }
  } catch {
    // 忽略
  }
}

async function accept(item: AgentQueueItem) {
  accepting.value = item.assign_id
  try {
    const result = await acceptAssign(item.assign_id)
    if (result.code !== 0) {
      notice.value = result.message
      return
    }
    activeSession.value = item.session_id
    activeName.value = item.customer_name
    summary.value = ''
    replyText.value = ''
    await loadQueue()
    await loadMessages()
  } catch (err) {
    notice.value = err instanceof Error ? err.message : '接入失败'
  } finally {
    accepting.value = 0
  }
}

async function onReply() {
  const content = replyText.value.trim()
  if (!content || !activeSession.value) return
  sending.value = true
  try {
    const result = await sendAgentReply(activeSession.value, content)
    if (result.code === 0) {
      replyText.value = ''
      await loadMessages()
    } else {
      notice.value = result.message
    }
  } catch (err) {
    notice.value = err instanceof Error ? err.message : '发送失败'
  } finally {
    sending.value = false
  }
}

async function onFinish() {
  if (!canFinish(summary.value)) return
  try {
    const result = await finishRound(activeSession.value, summary.value.trim())
    if (result.code === 0) {
      notice.value = '已结束当轮，用户再问仍先由机器人作答'
      resetActive()
    } else {
      notice.value = result.message
    }
  } catch (err) {
    notice.value = err instanceof Error ? err.message : '操作失败'
  }
}

async function onClose() {
  try {
    const result = await closeSession(activeSession.value, summary.value.trim())
    if (result.code === 0) {
      notice.value = '会话已关闭'
      resetActive()
    } else {
      notice.value = result.message
    }
  } catch (err) {
    notice.value = err instanceof Error ? err.message : '操作失败'
  }
}

function resetActive() {
  activeSession.value = 0
  activeName.value = ''
  messages.value = []
  summary.value = ''
  void loadQueue()
}

function goStaff() {
  void router.push('/staff')
}

async function onLogout() {
  store.logout()
  await router.replace({ name: 'service-login' })
}

onMounted(async () => {
  const user = store.user
  if (!user || !canUseAgentConsole(user.role, user.dept_id)) {
    await router.replace({ name: 'service-login' })
    return
  }
  await loadQueue()
  queueTimer = window.setInterval(loadQueue, AGENT_REFRESH_MS)
  messageTimer = window.setInterval(loadMessages, AGENT_REFRESH_MS)
})

onBeforeUnmount(() => {
  if (queueTimer) window.clearInterval(queueTimer)
  if (messageTimer) window.clearInterval(messageTimer)
  if (noticeTimer) window.clearTimeout(noticeTimer)
})
</script>

<style scoped>
.service__body {
  padding: 12px 14px 24px;
  display: grid;
  gap: 14px;
  align-content: start;
}
.toast {
  position: fixed;
  top: 70px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 30;
  max-width: 86vw;
  padding: 8px 16px;
  border-radius: 999px;
  background: rgba(38, 48, 65, .92);
  color: #fff;
  font-size: 12.5px;
  line-height: 1.4;
  text-align: center;
  box-shadow: 0 6px 20px rgba(24, 38, 66, .18);
  pointer-events: none;
}
.header-actions {
  display: flex;
  gap: 12px;
}
.link-btn {
  background: transparent;
  border: none;
  color: #fff;
  font-size: 13px;
  padding: 0;
}
.panel {
  background: #fff;
  border: 1px solid #eef2f8;
  border-radius: 12px;
  padding: 12px;
}
.panel__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 14px;
  font-weight: 600;
  color: #263041;
  margin-bottom: 10px;
}
.badge {
  background: #eef3ff;
  color: #3b6cf5;
  border-radius: 10px;
  padding: 1px 8px;
  font-size: 12px;
}
.empty {
  color: #9aa6b6;
  font-size: 12px;
  text-align: center;
  padding: 14px 0;
  margin: 0;
}
.queue-item {
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 10px;
  margin-bottom: 8px;
}
.queue-item.active {
  border-color: #cfdcf8;
  background: #f7faff;
}
.queue-item__row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 13px;
  color: #263041;
}
.queue-item__title {
  margin: 5px 0 3px;
  font-size: 12.5px;
  color: #3c4257;
}
.queue-item__meta {
  margin: 0 0 8px;
  font-size: 11px;
  color: #9aa6b6;
}
.tag {
  font-size: 11px;
  border-radius: 6px;
  padding: 1px 7px;
}
.tag--high { background: #fdeaea; color: #d04545; }
.tag--mid { background: #fff4e0; color: #b87a1b; }
.tag--low { background: #eef3ff; color: #3b6cf5; }
.btn {
  border: none;
  border-radius: 9px;
  padding: 7px 14px;
  font-size: 13px;
}
.btn--primary { background: #3b6cf5; color: #fff; }
.btn--primary:disabled { opacity: .5; }
.btn--ghost { background: #f2f5fa; color: #5c6672; }
.chat {
  max-height: 300px;
  min-height: 120px;
  overflow: auto;
  background: #f9fbff;
  border-radius: 10px;
  padding: 12px;
}
.msg {
  display: flex;
  gap: 8px;
  margin-bottom: 10px;
  align-items: flex-start;
}
.msg--user { flex-direction: row-reverse; }
.msg__who { font-size: 11px; color: #9aa6b6; flex: none; width: 46px; text-align: right; padding-top: 3px; }
.msg--user .msg__who { text-align: left; }
.msg__bubble {
  max-width: 78%;
  background: #fff;
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 8px 10px;
  font-size: 13px;
  line-height: 1.6;
  color: #3c4257;
  white-space: pre-wrap;
}
.msg--user .msg__bubble { background: #3b6cf5; color: #fff; border-color: transparent; }
.msg--agent .msg__bubble { background: #eef3ff; border-color: #cfdcf8; color: #2b4a86; }
.composer {
  display: flex;
  gap: 8px;
  margin-top: 10px;
  align-items: flex-end;
}
.composer textarea {
  flex: 1;
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 8px;
  font-size: 13px;
  resize: none;
  font-family: inherit;
}
.finish {
  display: flex;
  gap: 8px;
  margin-top: 10px;
  flex-wrap: wrap;
}
.finish input {
  flex: 1;
  min-width: 140px;
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 8px;
  font-size: 13px;
}
</style>
