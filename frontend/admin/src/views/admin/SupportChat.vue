<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Headphones, RefreshCw, Send, Settings2, CheckCircle2, XCircle } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Dialog, DialogScrollContent, DialogHeader, DialogTitle, DialogFooter } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { formatDate } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'

interface SupportSessionItem {
  id: number
  session_key: string
  visitor_label: string
  status: 'queued' | 'active' | 'closed' | 'terminated'
  close_reason?: string
  unread_for_admin: number
  message_count: number
  last_visitor_msg_at?: string
  last_admin_msg_at?: string
  created_at: string
  updated_at: string
}

interface SupportMessageItem {
  id: number
  session_id: number
  sender_role: 'visitor' | 'admin' | 'system'
  content: string
  created_at: string
}

interface SupportConfigState {
  enabled: boolean
  online_mode: 'schedule' | 'force_online' | 'force_offline'
  rest_start_time: string
  rest_end_time: string
  estimated_reply_minutes: number
  max_concurrent_sessions: number
  no_reply_timeout_minutes: number
  welcome_message: string
}

interface SupportRuntimeStatus {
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
}

const { t } = useI18n()

const loadingSessions = ref(false)
const savingConfig = ref(false)
const sendingReply = ref(false)
const configDialogOpen = ref(false)
const statusFilter = ref('__all__')
const searchKeyword = ref('')
const sessions = ref<SupportSessionItem[]>([])
const selectedSession = ref<SupportSessionItem | null>(null)
const messages = ref<SupportMessageItem[]>([])
const replyContent = ref('')
const messagesContainer = ref<HTMLElement | null>(null)

const runtimeStatus = ref<SupportRuntimeStatus>({
  enabled: true,
  online: true,
  online_mode: 'schedule',
  in_rest_window: false,
  rest_start_time: '00:00',
  rest_end_time: '09:00',
  estimated_reply_minutes: 5,
  max_concurrent_sessions: 3,
  no_reply_timeout_minutes: 15,
  active_count: 0,
  queued_count: 0,
})

const configForm = reactive<SupportConfigState>({
  enabled: true,
  online_mode: 'schedule',
  rest_start_time: '00:00',
  rest_end_time: '09:00',
  estimated_reply_minutes: 5,
  max_concurrent_sessions: 3,
  no_reply_timeout_minutes: 15,
  welcome_message: '您好，请问有什么可以帮您？',
})

let pollTimer: ReturnType<typeof setInterval> | null = null

const scrollMessagesToBottom = async () => {
  await nextTick()
  if (messagesContainer.value) {
    messagesContainer.value.scrollTop = messagesContainer.value.scrollHeight
  }
}

const fetchConfig = async () => {
  try {
    const res = await adminAPI.getSupportConfig()
    const payload = res.data?.data
    if (payload?.config) {
      Object.assign(configForm, payload.config)
    }
    if (payload?.status) {
      runtimeStatus.value = payload.status
    }
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.alerts.loadFailed'))
  }
}

const switchOnlineMode = async (mode: SupportConfigState['online_mode']) => {
  savingConfig.value = true
  try {
    const nextCfg = { ...configForm, online_mode: mode }
    const res = await adminAPI.updateSupportConfig(nextCfg)
    const payload = res.data?.data
    if (payload?.config) Object.assign(configForm, payload.config)
    if (payload?.status) runtimeStatus.value = payload.status
    notifySuccess(t('admin.settings.notification.upstreamChanges.support.configSaveSuccess'))
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.alerts.saveFailed'))
  } finally {
    savingConfig.value = false
  }
}

const saveConfigModal = async () => {
  savingConfig.value = true
  try {
    const res = await adminAPI.updateSupportConfig({ ...configForm })
    const payload = res.data?.data
    if (payload?.config) Object.assign(configForm, payload.config)
    if (payload?.status) runtimeStatus.value = payload.status
    notifySuccess(t('admin.settings.notification.upstreamChanges.support.configSaveSuccess'))
    configDialogOpen.value = false
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.alerts.saveFailed'))
  } finally {
    savingConfig.value = false
  }
}

