<template>
  <div class="console">
    <header class="console__head">
      <div>
        <h2>客服工作台</h2>
        <p class="sub">待接入 {{ queue.length }} 个 · 每 3s 刷新 · 结束后用户再问仍先由机器人作答</p>
      </div>
      <el-button @click="loadQueue">刷新队列</el-button>
    </header>

    <div class="console__body">
      <aside class="queue">
        <p class="queue__title">待接入</p>
        <el-empty v-if="!queue.length" description="暂无排队，机器人能答的都不会到这里" :image-size="60" />
        <div
          v-for="item in sortedQueue"
          :key="item.assign_id"
          class="queue__item"
          :class="{ active: activeSession === item.session_id }"
        >
          <div class="queue__row">
            <span class="queue__name">{{ item.customer_name }}</span>
            <el-tag :type="priorityLabel(item.priority).type" size="small">
              {{ priorityLabel(item.priority).text }}
            </el-tag>
          </div>
          <p class="queue__title-text">{{ item.title || '（未填写问题）' }}</p>
          <p class="queue__meta">
            等待 {{ formatWait(item.wait_seconds) }} · {{ reasonText(item.reason) }}
          </p>
          <el-button size="small" type="primary" :loading="accepting === item.assign_id" @click="accept(item)">
            接入
          </el-button>
        </div>
      </aside>

      <main class="chat">
        <el-empty v-if="!activeSession" description="从左侧挑一个会话接入" />
        <template v-else>
          <div class="chat__head">
            <div>
              <strong>会话 #{{ activeSession }}</strong>
              <span class="chat__meta">客户 {{ activeName }}</span>
            </div>
            <div class="chat__actions">
              <el-input v-model="summary" placeholder="会话小结（结束必填）" size="small" style="width: 260px" />
              <el-button size="small" type="primary" :disabled="!canFinish(summary)" @click="onFinish">
                结束当轮
              </el-button>
              <el-popconfirm title="关闭会话后用户需重新发起，确认？" @confirm="onClose">
                <template #reference>
                  <el-button size="small">关闭会话</el-button>
                </template>
              </el-popconfirm>
            </div>
          </div>

          <div ref="scrollRef" class="chat__body">
            <div v-for="message in messages" :key="message.id" class="msg" :class="`msg--${message.role}`">
              <span class="msg__who">{{ whoLabel(message.role) }}</span>
              <div class="msg__bubble">{{ message.content }}</div>
            </div>
            <p v-if="!messages.length" class="muted">还没有消息</p>
          </div>

          <div class="chat__composer">
            <el-input
              v-model="replyText"
              type="textarea"
              :rows="2"
              placeholder="回复用户（Enter 发送）"
              @keydown.enter.exact.prevent="onReply"
            />
            <el-button type="primary" :loading="sending" :disabled="!replyText.trim()" @click="onReply">
              发送
            </el-button>
          </div>
        </template>
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'

import {
  acceptAssign,
  closeSession,
  fetchAgentMessages,
  fetchAgentQueue,
  finishRound,
  sendAgentReply,
  type AgentMessage,
  type AgentQueueItem,
} from '@/api/agent'
import { AGENT_REFRESH_MS, canFinish, formatWait, priorityLabel, sortQueue } from '@/utils/agent'

const queue = ref<AgentQueueItem[]>([])
const messages = ref<AgentMessage[]>([])
const activeSession = ref(0)
const activeName = ref('')
const replyText = ref('')
const summary = ref('')
const sending = ref(false)
const accepting = ref(0)
const scrollRef = ref<HTMLElement | null>(null)

const sortedQueue = computed(() => sortQueue(queue.value))

let queueTimer: number | null = null
let messageTimer: number | null = null

function reasonText(reason: string) {
  if (reason === 'user_request') return '用户主动转人工'
  if (reason === 'timeout') return '排队超时升级'
  return '机器人未命中'
}

function whoLabel(role: string) {
  if (role === 'user') return '客户'
  if (role === 'agent') return '我（人工）'
  return '机器人'
}

async function loadQueue() {
  try {
    const result = await fetchAgentQueue()
    if (result.code === 0) {
      queue.value = result.data.items
    }
  } catch {
    // 轮询失败静默，下一轮重试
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
    // 404/403 时不报错，避免轮询刷屏
  }
}

