<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import {
  ArrowLeft,
  BellOff,
  BellRing,
  CheckCheck,
  ChevronRight,
  FolderTree,
  LayoutGrid,
  List,
  Radio,
  RefreshCw,
  Save,
} from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type { AdminSiteConnection } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import TableSkeleton from '@/components/TableSkeleton.vue'
import UpstreamChangeHistoryDialog, { type UpstreamChangeLogRecord } from '@/components/UpstreamChangeHistoryDialog.vue'
import { formatDate, getLocalizedText } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'

interface ConnectionSummaryItem {
  connection_id: number
  total_count: number
  unread_count: number
  pending_import_count: number
  pending_apply_count: number
}

interface UpstreamCategoryItem {
  id: number
  parent_id: number
  name: Record<string, string>
  sort_order: number
}

const VIEW_MODE_STORAGE_KEY = 'dujiao_upstream_monitor_view'

const { t } = useI18n()

const viewMode = ref<'card' | 'list'>(
  typeof window !== 'undefined' && localStorage.getItem(VIEW_MODE_STORAGE_KEY) === 'list' ? 'list' : 'card',
)
const overviewLoading = ref(false)
const connections = ref<AdminSiteConnection[]>([])
const summaryMap = ref<Record<number, ConnectionSummaryItem>>({})
const selectedConnection = ref<AdminSiteConnection | null>(null)

// 供应商详情规则编辑
const savingRules = ref(false)
const categoriesLoading = ref(false)
const categoriesLoaded = ref(false)
const categoriesSupported = ref(true)
const upstreamCategories = ref<UpstreamCategoryItem[]>([])
const ruleForm = reactive({
  monitorReceiveMode: 'all',
  monitorCategoryIDs: [] as number[],
  notifyPushMode: 'all',
  notifyCategoryIDs: [] as number[],
})

// 变更记录列表
const loading = ref(false)
const actingId = ref<number | null>(null)
const logs = ref<UpstreamChangeLogRecord[]>([])
const pagination = ref({
  page: 1,
  page_size: 20,
  total: 0,
  total_page: 1,
})
const historyDialogOpen = ref(false)
const selectedHistoryLog = ref<UpstreamChangeLogRecord | null>(null)

const filters = reactive({
  changeType: '__all__',
  syncStatus: '__all__',
  notifyMatched: '__all__',
  categoryName: '',
  isRead: '__all__',
  search: '',
})

const setViewMode = (mode: 'card' | 'list') => {
  viewMode.value = mode
  if (typeof window !== 'undefined') {
    localStorage.setItem(VIEW_MODE_STORAGE_KEY, mode)
  }
}

const normalizeFilterValue = (v: string) => (v === '__all__' ? '' : v)

const normalizeRuleMode = (mode?: string) => {
  if (mode === 'selected_categories' || mode === 'none') return mode
  return 'all'
}

const ruleModeText = (mode?: string, count = 0) => {
  const m = normalizeRuleMode(mode)
  if (m === 'selected_categories') {
    return `${t('admin.settings.notification.upstreamChanges.monitor.modeSelectedCategories')} (${count})`
  }
  if (m === 'none') {
    return t('admin.settings.notification.upstreamChanges.monitor.modeNone')
  }
  return t('admin.settings.notification.upstreamChanges.monitor.modeAll')
}

const summaryForConnection = (connId: number): ConnectionSummaryItem => {
  return (
    summaryMap.value[connId] || {
      connection_id: connId,
      total_count: 0,
      unread_count: 0,
      pending_import_count: 0,
      pending_apply_count: 0,
    }
  )
}

const categoryRows = computed(() => {
  const items = upstreamCategories.value
  const ids = new Set(items.map((c) => c.id))
  const childrenOf = new Map<number, UpstreamCategoryItem[]>()
  for (const c of items) {
    const parent = ids.has(c.parent_id) && c.parent_id !== c.id ? c.parent_id : 0
    const list = childrenOf.get(parent) || []
    list.push(c)
    childrenOf.set(parent, list)
  }
  const rows: { category: UpstreamCategoryItem; depth: number }[] = []
  const visited = new Set<number>()
  const walk = (parent: number, depth: number) => {
    const list = [...(childrenOf.get(parent) || [])].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id)
    for (const c of list) {
      if (visited.has(c.id)) continue
      visited.add(c.id)
      rows.push({ category: c, depth })
      walk(c.id, depth + 1)
    }
  }
  walk(0, 0)
  return rows
})

const currentSummary = computed(() =>
  selectedConnection.value ? summaryForConnection(selectedConnection.value.id) : summaryForConnection(0),
)

const fetchOverview = async () => {
  overviewLoading.value = true
  try {
    const [connRes, summaryRes] = await Promise.all([
      adminAPI.getSiteConnections({ page: 1, page_size: 100 }),
      adminAPI.getUpstreamChangeLogsSummary(),
    ])
    const list: AdminSiteConnection[] = Array.isArray(connRes.data?.data) ? connRes.data.data : []
    connections.value = list

    const rawSummary = Array.isArray(summaryRes.data?.data) ? summaryRes.data.data : []
    const nextMap: Record<number, ConnectionSummaryItem> = {}
    for (const item of rawSummary as ConnectionSummaryItem[]) {
      nextMap[Number(item.connection_id)] = {
        connection_id: Number(item.connection_id),
        total_count: Number(item.total_count || 0),
        unread_count: Number(item.unread_count || 0),
        pending_import_count: Number(item.pending_import_count || 0),
        pending_apply_count: Number(item.pending_apply_count || 0),
      }
    }
    summaryMap.value = nextMap

    if (selectedConnection.value) {
      const refreshed = list.find((c) => c.id === selectedConnection.value?.id)
      if (refreshed) {
        selectedConnection.value = refreshed
      }
    }
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.loadFailed'))
  } finally {
    overviewLoading.value = false
  }
}