const fetchSessions = async (silent = false) => {
  if (!silent) loadingSessions.value = true
  try {
    const res = await adminAPI.getSupportSessions({
      page: 1,
      page_size: 50,
      status: statusFilter.value === '__all__' ? undefined : statusFilter.value,
      search: searchKeyword.value.trim() || undefined,
    })
    sessions.value = Array.isArray(res.data?.data) ? res.data.data : []
    if (selectedSession.value) {
      const updated = sessions.value.find((s) => s.id === selectedSession.value?.id)
      if (updated) {
        selectedSession.value = updated
      }
    }
  } catch {
    if (!silent) sessions.value = []
  } finally {
    if (!silent) loadingSessions.value = false
  }
}

const fetchMessages = async (sessionId: number, scroll = false) => {
  try {
    const res = await adminAPI.getSupportSessionMessages(sessionId)
    const payload = res.data?.data
    if (payload?.session) {
      selectedSession.value = payload.session
      const idx = sessions.value.findIndex((s) => s.id === sessionId)
      if (idx >= 0) {
        sessions.value[idx] = { ...payload.session }
      }
    }
    messages.value = Array.isArray(payload?.messages) ? payload.messages : []
    if (scroll) {
      await scrollMessagesToBottom()
    }
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.alerts.loadFailed'))
  }
}

const selectSession = async (item: SupportSessionItem) => {
  selectedSession.value = item
  await fetchMessages(item.id, true)
}

const sendReply = async () => {
  if (!selectedSession.value || sendingReply.value) return
  const text = replyContent.value.trim()
  if (!text) return
  sendingReply.value = true
  try {
    await adminAPI.replySupportSession(selectedSession.value.id, text)
    replyContent.value = ''
    await Promise.all([fetchMessages(selectedSession.value.id, true), fetchSessions(true), fetchConfig()])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.common.saveFailed'))
  } finally {
    sendingReply.value = false
  }
}

const handleReplyKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    void sendReply()
  }
}

const acceptSession = async (id: number) => {
  try {
    await adminAPI.acceptSupportSession(id)
    notifySuccess(t('admin.settings.notification.upstreamChanges.support.acceptSuccess'))
    await Promise.all([fetchMessages(id, true), fetchSessions(true), fetchConfig()])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.common.saveFailed'))
  }
}

const closeSession = async (id: number) => {
  try {
    await adminAPI.closeSupportSession(id)
    notifySuccess(t('admin.settings.notification.upstreamChanges.support.closeSuccess'))
    await Promise.all([fetchMessages(id, true), fetchSessions(true), fetchConfig()])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.common.saveFailed'))
  }
}

const sessionStatusLabel = (status: string) => {
  switch (status) {
    case 'active':
      return t('admin.settings.notification.upstreamChanges.support.activeTab')
    case 'queued':
      return t('admin.settings.notification.upstreamChanges.support.queuedTab')
    case 'terminated':
      return t('admin.settings.notification.upstreamChanges.support.terminatedTab')
    default:
      return t('admin.settings.notification.upstreamChanges.support.closedTab')
  }
}

const sessionStatusClass = (status: string) => {
  switch (status) {
    case 'active':
      return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300'
    case 'queued':
      return 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-300'
    case 'terminated':
      return 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-300'
    default:
      return 'border-border bg-muted text-muted-foreground'
  }
}

const senderLabel = (role: string) => {
  if (role === 'admin') return t('admin.settings.notification.upstreamChanges.support.roleAdmin')
  if (role === 'system') return t('admin.settings.notification.upstreamChanges.support.roleSystem')
  return selectedSession.value?.visitor_label || t('admin.settings.notification.upstreamChanges.support.roleVisitor')
}

const canInteractSelected = computed(() => {
  const s = selectedSession.value
  return !!s && (s.status === 'active' || s.status === 'queued')
})

onMounted(async () => {
  await Promise.all([fetchConfig(), fetchSessions()])
  pollTimer = setInterval(async () => {
    await fetchSessions(true)
    if (selectedSession.value) {
      await fetchMessages(selectedSession.value.id, false)
    }
  }, 4000)
})

