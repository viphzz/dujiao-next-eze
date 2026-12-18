<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { getActiveTemplate } from '../templates/registry'

interface SupportStatusPayload {
  enabled: boolean
  online: boolean
  online_mode: string
  in_rest_window: boolean
  rest_start_time: string
  rest_end_time: string
  estimated_reply_minutes: number
  max_concurrent_sessions: number
  no_reply_timeout_minutes: number
  active_count: number
  queued_count: number
  will_queue: boolean
  welcome_message: string
}

interface SupportMessageItem {
  id: number
  sender_role: 'visitor' | 'admin' | 'system'
  content: string
  created_at: string
}

interface SupportSessionPayload {
  session_key: string
  visitor_token?: string
  visitor_label: string
  status: 'queued' | 'active' | 'closed' | 'terminated'
  close_reason?: string
  queue_position: number
  estimated_reply_minutes: number
  no_reply_timeout_minutes: number
  messages?: SupportMessageItem[]
}

const STORAGE_KEY = 'dj_support_session_v1'

const { t } = useI18n()
const route = useRoute()

// 手机端底部存在固定条（商品详情购买条 / classic 模板底部导航）时，把客服入口上移，避免与购买按钮重叠
const mobileBottomLift = computed(() => {
  const path = String(route.path || '')
  const onProductDetail = /^\/products\/[^/]+/.test(path)
  const classicBottomNav = getActiveTemplate() === 'classic'
  return onProductDetail || classicBottomNav
})

const drawerOpen = ref(false)
const loadingStatus = ref(false)
const sending = ref(false)
const errorText = ref('')
const draft = ref('')
const messagesBox = ref<HTMLElement | null>(null)

const statusData = ref<SupportStatusPayload | null>(null)
const session = ref<SupportSessionPayload | null>(null)
const visitorToken = ref('')
const messages = ref<SupportMessageItem[]>([])

let pollTimer: ReturnType<typeof setInterval> | null = null

const isSessionOpen = computed(() => {
  const s = session.value?.status
  return s === 'active' || s === 'queued'
})

const saveCredentials = (key: string, token: string) => {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ key, token }))
  } catch {
  }
}

const clearCredentials = () => {
  try {
    sessionStorage.removeItem(STORAGE_KEY)
  } catch {
  }
}

const loadCredentials = (): { key: string; token: string } | null => {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed.key === 'string' && typeof parsed.token === 'string') {
      return { key: parsed.key, token: parsed.token }
    }
    return null
  } catch {
    return null
  }
}

const scrollToBottom = async () => {
  await nextTick()
  if (messagesBox.value) {
    messagesBox.value.scrollTop = messagesBox.value.scrollHeight
  }
}

const stopPolling = () => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

const startPolling = () => {
  stopPolling()
  if (!drawerOpen.value || !session.value || !visitorToken.value || !isSessionOpen.value) {
    return
  }
  pollTimer = setInterval(() => {
    void pollMessages()
  }, 4000)
}

const fetchStatus = async () => {
  loadingStatus.value = true
  try {
    const res = await api.get('/public/support/status', { silentBusinessError: true })
    statusData.value = res.data?.data || null
  } catch {
    statusData.value = null
  } finally {
    loadingStatus.value = false
  }
}

const pollMessages = async () => {
  if (!session.value || !visitorToken.value) return
  try {
    const lastMsg = messages.value[messages.value.length - 1]
    const afterId = lastMsg ? lastMsg.id : 0
    const res = await api.get(`/public/support/sessions/${session.value.session_key}/messages`, {
      params: afterId > 0 ? { after_id: afterId } : undefined,
      headers: { 'X-Support-Token': visitorToken.value },
      silentBusinessError: true,
    })
    const dto = res.data?.data as SupportSessionPayload | undefined
    if (!dto) return
    session.value = { ...dto }
    if (Array.isArray(dto.messages) && dto.messages.length > 0) {
      const existingIds = new Set(messages.value.map((m) => m.id))
      const fresh = dto.messages.filter((m) => !existingIds.has(m.id))
      if (fresh.length > 0) {
        messages.value = [...messages.value, ...fresh]
        await scrollToBottom()
      }
    }
    if (dto.status !== 'active' && dto.status !== 'queued') {
      stopPolling()
    }
  } catch {
    clearCredentials()
    session.value = null
    visitorToken.value = ''
    messages.value = []
    stopPolling()
  }
}