const loadSupplierCategories = async () => {
  if (!selectedConnection.value) return
  categoriesLoading.value = true
  try {
    const res = await adminAPI.getUpstreamCategories({ connection_id: String(selectedConnection.value.id) })
    const data = res.data?.data as { supported?: boolean; categories?: UpstreamCategoryItem[] } | null
    categoriesSupported.value = data?.supported ?? false
    upstreamCategories.value = Array.isArray(data?.categories) ? data.categories : []
    categoriesLoaded.value = true
  } catch {
    categoriesSupported.value = false
    upstreamCategories.value = []
    categoriesLoaded.value = true
  } finally {
    categoriesLoading.value = false
  }
}

const fetchLogs = async (page = 1) => {
  if (!selectedConnection.value) return
  loading.value = true
  try {
    const isReadVal = normalizeFilterValue(filters.isRead)
    const notifyVal = normalizeFilterValue(filters.notifyMatched)
    const res = await adminAPI.getUpstreamChangeLogs({
      page,
      page_size: pagination.value.page_size,
      scope: 'all',
      connection_id: String(selectedConnection.value.id),
      change_type: normalizeFilterValue(filters.changeType) || undefined,
      sync_status: normalizeFilterValue(filters.syncStatus) || undefined,
      notify_matched: notifyVal === '' ? undefined : notifyVal,
      category_name: filters.categoryName.trim() || undefined,
      is_read: isReadVal === '' ? undefined : isReadVal,
      search: filters.search.trim() || undefined,
    })
    logs.value = Array.isArray(res.data?.data) ? res.data.data : []
    pagination.value = res.data?.pagination || pagination.value
  } catch (err: any) {
    logs.value = []
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.loadFailed'))
  } finally {
    loading.value = false
  }
}

const openSupplierDetail = async (conn: AdminSiteConnection) => {
  selectedConnection.value = conn
  ruleForm.monitorReceiveMode = normalizeRuleMode(conn.monitor_receive_mode)
  ruleForm.monitorCategoryIDs = Array.isArray(conn.monitor_category_ids) ? [...conn.monitor_category_ids] : []
  ruleForm.notifyPushMode = normalizeRuleMode(conn.notify_push_mode)
  ruleForm.notifyCategoryIDs = Array.isArray(conn.notify_category_ids) ? [...conn.notify_category_ids] : []

  filters.changeType = '__all__'
  filters.syncStatus = '__all__'
  filters.notifyMatched = '__all__'
  filters.categoryName = ''
  filters.isRead = '__all__'
  filters.search = ''
  upstreamCategories.value = []
  categoriesLoaded.value = false
  categoriesSupported.value = true

  await Promise.all([loadSupplierCategories(), fetchLogs(1)])
}

const backToList = async () => {
  selectedConnection.value = null
  logs.value = []
  await fetchOverview()
}

const toggleCategorySelection = (target: 'monitor' | 'notify', catId: number) => {
  const list = target === 'monitor' ? ruleForm.monitorCategoryIDs : ruleForm.notifyCategoryIDs
  const next = list.includes(catId) ? list.filter((id) => id !== catId) : [...list, catId]
  if (target === 'monitor') {
    ruleForm.monitorCategoryIDs = next
  } else {
    ruleForm.notifyCategoryIDs = next
  }
}

const selectAllCategories = (target: 'monitor' | 'notify') => {
  const allIDs = upstreamCategories.value.map((c) => c.id)
  if (target === 'monitor') {
    ruleForm.monitorCategoryIDs = allIDs
  } else {
    ruleForm.notifyCategoryIDs = allIDs
  }
}

const clearAllCategories = (target: 'monitor' | 'notify') => {
  if (target === 'monitor') {
    ruleForm.monitorCategoryIDs = []
  } else {
    ruleForm.notifyCategoryIDs = []
  }
}

const saveRules = async () => {
  if (!selectedConnection.value) return
  savingRules.value = true
  try {
    const res = await adminAPI.updateSiteConnection(selectedConnection.value.id, {
      monitor_receive_mode: ruleForm.monitorReceiveMode,
      monitor_category_ids: ruleForm.monitorCategoryIDs,
      notify_push_mode: ruleForm.notifyPushMode,
      notify_category_ids: ruleForm.notifyCategoryIDs,
    })
    const updated = res.data?.data as AdminSiteConnection | undefined
    if (updated) {
      selectedConnection.value = updated
      connections.value = connections.value.map((item) => (item.id === updated.id ? updated : item))
    } else {
      selectedConnection.value = {
        ...selectedConnection.value,
        monitor_receive_mode: ruleForm.monitorReceiveMode,
        monitor_category_ids: [...ruleForm.monitorCategoryIDs],
        notify_push_mode: ruleForm.notifyPushMode,
        notify_category_ids: [...ruleForm.notifyCategoryIDs],
      }
      connections.value = connections.value.map((item) =>
        item.id === selectedConnection.value?.id ? selectedConnection.value : item,
      )
    }
    notifySuccess(t('admin.settings.notification.upstreamChanges.monitor.saveRulesSuccess'))
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.monitor.saveRulesFailed'))
  } finally {
    savingRules.value = false
  }
}

const handleSearch = () => {
  fetchLogs(1)
}

const debouncedSearch = useDebounceFn(handleSearch, 300)

const refreshDetail = async () => {
  await Promise.all([fetchOverview(), fetchLogs(pagination.value.page)])
}

const markRead = async (ids?: number[]) => {
  if (!selectedConnection.value) return
  try {
    await adminAPI.markUpstreamChangeLogsRead(ids, selectedConnection.value.id)
    notifySuccess(t('admin.settings.notification.upstreamChanges.markedReadSuccess'))
    await Promise.all([fetchOverview(), fetchLogs(pagination.value.page)])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.loadFailed'))
  }
}