onBeforeUnmount(() => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
})
</script>

<template>
  <div class="space-y-5">
    <!-- 顶部标题 & 手动在线快捷切换 -->
    <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
      <div>
        <h1 class="flex items-center gap-2 text-2xl font-semibold tracking-tight">
          <Headphones class="h-5 w-5 text-primary" />
          <span>{{ t('admin.settings.notification.upstreamChanges.support.title') }}</span>
        </h1>
        <p class="mt-1 text-sm text-muted-foreground">
          {{ t('admin.settings.notification.upstreamChanges.support.subtitle') }}
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <span
          class="inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium"
          :class="runtimeStatus.online ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300' : 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-300'"
        >
          <span class="h-2 w-2 rounded-full" :class="runtimeStatus.online ? 'bg-emerald-500' : 'bg-amber-500'" />
          {{ runtimeStatus.online ? t('admin.settings.notification.upstreamChanges.support.statusOnline') : t('admin.settings.notification.upstreamChanges.support.statusOffline') }}
        </span>
        <div class="inline-flex rounded-lg border border-border bg-card p-0.5">
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="configForm.online_mode === 'force_online' ? 'bg-emerald-600 text-white' : 'text-muted-foreground hover:text-foreground'"
            :disabled="savingConfig"
            @click="switchOnlineMode('force_online')"
          >
            {{ t('admin.settings.notification.upstreamChanges.support.modeForceOnline') }}
          </button>
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="configForm.online_mode === 'schedule' ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground'"
            :disabled="savingConfig"
            @click="switchOnlineMode('schedule')"
          >
            {{ t('admin.settings.notification.upstreamChanges.support.modeSchedule') }}
          </button>
          <button
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="configForm.online_mode === 'force_offline' ? 'bg-amber-600 text-white' : 'text-muted-foreground hover:text-foreground'"
            :disabled="savingConfig"
            @click="switchOnlineMode('force_offline')"
          >
            {{ t('admin.settings.notification.upstreamChanges.support.modeForceOffline') }}
          </button>
        </div>
        <Button size="sm" variant="outline" @click="configDialogOpen = true">
          <Settings2 class="mr-1.5 h-3.5 w-3.5" />
          {{ t('admin.settings.notification.upstreamChanges.support.settingsAction') }}
        </Button>
      </div>
    </div>

    <!-- 状态摘要 -->
    <div class="flex flex-wrap items-center gap-3 rounded-xl border border-border bg-muted/20 px-4 py-2.5 text-xs text-muted-foreground">
      <span>{{ t('admin.settings.notification.upstreamChanges.support.restWindowLabel') }}: <strong class="text-foreground">{{ runtimeStatus.rest_start_time }}–{{ runtimeStatus.rest_end_time }}</strong></span>
      <span>·</span>
      <span>{{ t('admin.settings.notification.upstreamChanges.support.activeSessionsLabel', { active: runtimeStatus.active_count, max: runtimeStatus.max_concurrent_sessions }) }}</span>
      <span>·</span>
      <span>{{ t('admin.settings.notification.upstreamChanges.support.queuedSessionsLabel', { queued: runtimeStatus.queued_count }) }}</span>
    </div>

    <!-- 双栏工作台 -->
    <div class="grid h-[640px] grid-cols-1 overflow-hidden rounded-xl border border-border bg-card lg:grid-cols-12">
      <!-- 左侧会话列表 -->
      <div class="flex min-h-0 flex-col border-b border-border lg:col-span-4 lg:border-b-0 lg:border-r">
        <div class="space-y-2 border-b border-border p-3">
          <div class="flex items-center gap-2">
            <Input
              v-model="searchKeyword"
              class="h-8 text-xs"
              :placeholder="t('admin.settings.notification.upstreamChanges.support.sessionSearchPlaceholder')"
              @keyup.enter="fetchSessions()"
            />
            <Button size="icon-sm" variant="outline" @click="fetchSessions()">
              <RefreshCw class="h-3.5 w-3.5" :class="loadingSessions ? 'animate-spin' : ''" />
            </Button>
          </div>
          <Select v-model="statusFilter" @update:modelValue="fetchSessions()">
            <SelectTrigger class="h-8 text-xs"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="__all__">{{ t('admin.settings.notification.upstreamChanges.support.allSessions') }}</SelectItem>
              <SelectItem value="active">{{ t('admin.settings.notification.upstreamChanges.support.activeTab') }}</SelectItem>
              <SelectItem value="queued">{{ t('admin.settings.notification.upstreamChanges.support.queuedTab') }}</SelectItem>
              <SelectItem value="closed">{{ t('admin.settings.notification.upstreamChanges.support.closedTab') }}</SelectItem>
              <SelectItem value="terminated">{{ t('admin.settings.notification.upstreamChanges.support.terminatedTab') }}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div class="flex-1 overflow-y-auto divide-y divide-border">
          <div v-if="sessions.length === 0" class="px-4 py-10 text-center text-xs text-muted-foreground">
            {{ t('admin.settings.notification.upstreamChanges.support.emptySessions') }}
          </div>
          <button
            v-for="item in sessions"
            :key="item.id"
            type="button"
            class="flex w-full flex-col gap-1.5 px-3.5 py-3 text-left transition-colors hover:bg-muted/40"
            :class="selectedSession?.id === item.id ? 'bg-primary/5' : ''"
            @click="selectSession(item)"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="truncate text-sm font-medium text-foreground">{{ item.visitor_label }}</span>
              <span
                v-if="item.unread_for_admin > 0"
                class="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-rose-500 px-1.5 text-[11px] font-semibold text-white"
              >
                {{ item.unread_for_admin }}
              </span>
            </div>
            <div class="flex items-center justify-between gap-2 text-xs">
              <span class="inline-flex rounded-full border px-2 py-0.5 text-[11px]" :class="sessionStatusClass(item.status)">
                {{ sessionStatusLabel(item.status) }}
              </span>
              <span class="text-[11px] text-muted-foreground">{{ formatDate(item.updated_at) }}</span>
            </div>
          </button>
        </div>
      </div>

      <!-- 右侧对话窗口 -->
      <div class="flex min-h-0 flex-col lg:col-span-8">
        <template v-if="selectedSession">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/20 px-4 py-3">
            <div>
              <div class="flex items-center gap-2 text-sm font-semibold text-foreground">
                <span>{{ selectedSession.visitor_label }}</span>
                <span class="inline-flex rounded-full border px-2 py-0.5 text-[11px]" :class="sessionStatusClass(selectedSession.status)">
                  {{ sessionStatusLabel(selectedSession.status) }}
                </span>
              </div>
              <div class="mt-0.5 text-[11px] text-muted-foreground">
                {{ formatDate(selectedSession.created_at) }}
              </div>
            </div>
            <div class="flex items-center gap-2">
              <Button
                v-if="selectedSession.status === 'queued'"
                size="sm"
                variant="secondary"
                @click="acceptSession(selectedSession.id)"
              >
                <CheckCircle2 class="mr-1.5 h-3.5 w-3.5" />
                {{ t('admin.settings.notification.upstreamChanges.support.acceptAction') }}
              </Button>
              <Button
                v-if="canInteractSelected"
                size="sm"
                variant="outline"
                @click="closeSession(selectedSession.id)"
              >
                <XCircle class="mr-1.5 h-3.5 w-3.5" />
                {{ t('admin.settings.notification.upstreamChanges.support.closeAction') }}
              </Button>
            </div>
          </div>

          <div ref="messagesContainer" class="min-h-0 flex-1 space-y-3 overflow-y-auto p-4">
            <div
              v-for="msg in messages"
              :key="msg.id"
              class="flex flex-col"
              :class="msg.sender_role === 'admin' ? 'items-end' : msg.sender_role === 'system' ? 'items-center' : 'items-start'"
            >
              <div
                v-if="msg.sender_role === 'system'"
                class="max-w-[85%] rounded-full border border-border bg-muted/60 px-3 py-1 text-center text-xs text-muted-foreground"
              >
                {{ msg.content }}
              </div>
              <template v-else>
                <span class="mb-1 text-[11px] text-muted-foreground">
                  {{ senderLabel(msg.sender_role) }} · {{ formatDate(msg.created_at) }}
                </span>
                <div
                  class="max-w-[80%] whitespace-pre-wrap break-words rounded-2xl px-3.5 py-2.5 text-sm leading-relaxed"
                  :class="msg.sender_role === 'admin' ? 'bg-primary text-primary-foreground' : 'border border-border bg-muted/40 text-foreground'"
                >
                  {{ msg.content }}
                </div>
              </template>
            </div>
          </div>

          <div class="border-t border-border p-3">
            <div v-if="canInteractSelected" class="flex gap-2">
              <textarea
                v-model="replyContent"
                rows="2"
                maxlength="1000"
                class="flex-1 resize-none rounded-lg border border-input bg-background px-3 py-2 text-sm text-foreground focus:outline-none focus:ring-2 focus:ring-ring"
                :placeholder="t('admin.settings.notification.upstreamChanges.support.replyPlaceholder')"
                @keydown="handleReplyKeydown"
              />
              <Button class="h-auto px-4" :disabled="sendingReply || !replyContent.trim()" @click="sendReply">
                <Send class="mr-1.5 h-4 w-4" />
                {{ t('admin.settings.notification.upstreamChanges.support.sendReply') }}
              </Button>
            </div>
            <div v-else class="py-1.5 text-center text-xs text-muted-foreground">
              {{ sessionStatusLabel(selectedSession.status) }}
            </div>
          </div>
        </template>
        <div v-else class="flex flex-1 items-center justify-center p-6 text-sm text-muted-foreground">
          {{ t('admin.settings.notification.upstreamChanges.support.selectSessionHint') }}
        </div>
      </div>
    </div>

    <!-- 客服排班与规则配置弹窗 -->
    <Dialog v-model:open="configDialogOpen">
      <DialogScrollContent class="max-w-lg">
        <DialogHeader>
          <DialogTitle>{{ t('admin.settings.notification.upstreamChanges.support.configDialogTitle') }}</DialogTitle>
        </DialogHeader>
        <div class="space-y-4 py-2 text-sm">
          <div class="flex items-center justify-between rounded-lg border border-border p-3">
            <Label class="text-sm font-medium">{{ t('admin.settings.notification.upstreamChanges.support.configEnabled') }}</Label>
            <Switch v-model="configForm.enabled" />
          </div>

          <div class="space-y-1.5">
            <Label class="text-xs text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.support.configOnlineMode') }}</Label>
            <Select v-model="configForm.online_mode">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="schedule">{{ t('admin.settings.notification.upstreamChanges.support.modeSchedule') }}</SelectItem>
                <SelectItem value="force_online">{{ t('admin.settings.notification.upstreamChanges.support.modeForceOnline') }}</SelectItem>
                <SelectItem value="force_offline">{{ t('admin.settings.notification.upstreamChanges.support.modeForceOffline') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.support.configRestStart') }}</Label>
              <Input v-model="configForm.rest_start_time" placeholder="00:00" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.support.configRestEnd') }}</Label>
              <Input v-model="configForm.rest_end_time" placeholder="09:00" />
            </div>
          </div>

          <div class="grid grid-cols-3 gap-3">
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.support.configEstimatedReply') }}</Label>
              <Input v-model.number="configForm.estimated_reply_minutes" type="number" min="1" max="120" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.support.configMaxConcurrent') }}</Label>
              <Input v-model.number="configForm.max_concurrent_sessions" type="number" min="1" max="50" />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.support.configTimeout') }}</Label>
              <Input v-model.number="configForm.no_reply_timeout_minutes" type="number" min="1" max="180" />
            </div>
          </div>

          <div class="space-y-1.5">
            <Label class="text-xs text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.support.configWelcome') }}</Label>
            <Input v-model="configForm.welcome_message" maxlength="200" />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" @click="configDialogOpen = false">{{ t('admin.common.cancel') }}</Button>
          <Button :disabled="savingConfig" @click="saveConfigModal">
            {{ savingConfig ? t('admin.common.loading') : t('admin.common.save') }}
          </Button>
        </DialogFooter>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