const restoreExistingSession = async () => {
  const saved = loadCredentials()
  if (!saved) return
  try {
    const res = await api.get(`/public/support/sessions/${saved.key}/messages`, {
      headers: { 'X-Support-Token': saved.token },
      silentBusinessError: true,
    })
    const dto = res.data?.data as SupportSessionPayload | undefined
    if (!dto) {
      clearCredentials()
      return
    }
    session.value = dto
    visitorToken.value = saved.token
    messages.value = Array.isArray(dto.messages) ? dto.messages : []
    await scrollToBottom()
    startPolling()
  } catch {
    clearCredentials()
  }
}

const openDrawer = async () => {
  drawerOpen.value = true
  errorText.value = ''
  await fetchStatus()
  if (!session.value) {
    await restoreExistingSession()
  } else {
    startPolling()
  }
}

const closeDrawer = () => {
  drawerOpen.value = false
  stopPolling()
}

const handleSend = async () => {
  const content = draft.value.trim()
  if (!content || sending.value) return
  errorText.value = ''
  sending.value = true
  try {
    if (!session.value || !isSessionOpen.value) {
      const res = await api.post('/public/support/sessions', { message: content }, { silentBusinessError: true })
      const dto = res.data?.data as SupportSessionPayload
      session.value = dto
      visitorToken.value = dto.visitor_token || ''
      messages.value = Array.isArray(dto.messages) ? dto.messages : []
      if (dto.session_key && visitorToken.value) {
        saveCredentials(dto.session_key, visitorToken.value)
      }
      draft.value = ''
      await scrollToBottom()
      startPolling()
      return
    }

    const res = await api.post(
      `/public/support/sessions/${session.value.session_key}/messages`,
      { content },
      {
        headers: { 'X-Support-Token': visitorToken.value },
        silentBusinessError: true,
      }
    )
    const updatedSession = res.data?.data?.session as SupportSessionPayload | undefined
    const msg = res.data?.data?.message as SupportMessageItem | undefined
    if (updatedSession) {
      session.value = { ...updatedSession }
    }
    if (msg) {
      messages.value = [...messages.value, msg]
    }
    draft.value = ''
    await scrollToBottom()
  } catch (err: any) {
    errorText.value = err?.message || 'Failed'
    await fetchStatus()
  } finally {
    sending.value = false
  }
}

const handleRestart = async () => {
  clearCredentials()
  session.value = null
  visitorToken.value = ''
  messages.value = []
  errorText.value = ''
  stopPolling()
  await fetchStatus()
}

const handleCloseSession = async () => {
  if (!session.value || !visitorToken.value) return
  try {
    await api.post(
      `/public/support/sessions/${session.value.session_key}/close`,
      {},
      {
        headers: { 'X-Support-Token': visitorToken.value },
        silentBusinessError: true,
      }
    )
  } catch {
  }
  await handleRestart()
}

const handleKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    void handleSend()
  }
}

const formatTime = (iso: string) => {
  try {
    const d = new Date(iso)
    return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  } catch {
    return ''
  }
}

watch(drawerOpen, (open) => {
  if (!open) {
    stopPolling()
  }
})

onBeforeUnmount(() => {
  stopPolling()
})

// 启动时检查客服总开关是否启用
void fetchStatus()
</script>