const openHistoryDialog = (item: UpstreamChangeLogRecord) => {
  selectedHistoryLog.value = item
  historyDialogOpen.value = true
}

const importFromLog = async (id: number) => {
  actingId.value = id
  try {
    await adminAPI.importUpstreamProductFromChangeLog(id)
    notifySuccess(t('admin.settings.notification.upstreamChanges.importSuccess'))
    await Promise.all([fetchOverview(), fetchLogs(pagination.value.page)])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.importFailed'))
  } finally {
    actingId.value = null
  }
}

const applyFromLog = async (id: number) => {
  actingId.value = id
  try {
    await adminAPI.applyUpstreamChangeLog(id)
    notifySuccess(t('admin.settings.notification.upstreamChanges.applySuccess'))
    await Promise.all([fetchOverview(), fetchLogs(pagination.value.page)])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.applyFailed'))
  } finally {
    actingId.value = null
  }
}

const keepFromLog = async (id: number) => {
  actingId.value = id
  try {
    await adminAPI.keepUpstreamChangeLogAsIs(id)
    notifySuccess(t('admin.settings.notification.upstreamChanges.keepSuccess'))
    await Promise.all([fetchOverview(), fetchLogs(pagination.value.page)])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.loadFailed'))
  } finally {
    actingId.value = null
  }
}

const rollbackFromLog = async (id: number) => {
  actingId.value = id
  try {
    await adminAPI.rollbackUpstreamChangeLog(id)
    notifySuccess(t('admin.settings.notification.upstreamChanges.rollbackSuccess'))
    await Promise.all([fetchOverview(), fetchLogs(pagination.value.page)])
  } catch (err: any) {
    notifyError(err?.response?.data?.message || t('admin.settings.notification.upstreamChanges.rollbackFailed'))
  } finally {
    actingId.value = null
  }
}

const changePage = (page: number) => {
  if (page < 1 || page > pagination.value.total_page) return
  fetchLogs(page)
}

const statusBadgeClass = (status?: string) => {
  switch (status) {
    case 'active':
      return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300'
    case 'pending':
      return 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-300'
    default:
      return 'border-border bg-muted text-muted-foreground'
  }
}

const statusLabel = (status?: string) => {
  const key = `siteConnections.status.${status}`
  const translated = t(key)
  return translated !== key ? translated : status || '-'
}

const changeTypeLabel = (type: string) => {
  const key = `admin.settings.notification.upstreamChanges.types.${type}`
  const translated = t(key)
  return translated === key ? type : translated
}

const changeTypeClass = (type: string) => {
  switch (type) {
    case 'new_product':
      return 'border-sky-500/30 bg-sky-500/10 text-sky-600 dark:text-sky-300'
    case 'deleted':
      return 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-300'
    case 'inactive':
      return 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-300'
    case 'reactivated':
      return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300'
    case 'price_changed':
      return 'border-sky-500/30 bg-sky-500/10 text-sky-600 dark:text-sky-300'
    default:
      return 'border-border bg-muted text-muted-foreground'
  }
}