async function accept(item: AgentQueueItem) {
  accepting.value = item.assign_id
  try {
    const result = await acceptAssign(item.assign_id)
    if (result.code !== 0) {
      ElMessage.error(result.message)
      return
    }
    activeSession.value = item.session_id
    activeName.value = item.customer_name
    summary.value = ''
    replyText.value = ''
    await loadQueue()
    await loadMessages()
    ElMessage.success(`已接入 ${item.customer_name}`)
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '接入失败')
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
      ElMessage.error(result.message)
    }
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '发送失败')
  } finally {
    sending.value = false
  }
}

async function onFinish() {
  if (!canFinish(summary.value)) {
    ElMessage.warning('请先填写会话小结')
    return
  }
  try {
    const result = await finishRound(activeSession.value, summary.value.trim(), 'resolved')
    if (result.code === 0) {
      ElMessage.success('已结束当轮，用户再问仍先由机器人作答')
      resetActive()
    } else {
      ElMessage.error(result.message)
    }
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '操作失败')
  }
}

async function onClose() {
  try {
    const result = await closeSession(activeSession.value, summary.value.trim(), 'resolved')
    if (result.code === 0) {
      ElMessage.success('会话已关闭')
      resetActive()
    } else {
      ElMessage.error(result.message)
    }
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '操作失败')
  }
}

function resetActive() {
  activeSession.value = 0
  activeName.value = ''
  messages.value = []
  summary.value = ''
  void loadQueue()
}

onMounted(async () => {
  await loadQueue()
  queueTimer = window.setInterval(loadQueue, AGENT_REFRESH_MS)
  messageTimer = window.setInterval(loadMessages, AGENT_REFRESH_MS)
})

onBeforeUnmount(() => {
  if (queueTimer) window.clearInterval(queueTimer)
  if (messageTimer) window.clearInterval(messageTimer)
})
</script>

<style scoped>
.console__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 14px;
}
.console__head h2 {
  margin: 0;
  font-size: 18px;
  color: #263041;
}
.sub {
  margin: 6px 0 0;
  font-size: 13px;
  color: #8a95a5;
}
.console__body {
  display: grid;
  grid-template-columns: 320px minmax(0, 1fr);
  gap: 14px;
  height: calc(100vh - 190px);
}
.queue {
  background: #fff;
  border: 1px solid #eef2f8;
  border-radius: 12px;
  padding: 12px;
  overflow: auto;
}
.queue__title {
  margin: 0 0 10px;
  font-size: 12px;
  color: #8a95a5;
}
.queue__item {
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 10px 12px;
  margin-bottom: 10px;
}
.queue__item.active {
  border-color: #cfdcf8;
  background: #f7faff;
}
.queue__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.queue__name {
  font-size: 13px;
  font-weight: 600;
  color: #263041;
}
.queue__title-text {
  margin: 6px 0 4px;
  font-size: 12.5px;
  color: #3c4257;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.queue__meta {
  margin: 0 0 8px;
  font-size: 11px;
  color: #9aa6b6;
}
.chat {
  background: #fff;
  border: 1px solid #eef2f8;
  border-radius: 12px;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.chat__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 16px;
  border-bottom: 1px solid #eef2f8;
}
.chat__meta {
  margin-left: 10px;
  font-size: 12px;
  color: #8a95a5;
}
.chat__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.chat__body {
  flex: 1;
  overflow: auto;
  padding: 16px;
  background: #f9fbff;
}
.msg {
  margin-bottom: 12px;
  display: flex;
  gap: 8px;
  align-items: flex-start;
}
.msg--user {
  flex-direction: row-reverse;
}
.msg__who {
  font-size: 11px;
  color: #9aa6b6;
  flex: none;
  width: 56px;
  text-align: right;
  padding-top: 4px;
}
.msg--user .msg__who {
  text-align: left;
}
.msg__bubble {
  max-width: 70%;
  background: #fff;
  border: 1px solid #eef2f8;
  border-radius: 10px;
  padding: 9px 12px;
  font-size: 13.5px;
  line-height: 1.7;
  color: #3c4257;
  white-space: pre-wrap;
}
.msg--user .msg__bubble {
  background: #3b6cf5;
  color: #fff;
  border-color: transparent;
}
.msg--agent .msg__bubble {
  background: #eef3ff;
  border-color: #cfdcf8;
  color: #2b4a86;
}
.chat__composer {
  display: flex;
  gap: 10px;
  padding: 12px 16px;
  border-top: 1px solid #eef2f8;
  align-items: flex-end;
}
.chat__composer :deep(.el-textarea) {
  flex: 1;
}
.muted {
  color: #b7c0cd;
  font-size: 12px;
}
</style>