<template>
  <div
    v-if="statusData === null || statusData.enabled"
    class="fixed right-5 z-40 transition-[bottom] duration-200"
    :class="mobileBottomLift ? 'bottom-24 lg:bottom-5' : 'bottom-5'"
  >
    <!-- 悬浮触发按钮 -->
    <button
      v-if="!drawerOpen"
      type="button"
      class="inline-flex items-center gap-2 rounded-full border border-neutral-200 bg-neutral-900 px-4 py-2.5 text-sm font-medium text-white shadow-lg transition hover:bg-neutral-800 dark:border-neutral-700 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
      @click="openDrawer"
    >
      <svg class="h-4 w-4 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <path stroke-linecap="round" stroke-linejoin="round" d="M3 18v-6a9 9 0 0 1 18 0v6" />
        <path stroke-linecap="round" stroke-linejoin="round" d="M21 19a2 2 0 0 1-2 2h-1a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2h3zM3 19a2 2 0 0 0 2 2h1a2 2 0 0 0 2-2v-3a2 2 0 0 0-2-2H3z" />
      </svg>
      <span>{{ t('support.buttonLabel') }}</span>
    </button>

    <!-- 客服对话浮窗 -->
    <div
      v-else
      class="flex h-[500px] w-[350px] max-w-[calc(100vw-24px)] flex-col overflow-hidden rounded-2xl border border-neutral-200 bg-white text-neutral-900 shadow-2xl dark:border-neutral-800 dark:bg-neutral-900 dark:text-neutral-100 sm:w-[380px]"
    >
      <!-- 头部 -->
      <div class="flex items-center justify-between border-b border-neutral-200 bg-neutral-50 px-4 py-3 dark:border-neutral-800 dark:bg-neutral-950">
        <div class="flex items-center gap-2">
          <span class="text-sm font-semibold">{{ t('support.title') }}</span>
          <span
            v-if="statusData"
            class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium"
            :class="statusData.online ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300'"
          >
            <span class="h-1.5 w-1.5 rounded-full" :class="statusData.online ? 'bg-emerald-500' : 'bg-amber-500'" />
            {{ statusData.online ? t('support.statusOnlineBadge') : t('support.statusRestingBadge') }}
          </span>
        </div>
        <div class="flex items-center gap-2">
          <button
            v-if="session && isSessionOpen"
            type="button"
            class="rounded px-2 py-1 text-xs text-neutral-500 hover:bg-neutral-200/70 hover:text-neutral-900 dark:text-neutral-400 dark:hover:bg-neutral-800 dark:hover:text-neutral-100"
            @click="handleCloseSession"
          >
            {{ t('support.endChat') }}
          </button>
          <button
            type="button"
            class="rounded-full p-1 text-neutral-500 hover:bg-neutral-200/70 hover:text-neutral-900 dark:text-neutral-400 dark:hover:bg-neutral-800 dark:hover:text-neutral-100"
            aria-label="Close"
            @click="closeDrawer"
          >
            <svg class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>
      </div>

      <!-- 休息时间提示（仅在休息中且当前无未关闭会话时拦截） -->
      <div
        v-if="statusData && !statusData.online && !isSessionOpen"
        class="flex flex-1 flex-col items-center justify-center px-6 text-center"
      >
        <div class="mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-amber-500/10 text-amber-600 dark:text-amber-300">
          <svg class="h-6 w-6" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8">
            <path stroke-linecap="round" stroke-linejoin="round" d="M12 6v6l4 2m6-2a10 10 0 1 1-20 0 10 10 0 0 1 20 0z" />
          </svg>
        </div>
        <p class="text-base font-semibold text-neutral-900 dark:text-neutral-100">
          {{ t('support.restingTitle') }}
        </p>
        <p class="mt-2 whitespace-pre-line text-xs leading-relaxed text-neutral-600 dark:text-neutral-400">
          {{ t('support.restingBody', { start: statusData.rest_start_time, end: statusData.rest_end_time }) }}
        </p>
      </div>

      <!-- 在线聊天主体 -->
      <template v-else>
        <!-- 状态横幅：排队 / 预计回复 / 超时提醒 -->
        <div
          v-if="statusData"
          class="border-b border-neutral-200 bg-neutral-50/70 px-3.5 py-2 text-[11px] text-neutral-600 dark:border-neutral-800 dark:bg-neutral-950/60 dark:text-neutral-400"
        >
          <div v-if="session?.status === 'queued'" class="font-medium text-amber-600 dark:text-amber-300">
            {{ t('support.queueHint', { position: session.queue_position || 1 }) }}
          </div>
          <div v-else class="flex flex-wrap items-center justify-between gap-1">
            <span>{{ t('support.replyEta', { minutes: session?.estimated_reply_minutes || statusData.estimated_reply_minutes }) }}</span>
            <span>{{ t('support.timeoutNotice', { minutes: session?.no_reply_timeout_minutes || statusData.no_reply_timeout_minutes }) }}</span>
          </div>
        </div>

        <!-- 消息区（严格纯文本渲染，禁止 v-html） -->
        <div ref="messagesBox" class="flex-1 space-y-3 overflow-y-auto p-3.5 text-sm">
          <div
            v-if="messages.length === 0 && !loadingStatus"
            class="rounded-xl border border-dashed border-neutral-200 bg-neutral-50/60 p-3 text-xs leading-relaxed text-neutral-500 dark:border-neutral-800 dark:bg-neutral-950/50 dark:text-neutral-400"
          >
            {{ statusData?.welcome_message || t('support.emptyHint', { minutes: statusData?.estimated_reply_minutes || 5 }) }}
          </div>

          <div
            v-for="msg in messages"
            :key="msg.id"
            class="flex flex-col"
            :class="msg.sender_role === 'visitor' ? 'items-end' : msg.sender_role === 'system' ? 'items-center' : 'items-start'"
          >
            <div
              v-if="msg.sender_role === 'system'"
              class="max-w-[90%] rounded-full border border-neutral-200 bg-neutral-100 px-3 py-1 text-center text-[11px] text-neutral-600 dark:border-neutral-800 dark:bg-neutral-800/80 dark:text-neutral-300"
            >
              {{ msg.content }}
            </div>
            <template v-else>
              <span class="mb-1 text-[10px] text-neutral-400">
                {{ msg.sender_role === 'visitor' ? t('support.meTag') : t('support.agentTag') }} · {{ formatTime(msg.created_at) }}
              </span>
              <div
                class="max-w-[82%] whitespace-pre-wrap break-words rounded-2xl px-3.5 py-2 text-xs leading-relaxed"
                :class="msg.sender_role === 'visitor'
                  ? 'bg-neutral-900 text-white dark:bg-neutral-100 dark:text-neutral-900'
                  : 'border border-neutral-200 bg-neutral-100 text-neutral-900 dark:border-neutral-800 dark:bg-neutral-800 dark:text-neutral-100'"
              >
                {{ msg.content }}
              </div>
            </template>
          </div>

          <div v-if="errorText" class="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-600 dark:text-rose-300">
            {{ errorText }}
          </div>
        </div>

        <!-- 底部输入 / 结束重新发起 -->
        <div class="border-t border-neutral-200 p-3 dark:border-neutral-800">
          <div v-if="session && !isSessionOpen" class="flex flex-col items-center gap-2 py-1 text-center">
            <span class="text-xs text-neutral-500 dark:text-neutral-400">
              {{ session.close_reason === 'timeout' ? t('support.sessionTerminated') : t('support.sessionClosed') }}
            </span>
            <button
              type="button"
              class="rounded-full bg-neutral-900 px-4 py-1.5 text-xs font-medium text-white hover:bg-neutral-800 dark:bg-neutral-100 dark:text-neutral-900"
              @click="handleRestart"
            >
              {{ t('support.restartButton') }}
            </button>
          </div>
          <div v-else class="flex items-end gap-2">
            <textarea
              v-model="draft"
              rows="2"
              maxlength="500"
              class="flex-1 resize-none rounded-xl border border-neutral-200 bg-neutral-50 px-3 py-2 text-xs text-neutral-900 placeholder:text-neutral-400 focus:border-neutral-400 focus:outline-none dark:border-neutral-700 dark:bg-neutral-950 dark:text-neutral-100"
              :placeholder="t('support.inputPlaceholder')"
              @keydown="handleKeydown"
            />
            <button
              type="button"
              class="shrink-0 rounded-xl bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 disabled:opacity-50 dark:bg-neutral-100 dark:text-neutral-900 dark:hover:bg-neutral-200"
              :disabled="sending || !draft.trim()"
              @click="handleSend"
            >
              {{ sending ? t('support.sending') : t('support.send') }}
            </button>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>