const syncStatusLabel = (status?: string) => {
  const value = status || 'synced'
  const key = `admin.settings.notification.upstreamChanges.syncStatuses.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}

const syncStatusClass = (status?: string) => {
  switch (status) {
    case 'unavailable_synced':
      return 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-300'
    case 'price_skipped':
      return 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-300'
    case 'pending_import':
    case 'pending_apply':
      return 'border-sky-500/30 bg-sky-500/10 text-sky-600 dark:text-sky-300'
    case 'rolled_back':
      return 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-300'
    case 'kept':
      return 'border-border bg-muted text-muted-foreground'
    default:
      return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300'
  }
}

onMounted(async () => {
  await fetchOverview()
})
</script>

<template>
  <div class="space-y-6">
    <!-- 第一层：上游供应商总览（卡片 / 列表可切换） -->
    <template v-if="!selectedConnection">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 class="flex items-center gap-2 text-2xl font-semibold tracking-tight">
            <Radio class="h-5 w-5 text-primary" />
            <span>{{ t('admin.settings.notification.upstreamChanges.monitor.title') }}</span>
          </h1>
          <p class="mt-1 text-sm text-muted-foreground">
            {{ t('admin.settings.notification.upstreamChanges.monitor.subtitle') }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <div class="inline-flex rounded-lg border border-border bg-card p-0.5">
            <Button
              size="sm"
              :variant="viewMode === 'card' ? 'secondary' : 'ghost'"
              class="h-8 gap-1.5 px-3 text-xs"
              @click="setViewMode('card')"
            >
              <LayoutGrid class="h-3.5 w-3.5" />
              <span>{{ t('admin.settings.notification.upstreamChanges.monitor.viewCards') }}</span>
            </Button>
            <Button
              size="sm"
              :variant="viewMode === 'list' ? 'secondary' : 'ghost'"
              class="h-8 gap-1.5 px-3 text-xs"
              @click="setViewMode('list')"
            >
              <List class="h-3.5 w-3.5" />
              <span>{{ t('admin.settings.notification.upstreamChanges.monitor.viewList') }}</span>
            </Button>
          </div>
          <Button size="sm" variant="outline" :disabled="overviewLoading" @click="fetchOverview">
            <RefreshCw class="mr-1.5 h-3.5 w-3.5" :class="overviewLoading ? 'animate-spin' : ''" />
            {{ t('admin.settings.notification.upstreamChanges.monitor.refreshAction') }}
          </Button>
        </div>
      </div>

      <p class="text-xs text-muted-foreground">
        {{ t('admin.settings.notification.upstreamChanges.monitor.supplierCount', { count: connections.length }) }}
      </p>

      <div v-if="overviewLoading && connections.length === 0" class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        <Card v-for="idx in 3" :key="idx" class="h-48 animate-pulse bg-muted/30" />
      </div>

      <Card v-else-if="connections.length === 0">
        <CardContent class="py-12 text-center text-sm text-muted-foreground">
          {{ t('admin.settings.notification.upstreamChanges.monitor.noSuppliers') }}
        </CardContent>
      </Card>

      <!-- 卡片视图 -->
      <div v-else-if="viewMode === 'card'" class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        <Card
          v-for="conn in connections"
          :key="conn.id"
          role="button"
          tabindex="0"
          class="group cursor-pointer transition-all hover:border-primary/50 hover:shadow-md"
          @click="openSupplierDetail(conn)"
          @keydown.enter.prevent="openSupplierDetail(conn)"
        >
          <CardHeader class="pb-3">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <CardTitle class="truncate text-base font-semibold group-hover:text-primary">
                  {{ conn.name }}
                </CardTitle>
                <p class="mt-1 truncate font-mono text-xs text-muted-foreground">{{ conn.base_url }}</p>
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                <span class="rounded border border-border bg-muted/60 px-2 py-0.5 text-[11px] font-mono text-muted-foreground">
                  {{ conn.protocol || 'dujiao-next' }}
                </span>
                <span class="inline-flex rounded-full border px-2 py-0.5 text-[11px]" :class="statusBadgeClass(conn.status)">
                  {{ statusLabel(conn.status) }}
                </span>
              </div>
            </div>
          </CardHeader>
          <CardContent class="space-y-4">
            <div class="grid grid-cols-4 gap-2 rounded-lg border border-border bg-muted/20 p-3 text-center">
              <div>
                <div class="text-[11px] text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.totalLogs') }}
                </div>
                <div class="mt-0.5 text-base font-semibold">{{ summaryForConnection(conn.id).total_count }}</div>
              </div>
              <div>
                <div class="text-[11px] text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.unreadLogs') }}
                </div>
                <div class="mt-0.5 text-base font-semibold text-rose-600 dark:text-rose-300">
                  {{ summaryForConnection(conn.id).unread_count }}
                </div>
              </div>
              <div>
                <div class="text-[11px] text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.pendingImport') }}
                </div>
                <div class="mt-0.5 text-base font-semibold text-sky-600 dark:text-sky-300">
                  {{ summaryForConnection(conn.id).pending_import_count }}
                </div>
              </div>
              <div>
                <div class="text-[11px] text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.pendingApply') }}
                </div>
                <div class="mt-0.5 text-base font-semibold text-amber-600 dark:text-amber-300">
                  {{ summaryForConnection(conn.id).pending_apply_count }}
                </div>
              </div>
            </div>

            <div class="space-y-1.5 text-xs">
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.monitor.monitorReceiveTitle') }}</span>
                <span class="rounded border border-border bg-muted/40 px-2 py-0.5 font-medium text-foreground">
                  {{ ruleModeText(conn.monitor_receive_mode, conn.monitor_category_ids?.length || 0) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.monitor.notifyPushTitle') }}</span>
                <span class="rounded border border-border bg-muted/40 px-2 py-0.5 font-medium text-foreground">
                  {{ ruleModeText(conn.notify_push_mode, conn.notify_category_ids?.length || 0) }}
                </span>
              </div>
            </div>

            <div class="flex items-center justify-end border-t border-border pt-2.5 text-xs font-medium text-primary">
              <span>{{ t('admin.settings.notification.upstreamChanges.monitor.enterMonitor') }}</span>
              <ChevronRight class="ml-1 h-3.5 w-3.5" />
            </div>
          </CardContent>
        </Card>
      </div>

      <!-- 列表视图 -->
      <div v-else class="overflow-x-auto rounded-xl border border-border bg-card">
        <Table class="min-w-[960px]">
          <TableHeader class="border-b border-border bg-muted/40 text-xs uppercase text-muted-foreground">
            <TableRow>
              <TableHead class="px-5 py-3">{{ t('siteConnections.columns.name') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('siteConnections.columns.protocol') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('siteConnections.columns.status') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.monitor.unreadLogs') }} / {{ t('admin.settings.notification.upstreamChanges.monitor.totalLogs') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.monitor.pendingImport') }} / {{ t('admin.settings.notification.upstreamChanges.monitor.pendingApply') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.monitor.monitorReceiveTitle') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.monitor.notifyPushTitle') }}</TableHead>
              <TableHead class="px-5 py-3 text-right">{{ t('siteConnections.columns.actions') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody class="divide-y divide-border text-sm">
            <TableRow
              v-for="conn in connections"
              :key="conn.id"
              class="cursor-pointer hover:bg-muted/30"
              @click="openSupplierDetail(conn)"
            >
              <TableCell class="px-5 py-3.5">
                <div class="font-medium text-foreground">{{ conn.name }}</div>
                <div class="mt-0.5 font-mono text-xs text-muted-foreground">{{ conn.base_url }}</div>
              </TableCell>
              <TableCell class="px-4 py-3.5 font-mono text-xs text-muted-foreground">
                {{ conn.protocol || 'dujiao-next' }}
              </TableCell>
              <TableCell class="px-4 py-3.5">
                <span class="inline-flex rounded-full border px-2 py-0.5 text-xs" :class="statusBadgeClass(conn.status)">
                  {{ statusLabel(conn.status) }}
                </span>
              </TableCell>
              <TableCell class="px-4 py-3.5 text-xs">
                <span class="font-semibold text-rose-600 dark:text-rose-300">{{ summaryForConnection(conn.id).unread_count }}</span>
                <span class="text-muted-foreground"> / {{ summaryForConnection(conn.id).total_count }}</span>
              </TableCell>
              <TableCell class="px-4 py-3.5 text-xs">
                <span class="font-medium text-sky-600 dark:text-sky-300">{{ summaryForConnection(conn.id).pending_import_count }}</span>
                <span class="text-muted-foreground"> / </span>
                <span class="font-medium text-amber-600 dark:text-amber-300">{{ summaryForConnection(conn.id).pending_apply_count }}</span>
              </TableCell>
              <TableCell class="px-4 py-3.5 text-xs">
                <span class="rounded border border-border bg-muted/40 px-2 py-0.5">
                  {{ ruleModeText(conn.monitor_receive_mode, conn.monitor_category_ids?.length || 0) }}
                </span>
              </TableCell>
              <TableCell class="px-4 py-3.5 text-xs">
                <span class="rounded border border-border bg-muted/40 px-2 py-0.5">
                  {{ ruleModeText(conn.notify_push_mode, conn.notify_category_ids?.length || 0) }}
                </span>
              </TableCell>
              <TableCell class="px-5 py-3.5 text-right">
                <Button size="sm" variant="outline" @click.stop="openSupplierDetail(conn)">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.enterMonitor') }}
                </Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </template>

    <!-- 第二层：单个供应商监控详情与独立接收/推送规则配置 -->
    <template v-else>
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex flex-wrap items-center gap-3">
          <Button size="sm" variant="outline" @click="backToList">
            <ArrowLeft class="mr-1.5 h-3.5 w-3.5" />
            {{ t('admin.settings.notification.upstreamChanges.monitor.backToSuppliers') }}
          </Button>
          <div>
            <div class="flex items-center gap-2">
              <h1 class="text-xl font-semibold tracking-tight">{{ selectedConnection.name }}</h1>
              <span class="rounded border border-border bg-muted/60 px-2 py-0.5 text-[11px] font-mono text-muted-foreground">
                {{ selectedConnection.protocol || 'dujiao-next' }}
              </span>
              <span class="inline-flex rounded-full border px-2 py-0.5 text-[11px]" :class="statusBadgeClass(selectedConnection.status)">
                {{ statusLabel(selectedConnection.status) }}
              </span>
            </div>
            <p class="mt-0.5 font-mono text-xs text-muted-foreground">{{ selectedConnection.base_url }}</p>
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="outline" :disabled="loading" @click="refreshDetail">
            <RefreshCw class="mr-1.5 h-3.5 w-3.5" :class="loading ? 'animate-spin' : ''" />
            {{ t('admin.settings.notification.upstreamChanges.monitor.refreshAction') }}
          </Button>
          <Button size="sm" variant="secondary" :disabled="currentSummary.unread_count === 0" @click="markRead()">
            <CheckCheck class="mr-1.5 h-3.5 w-3.5" />
            {{ t('admin.settings.notification.upstreamChanges.monitor.markSupplierRead') }}
          </Button>
        </div>
      </div>

      <!-- 供应商接收与通知推送配置面板 -->
      <Card>
        <CardHeader class="pb-3">
          <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <CardTitle class="flex items-center gap-2 text-base">
                <FolderTree class="h-4 w-4 text-primary" />
                <span>{{ t('admin.settings.notification.upstreamChanges.monitor.rulesTitle') }}</span>
              </CardTitle>
              <p class="mt-1 text-xs text-muted-foreground">
                {{ t('admin.settings.notification.upstreamChanges.monitor.rulesSubtitle') }}
              </p>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <Button size="sm" variant="outline" :disabled="categoriesLoading" @click="loadSupplierCategories">
                <RefreshCw class="mr-1.5 h-3.5 w-3.5" :class="categoriesLoading ? 'animate-spin' : ''" />
                {{ categoriesLoaded ? t('admin.settings.notification.upstreamChanges.monitor.reloadCategories') : t('admin.settings.notification.upstreamChanges.monitor.loadCategories') }}
              </Button>
              <Button size="sm" :disabled="savingRules" @click="saveRules">
                <Save class="mr-1.5 h-3.5 w-3.5" />
                {{ savingRules ? t('admin.common.loading') : t('admin.settings.notification.upstreamChanges.monitor.saveRules') }}
              </Button>
            </div>
          </div>
          <p class="mt-2 rounded-lg border border-border bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
            {{ t('admin.settings.notification.upstreamChanges.monitor.rulesExampleHint') }}
          </p>
        </CardHeader>
        <CardContent>
          <div class="grid gap-4 lg:grid-cols-2">
            <!-- 左侧：监控面板接收规则 -->
            <div class="space-y-3 rounded-xl border border-border bg-muted/15 p-4">
              <div>
                <h3 class="text-sm font-semibold text-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.monitorReceiveTitle') }}
                </h3>
                <p class="mt-0.5 text-xs text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.monitorReceiveDesc') }}
                </p>
              </div>
              <Select v-model="ruleForm.monitorReceiveMode">
                <SelectTrigger class="h-9 bg-background"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">{{ t('admin.settings.notification.upstreamChanges.monitor.modeAll') }}</SelectItem>
                  <SelectItem value="selected_categories">{{ t('admin.settings.notification.upstreamChanges.monitor.modeSelectedCategories') }}</SelectItem>
                  <SelectItem value="none">{{ t('admin.settings.notification.upstreamChanges.monitor.modeNone') }}</SelectItem>
                </SelectContent>
              </Select>
              <div v-if="ruleForm.monitorReceiveMode === 'selected_categories'" class="space-y-2">
                <p v-if="categoriesLoaded && !categoriesSupported" class="text-xs text-amber-600 dark:text-amber-300">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.categoriesUnsupported') }}
                </p>
                <p v-else-if="categoriesLoaded && categoryRows.length === 0" class="text-xs text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.categoriesEmpty') }}
                </p>
                <template v-else-if="categoryRows.length > 0">
                  <div class="flex items-center justify-between text-xs text-muted-foreground">
                    <span>{{ t('admin.settings.notification.upstreamChanges.monitor.selectedCount', { count: ruleForm.monitorCategoryIDs.length }) }}</span>
                    <div class="flex items-center gap-2">
                      <button type="button" class="text-primary hover:underline" @click="selectAllCategories('monitor')">
                        {{ t('admin.settings.notification.upstreamChanges.monitor.selectAll') }}
                      </button>
                      <button type="button" class="hover:text-foreground hover:underline" @click="clearAllCategories('monitor')">
                        {{ t('admin.settings.notification.upstreamChanges.monitor.clearAll') }}
                      </button>
                    </div>
                  </div>
                  <div class="max-h-52 divide-y divide-border overflow-y-auto rounded-lg border border-border bg-background">
                    <label
                      v-for="row in categoryRows"
                      :key="`m-${row.category.id}`"
                      class="flex cursor-pointer items-center gap-2.5 px-3 py-2 text-xs hover:bg-muted/30"
                      :style="{ paddingLeft: `${12 + row.depth * 18}px` }"
                    >
                      <input
                        type="checkbox"
                        class="h-3.5 w-3.5 rounded border-border accent-primary"
                        :checked="ruleForm.monitorCategoryIDs.includes(row.category.id)"
                        @change="toggleCategorySelection('monitor', row.category.id)"
                      />
                      <span class="truncate text-foreground">{{ getLocalizedText(row.category.name) }}</span>
                    </label>
                  </div>
                </template>
              </div>
            </div>

            <!-- 右侧：通知推送规则（通知中心 / 仪表盘 / 飞书） -->
            <div class="space-y-3 rounded-xl border border-border bg-muted/15 p-4">
              <div>
                <h3 class="text-sm font-semibold text-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.notifyPushTitle') }}
                </h3>
                <p class="mt-0.5 text-xs text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.notifyPushDesc') }}
                </p>
              </div>
              <Select v-model="ruleForm.notifyPushMode">
                <SelectTrigger class="h-9 bg-background"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">{{ t('admin.settings.notification.upstreamChanges.monitor.modeAll') }}</SelectItem>
                  <SelectItem value="selected_categories">{{ t('admin.settings.notification.upstreamChanges.monitor.modeSelectedCategories') }}</SelectItem>
                  <SelectItem value="none">{{ t('admin.settings.notification.upstreamChanges.monitor.modeNone') }}</SelectItem>
                </SelectContent>
              </Select>
              <div v-if="ruleForm.notifyPushMode === 'selected_categories'" class="space-y-2">
                <p v-if="categoriesLoaded && !categoriesSupported" class="text-xs text-amber-600 dark:text-amber-300">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.categoriesUnsupported') }}
                </p>
                <p v-else-if="categoriesLoaded && categoryRows.length === 0" class="text-xs text-muted-foreground">
                  {{ t('admin.settings.notification.upstreamChanges.monitor.categoriesEmpty') }}
                </p>
                <template v-else-if="categoryRows.length > 0">
                  <div class="flex items-center justify-between text-xs text-muted-foreground">
                    <span>{{ t('admin.settings.notification.upstreamChanges.monitor.selectedCount', { count: ruleForm.notifyCategoryIDs.length }) }}</span>
                    <div class="flex items-center gap-2">
                      <button type="button" class="text-primary hover:underline" @click="selectAllCategories('notify')">
                        {{ t('admin.settings.notification.upstreamChanges.monitor.selectAll') }}
                      </button>
                      <button type="button" class="hover:text-foreground hover:underline" @click="clearAllCategories('notify')">
                        {{ t('admin.settings.notification.upstreamChanges.monitor.clearAll') }}
                      </button>
                    </div>
                  </div>
                  <div class="max-h-52 divide-y divide-border overflow-y-auto rounded-lg border border-border bg-background">
                    <label
                      v-for="row in categoryRows"
                      :key="`n-${row.category.id}`"
                      class="flex cursor-pointer items-center gap-2.5 px-3 py-2 text-xs hover:bg-muted/30"
                      :style="{ paddingLeft: `${12 + row.depth * 18}px` }"
                    >
                      <input
                        type="checkbox"
                        class="h-3.5 w-3.5 rounded border-border accent-primary"
                        :checked="ruleForm.notifyCategoryIDs.includes(row.category.id)"
                        @change="toggleCategorySelection('notify', row.category.id)"
                      />
                      <span class="truncate text-foreground">{{ getLocalizedText(row.category.name) }}</span>
                    </label>
                  </div>
                </template>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      <!-- 汇总统计 -->
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Card>
          <CardHeader class="pb-2">
            <CardTitle class="text-xs font-medium text-muted-foreground">
              {{ t('admin.settings.notification.upstreamChanges.monitor.totalLogs') }}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div class="text-2xl font-semibold">{{ currentSummary.total_count }}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader class="pb-2">
            <CardTitle class="text-xs font-medium text-muted-foreground">
              {{ t('admin.settings.notification.upstreamChanges.monitor.unreadLogs') }}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div class="text-2xl font-semibold text-rose-600 dark:text-rose-300">{{ currentSummary.unread_count }}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader class="pb-2">
            <CardTitle class="text-xs font-medium text-muted-foreground">
              {{ t('admin.settings.notification.upstreamChanges.monitor.pendingImport') }}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div class="text-2xl font-semibold text-sky-600 dark:text-sky-300">{{ currentSummary.pending_import_count }}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader class="pb-2">
            <CardTitle class="text-xs font-medium text-muted-foreground">
              {{ t('admin.settings.notification.upstreamChanges.monitor.pendingApply') }}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div class="text-2xl font-semibold text-amber-600 dark:text-amber-300">{{ currentSummary.pending_apply_count }}</div>
          </CardContent>
        </Card>
      </div>

      <!-- 变更明细表格 -->
      <div class="rounded-xl border border-border bg-card">
        <div class="border-b border-border p-4">
          <div class="grid grid-cols-1 gap-3 md:grid-cols-3 xl:grid-cols-6">
            <Input
              v-model="filters.search"
              :placeholder="t('admin.settings.notification.upstreamChanges.searchPlaceholder')"
              @update:modelValue="debouncedSearch"
            />
            <Input
              v-model="filters.categoryName"
              :placeholder="t('admin.settings.notification.upstreamChanges.categoryPlaceholder')"
              @update:modelValue="debouncedSearch"
            />
            <Select v-model="filters.changeType" @update:modelValue="handleSearch">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('admin.settings.notification.upstreamChanges.filters.allTypes') }}</SelectItem>
                <SelectItem value="new_product">{{ t('admin.settings.notification.upstreamChanges.types.new_product') }}</SelectItem>
                <SelectItem value="price_changed">{{ t('admin.settings.notification.upstreamChanges.types.price_changed') }}</SelectItem>
                <SelectItem value="sku_changed">{{ t('admin.settings.notification.upstreamChanges.types.sku_changed') }}</SelectItem>
                <SelectItem value="info_changed">{{ t('admin.settings.notification.upstreamChanges.types.info_changed') }}</SelectItem>
                <SelectItem value="mixed">{{ t('admin.settings.notification.upstreamChanges.types.mixed') }}</SelectItem>
                <SelectItem value="inactive">{{ t('admin.settings.notification.upstreamChanges.types.inactive') }}</SelectItem>
                <SelectItem value="reactivated">{{ t('admin.settings.notification.upstreamChanges.types.reactivated') }}</SelectItem>
                <SelectItem value="deleted">{{ t('admin.settings.notification.upstreamChanges.types.deleted') }}</SelectItem>
              </SelectContent>
            </Select>
            <Select v-model="filters.syncStatus" @update:modelValue="handleSearch">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('admin.settings.notification.upstreamChanges.monitor.allSyncStatuses') }}</SelectItem>
                <SelectItem value="pending_import">{{ t('admin.settings.notification.upstreamChanges.syncStatuses.pending_import') }}</SelectItem>
                <SelectItem value="pending_apply">{{ t('admin.settings.notification.upstreamChanges.syncStatuses.pending_apply') }}</SelectItem>
                <SelectItem value="imported">{{ t('admin.settings.notification.upstreamChanges.syncStatuses.imported') }}</SelectItem>
                <SelectItem value="applied">{{ t('admin.settings.notification.upstreamChanges.syncStatuses.applied') }}</SelectItem>
                <SelectItem value="kept">{{ t('admin.settings.notification.upstreamChanges.syncStatuses.kept') }}</SelectItem>
                <SelectItem value="rolled_back">{{ t('admin.settings.notification.upstreamChanges.syncStatuses.rolled_back') }}</SelectItem>
              </SelectContent>
            </Select>
            <Select v-model="filters.notifyMatched" @update:modelValue="handleSearch">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('admin.settings.notification.upstreamChanges.monitor.notifyFilterAll') }}</SelectItem>
                <SelectItem value="true">{{ t('admin.settings.notification.upstreamChanges.monitor.notifyFilterMatched') }}</SelectItem>
                <SelectItem value="false">{{ t('admin.settings.notification.upstreamChanges.monitor.notifyFilterMonitorOnly') }}</SelectItem>
              </SelectContent>
            </Select>
            <Select v-model="filters.isRead" @update:modelValue="handleSearch">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">{{ t('admin.settings.notification.upstreamChanges.filters.allRead') }}</SelectItem>
                <SelectItem value="false">{{ t('admin.settings.notification.upstreamChanges.filters.unreadOnly') }}</SelectItem>
                <SelectItem value="true">{{ t('admin.settings.notification.upstreamChanges.filters.readOnly') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>

        <Table class="min-w-[1000px]">
          <TableHeader class="border-b border-border bg-muted/40 text-xs uppercase text-muted-foreground">
            <TableRow>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.columns.time') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.columns.product') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.columns.type') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.columns.syncStatus') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.columns.details') }}</TableHead>
              <TableHead class="px-4 py-3">{{ t('admin.settings.notification.upstreamChanges.columns.status') }}</TableHead>
              <TableHead class="px-4 py-3 text-right">{{ t('admin.settings.notification.upstreamChanges.columns.action') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody class="divide-y divide-border text-sm">
            <TableRow v-if="loading">
              <TableCell colspan="7" class="p-0">
                <TableSkeleton :columns="7" :rows="5" />
              </TableCell>
            </TableRow>
            <TableRow v-else-if="logs.length === 0">
              <TableCell colspan="7" class="px-6 py-10 text-center text-muted-foreground">
                {{ t('admin.settings.notification.upstreamChanges.empty') }}
              </TableCell>
            </TableRow>
            <TableRow v-for="item in logs" :key="item.id" class="hover:bg-muted/30">
              <TableCell class="whitespace-nowrap px-4 py-3.5 text-xs text-muted-foreground">{{ formatDate(item.created_at) }}</TableCell>
              <TableCell class="px-4 py-3.5 text-xs">
                <div class="font-medium text-foreground">
                  <button
                    type="button"
                    class="text-left font-medium text-foreground underline-offset-4 hover:text-primary hover:underline"
                    :title="t('admin.settings.notification.upstreamChanges.clickToViewHistory')"
                    @click="openHistoryDialog(item)"
                  >
                    <template v-if="item.local_product_id > 0">#{{ item.local_product_id }} {{ item.product_title }}</template>
                    <template v-else>{{ item.product_title }}</template>
                  </button>
                  <span
                    v-if="item.local_product_id <= 0"
                    class="ml-1.5 inline-flex rounded border border-border bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground"
                  >
                    {{ t('admin.settings.notification.upstreamChanges.unimportedTag') }}
                  </span>
                </div>
                <div class="mt-1 flex flex-wrap items-center gap-1.5 text-muted-foreground">
                  <span>上游 #{{ item.upstream_product_id }}</span>
                  <span
                    v-if="item.category_name"
                    class="inline-flex rounded border border-border bg-muted/60 px-1.5 py-0.5 text-[10px] text-foreground"
                  >
                    {{ item.category_name }}
                  </span>
                  <span
                    v-if="item.notify_matched !== false"
                    class="inline-flex items-center gap-1 rounded border border-emerald-500/30 bg-emerald-500/10 px-1.5 py-0.5 text-[10px] text-emerald-600 dark:text-emerald-300"
                  >
                    <BellRing class="h-2.5 w-2.5" />
                    {{ t('admin.settings.notification.upstreamChanges.monitor.notifyMatchedBadge') }}
                  </span>
                  <span
                    v-else
                    class="inline-flex items-center gap-1 rounded border border-border bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground"
                  >
                    <BellOff class="h-2.5 w-2.5" />
                    {{ t('admin.settings.notification.upstreamChanges.monitor.monitorOnlyBadge') }}
                  </span>
                </div>
              </TableCell>
              <TableCell class="px-4 py-3.5">
                <span class="inline-flex rounded-full border px-2.5 py-0.5 text-xs" :class="changeTypeClass(item.change_type)">
                  {{ changeTypeLabel(item.change_type) }}
                </span>
              </TableCell>
              <TableCell class="px-4 py-3.5">
                <span class="inline-flex rounded-full border px-2.5 py-0.5 text-xs" :class="syncStatusClass(item.sync_status)">
                  {{ syncStatusLabel(item.sync_status) }}
                </span>
              </TableCell>
              <TableCell class="px-4 py-3.5 text-xs">
                <div v-if="item.details?.items?.length" class="space-y-1.5">
                  <div v-for="(d, idx) in item.details.items" :key="idx" class="flex flex-wrap items-center gap-1.5">
                    <span class="font-medium text-foreground">{{ d.label }}:</span>
                    <span class="rounded bg-muted px-1.5 py-0.5 text-muted-foreground line-through">{{ d.before }}</span>
                    <span class="text-muted-foreground">→</span>
                    <span class="rounded bg-primary/10 px-1.5 py-0.5 font-medium text-foreground">{{ d.after }}</span>
                  </div>
                </div>
                <div v-else class="whitespace-pre-line text-muted-foreground">{{ item.summary || '-' }}</div>
              </TableCell>
              <TableCell class="px-4 py-3.5 text-xs">
                <span
                  class="inline-flex rounded-full border px-2 py-0.5 text-xs"
                  :class="item.is_read ? 'border-border bg-muted text-muted-foreground' : 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-300'"
                >
                  {{ item.is_read ? t('admin.settings.notification.upstreamChanges.status.read') : t('admin.settings.notification.upstreamChanges.status.unread') }}
                </span>
              </TableCell>
              <TableCell class="px-4 py-3.5 text-right">
                <div class="flex flex-wrap items-center justify-end gap-1.5">
                  <Button
                    v-if="item.change_type === 'new_product' && item.sync_status !== 'imported'"
                    size="sm"
                    variant="secondary"
                    class="h-7 px-2.5 text-xs"
                    :disabled="actingId === item.id"
                    @click="importFromLog(item.id)"
                  >
                    {{ actingId === item.id ? t('admin.common.loading') : t('admin.settings.notification.upstreamChanges.importAction') }}
                  </Button>
                  <Button
                    v-if="item.change_type !== 'new_product' && item.sync_status !== 'applied' && item.sync_status !== 'synced'"
                    size="sm"
                    variant="secondary"
                    class="h-7 px-2.5 text-xs"
                    :disabled="actingId === item.id"
                    @click="applyFromLog(item.id)"
                  >
                    {{ actingId === item.id ? t('admin.common.loading') : t('admin.settings.notification.upstreamChanges.applyAction') }}
                  </Button>
                  <Button
                    v-if="item.sync_status !== 'kept' && item.sync_status !== 'imported' && item.sync_status !== 'applied' && item.sync_status !== 'synced'"
                    size="sm"
                    variant="outline"
                    class="h-7 px-2 text-xs"
                    :disabled="actingId === item.id"
                    @click="keepFromLog(item.id)"
                  >
                    {{ t('admin.settings.notification.upstreamChanges.keepAction') }}
                  </Button>
                  <Button
                    v-if="item.sync_status === 'imported' || item.sync_status === 'applied' || item.sync_status === 'synced' || item.sync_status === 'unavailable_synced'"
                    size="sm"
                    variant="outline"
                    class="h-7 border-amber-500/40 px-2 text-xs text-amber-600 hover:bg-amber-500/10 dark:text-amber-300"
                    :disabled="actingId === item.id"
                    @click="rollbackFromLog(item.id)"
                  >
                    {{ t('admin.settings.notification.upstreamChanges.rollbackAction') }}
                  </Button>
                  <Button
                    v-if="!item.is_read"
                    size="sm"
                    variant="ghost"
                    class="h-7 px-2 text-xs"
                    @click="markRead([item.id])"
                  >
                    {{ t('admin.settings.notification.upstreamChanges.markRead') }}
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>

        <div v-if="pagination.total_page > 1" class="flex items-center justify-end gap-3 border-t border-border px-4 py-3 text-xs">
          <Button size="sm" variant="outline" :disabled="pagination.page <= 1" @click="changePage(pagination.page - 1)">
            {{ t('admin.settings.notification.logs.actions.prev') }}
          </Button>
          <span class="text-muted-foreground">{{ pagination.page }} / {{ pagination.total_page }}</span>
          <Button size="sm" variant="outline" :disabled="pagination.page >= pagination.total_page" @click="changePage(pagination.page + 1)">
            {{ t('admin.settings.notification.logs.actions.next') }}
          </Button>
        </div>
      </div>
    </template>

    <UpstreamChangeHistoryDialog v-model:open="historyDialogOpen" :log="selectedHistoryLog" />
  </div>
</template>
