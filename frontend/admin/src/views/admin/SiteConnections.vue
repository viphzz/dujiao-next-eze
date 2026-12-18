<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminMarkupPreviewResult, AdminPriceMarkupTier, AdminSiteConnection } from '@/api/types'
import IdCell from '@/components/IdCell.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogScrollContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import TableSkeleton from '@/components/TableSkeleton.vue'
import ListPagination from '@/components/ListPagination.vue'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { getLocalizedText } from '@/utils/format'
import { confirmAction } from '@/utils/confirm'
import { notifyError, notifySuccess } from '@/utils/notify'
import { useFormValidation, rules } from '@/composables/useFormValidation'

const { t } = useI18n()
const loading = ref(true)
const connections = ref<AdminSiteConnection[]>([])
const pagination = reactive({
  page: 1,
  page_size: 20,
  total: 0,
  total_page: 1,
})
const showModal = ref(false)
const isEditing = ref(false)
const editingId = ref<number | null>(null)
const pingingId = ref<number | null>(null)

const form = reactive({
  name: '',
  base_url: '',
  api_key: '',
  api_secret: '',
  protocol: 'dujiao-next',
  callback_url: '',
  retry_max: 3,
  retry_intervals: '30,60,120',
  exchange_rate: 1,
  price_markup_percent: 0,
  price_rounding_mode: 'none',
  auto_sync_price: 'false',
})
const reapplyingId = ref<number | null>(null)

interface TierFormRow {
  min_price: number | string
  max_price: number | string
  markup_percent: number | string
  rounding_mode: string
}

const priceMarkupTierRows = ref<TierFormRow[]>([])
const previewLoading = ref(false)
const previewResult = ref<AdminMarkupPreviewResult | null>(null)

const RECOMMENDED_TIERS: TierFormRow[] = [
  { min_price: 0, max_price: 2, markup_percent: 150, rounding_mode: 'ceil_int' },
  { min_price: 2, max_price: 5, markup_percent: 110, rounding_mode: 'ceil_tenth' },
  { min_price: 5, max_price: 10, markup_percent: 80, rounding_mode: 'ceil_tenth' },
  { min_price: 10, max_price: 20, markup_percent: 50, rounding_mode: 'ceil_int' },
  { min_price: 20, max_price: 50, markup_percent: 25, rounding_mode: 'ceil_int' },
  { min_price: 50, max_price: '', markup_percent: 18, rounding_mode: 'ceil_int' },
]

const resetPriceMarkupTiers = (tiers?: AdminPriceMarkupTier[] | null) => {
  previewResult.value = null
  priceMarkupTierRows.value = (tiers || []).map((tier) => ({
    min_price: tier.min_price ?? 0,
    max_price: tier.max_price != null ? tier.max_price : '',
    markup_percent: tier.markup_percent ?? 0,
    rounding_mode: tier.rounding_mode ? tier.rounding_mode : 'inherit',
  }))
}

const addPriceMarkupTier = () => {
  previewResult.value = null
  const last = priceMarkupTierRows.value[priceMarkupTierRows.value.length - 1]
  let nextMin = 0
  if (last) {
    const parsedMax = Number(last.max_price)
    nextMin = last.max_price !== '' && Number.isFinite(parsedMax) ? parsedMax : Number(last.min_price) || 0
  }
  priceMarkupTierRows.value.push({
    min_price: nextMin,
    max_price: '',
    markup_percent: 0,
    rounding_mode: 'inherit',
  })
}

const removePriceMarkupTier = (idx: number) => {
  previewResult.value = null
  priceMarkupTierRows.value.splice(idx, 1)
}

const applyRecommendedTiers = () => {
  previewResult.value = null
  priceMarkupTierRows.value = RECOMMENDED_TIERS.map((item) => ({ ...item }))
}

const clearPriceMarkupTiers = () => {
  previewResult.value = null
  priceMarkupTierRows.value = []
}

const calcApproxMargin = (markupRaw: number | string) => {
  const m = Number(markupRaw)
  if (!Number.isFinite(m) || m <= 0) return '0.0'
  return ((m / (100 + m)) * 100).toFixed(1)
}

const parseAndValidatePriceMarkupTiers = (): { tiers: AdminPriceMarkupTier[]; error: string | null } => {
  const parsed: AdminPriceMarkupTier[] = []
  for (let i = 0; i < priceMarkupTierRows.value.length; i++) {
    const row = priceMarkupTierRows.value[i]
    if (!row) continue
    const min = Number(row.min_price)
    const markup = Number(row.markup_percent)
    const hasMax = row.max_price !== '' && row.max_price !== null && row.max_price !== undefined
    const max = hasMax ? Number(row.max_price) : null
    if (!Number.isFinite(min) || min < 0 || !Number.isFinite(markup) || markup < 0 || (hasMax && !Number.isFinite(max))) {
      return { tiers: [], error: t('siteConnections.form.tierValidationInvalidNumber', { index: i + 1 }) }
    }
    if (max !== null && max <= min) {
      return { tiers: [], error: t('siteConnections.form.tierValidationMaxMustExceedMin', { index: i + 1 }) }
    }
    const rounding = row.rounding_mode && row.rounding_mode !== 'inherit' ? row.rounding_mode : undefined
    parsed.push({
      min_price: min,
      max_price: max,
      markup_percent: markup,
      ...(rounding ? { rounding_mode: rounding } : {}),
    })
  }
  const indexed = parsed.map((item, idx) => ({ item, origIndex: idx + 1 })).sort((a, b) => {
    if (a.item.min_price !== b.item.min_price) return a.item.min_price - b.item.min_price
    if (a.item.max_price == null) return 1
    if (b.item.max_price == null) return -1
    return a.item.max_price - b.item.max_price
  })
  for (let i = 1; i < indexed.length; i++) {
    const prev = indexed[i - 1]
    const curr = indexed[i]
    if (!prev || !curr) continue
    if (prev.item.max_price == null || prev.item.max_price > curr.item.min_price) {
      return {
        tiers: [],
        error: t('siteConnections.form.tierValidationOverlap', { a: prev.origIndex, b: curr.origIndex }),
      }
    }
  }
  return { tiers: indexed.map((entry) => entry.item), error: null }
}

const buildPriceMarkupTiers = () => parseAndValidatePriceMarkupTiers().tiers

// 按上游分类加价：键为上游分类 ID，值为输入框内容（空表示沿用默认加价）
interface UpstreamCategoryItem {
  id: number
  parent_id: number
  name: Record<string, string>
  sort_order: number
}
const categoryMarkupInputs = reactive<Record<string, number | string>>({})
const upstreamCategories = ref<UpstreamCategoryItem[]>([])
const loadingUpstreamCategories = ref(false)
const upstreamCategoriesLoaded = ref(false)
const upstreamCategoriesSupported = ref(true)

const resetCategoryMarkups = (source?: Record<string, number> | null) => {
  for (const key of Object.keys(categoryMarkupInputs)) delete categoryMarkupInputs[key]
  for (const [key, value] of Object.entries(source || {})) categoryMarkupInputs[key] = value
  upstreamCategories.value = []
  upstreamCategoriesLoaded.value = false
  upstreamCategoriesSupported.value = true
}

// 按父子关系展开成带缩进层级的列表，成环或父分类缺失的分类按顶层处理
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

const loadUpstreamCategories = async () => {
  if (!editingId.value) return
  loadingUpstreamCategories.value = true
  try {
    const res = await adminAPI.getUpstreamCategories({ connection_id: String(editingId.value) })
    const data = res.data.data as { supported?: boolean; categories?: UpstreamCategoryItem[] } | null
    upstreamCategoriesSupported.value = data?.supported ?? false
    upstreamCategories.value = data?.categories || []
    upstreamCategoriesLoaded.value = true
  } catch (err: any) {
    notifyError(err?.response?.data?.message || err?.message)
  } finally {
    loadingUpstreamCategories.value = false
  }
}

const isDidipifaProtocol = computed(() => form.protocol === 'didipifa')

const siteConnectionSchema = {
  name: [rules.required()],
  base_url: [rules.required(), rules.url()],
}
const { errors, validate, clearErrors } = useFormValidation(siteConnectionSchema)

const fetchConnections = async (page = 1) => {
  loading.value = true
  try {
    const res = await adminAPI.getSiteConnections({
      page,
      page_size: pagination.page_size,
    })
    connections.value = res.data.data || []
    const p = res.data.pagination
    if (p) {
      pagination.page = p.page
      pagination.page_size = p.page_size
      pagination.total = p.total
      pagination.total_page = p.total_page
    }
  } catch {
    connections.value = []
  } finally {
    loading.value = false
  }
}

const changePage = (page: number) => {
  if (page < 1 || page > pagination.total_page) return
  fetchConnections(page)
}

const pageSizeOptions = [10, 20, 50, 100]

const changePageSize = (size: number) => {
  if (size === pagination.page_size) return
  pagination.page_size = size
  fetchConnections(1)
}

const resetForm = () => {
  Object.assign(form, {
    name: '',
    base_url: '',
    api_key: '',
    api_secret: '',
    protocol: 'dujiao-next',
    callback_url: '',
    retry_max: 3,
    retry_intervals: '30,60,120',
    exchange_rate: 1,
    price_markup_percent: 0,
    price_rounding_mode: 'none',
    auto_sync_price: 'false',
  })
  resetCategoryMarkups()
  resetPriceMarkupTiers()
}

const openCreateModal = () => {
  isEditing.value = false
  editingId.value = null
  clearErrors()
  resetForm()
  showModal.value = true
}

const openEditModal = (conn: AdminSiteConnection) => {
  isEditing.value = true
  editingId.value = conn.id
  Object.assign(form, {
    name: conn.name || '',
    base_url: conn.base_url || '',
    api_key: conn.api_key || '',
    api_secret: conn.api_secret || '',
    protocol: conn.protocol || 'dujiao-next',
    callback_url: conn.callback_url || '',
    retry_max: conn.retry_max ?? 3,
    retry_intervals: (() => {
      const ri = conn.retry_intervals
      if (Array.isArray(ri)) return ri.join(',')
      if (typeof ri === 'string') {
        try {
          const parsed = JSON.parse(ri)
          if (Array.isArray(parsed)) return parsed.join(',')
        } catch { /* ignore */ }
        return ri
      }
      return '30,60,120'
    })(),
    exchange_rate: conn.exchange_rate ?? 1,
    price_markup_percent: conn.price_markup_percent ?? 0,
    price_rounding_mode: conn.price_rounding_mode || 'none',
    auto_sync_price: conn.auto_sync_price ? 'true' : 'false',
  })
  resetCategoryMarkups(conn.category_markups)
  resetPriceMarkupTiers(conn.price_markup_tiers)
  pricingSnapshot = pricingKey(buildPayload())
  showModal.value = true
}

const closeModal = () => {
  showModal.value = false
  clearErrors()
}

const buildPayload = () => {
  const intervals = form.retry_intervals
    .split(',')
    .map((s: string) => Number(s.trim()))
    .filter((n: number) => !Number.isNaN(n) && n > 0)
  return {
    name: form.name,
    base_url: form.base_url,
    api_key: form.api_key,
    api_secret: form.api_secret,
    protocol: form.protocol,
    callback_url: form.callback_url,
    retry_max: Number(form.retry_max) || 3,
    retry_intervals: JSON.stringify(intervals),
    exchange_rate: Number(form.exchange_rate) || 1,
    price_markup_percent: Number(form.price_markup_percent) || 0,
    price_rounding_mode: form.price_rounding_mode,
    auto_sync_price: form.auto_sync_price === 'true',
    category_markups: buildCategoryMarkups(),
    price_markup_tiers: buildPriceMarkupTiers(),
  }
}

// 空输入表示沿用默认加价，不写入；始终提交对象（可为空）以便清空已有配置。
//
// 只有「上游支持分类 + 确实拿到了分类列表」时才按已知分类过滤：
// 上游返回 supported=false 或空列表时，known 集合会是空的，一旦用来过滤就会把
// 已配置的加价全部丢掉，保存时被后端当成「清空」并触发重算。
const buildCategoryMarkups = () => {
  const canFilter = upstreamCategoriesLoaded.value &&
    upstreamCategoriesSupported.value &&
    upstreamCategories.value.length > 0
  const known = canFilter
    ? new Set(upstreamCategories.value.map((c) => String(c.id)))
    : null
  const result: Record<string, number> = {}
  for (const [key, value] of Object.entries(categoryMarkupInputs)) {
    if (known && !known.has(key)) continue
    if (value === '' || value === null || value === undefined) continue
    const n = Number(value)
    if (Number.isFinite(n) && n >= 0) result[key] = n
  }
  return result
}

// 定价相关字段的快照：只有它们变了，保存后才补一次完整重算，
// 否则只改名称/密钥也会把手动调过的售价全部覆盖。
let pricingSnapshot = ''
const pricingKey = (p: ReturnType<typeof buildPayload>) =>
  JSON.stringify([p.exchange_rate, p.price_markup_percent, p.price_rounding_mode, p.category_markups, p.price_markup_tiers])

const handlePreviewMarkup = async () => {
  if (!editingId.value) return
  const { tiers, error } = parseAndValidatePriceMarkupTiers()
  if (error) {
    notifyError(error)
    return
  }
  previewLoading.value = true
  try {
    const res = await adminAPI.previewConnectionMarkup(editingId.value, {
      exchange_rate: Number(form.exchange_rate) || 1,
      price_markup_percent: Number(form.price_markup_percent) || 0,
      price_rounding_mode: form.price_rounding_mode,
      category_markups: buildCategoryMarkups(),
      price_markup_tiers: tiers,
    })
    previewResult.value = (res.data?.data as AdminMarkupPreviewResult) || null
  } catch (err: any) {
    notifyError(err?.response?.data?.message || err?.message)
  } finally {
    previewLoading.value = false
  }
}

const handleSubmit = async () => {
  if (!validate({ ...form } as Record<string, unknown>)) return
  const tierCheck = parseAndValidatePriceMarkupTiers()
  if (tierCheck.error) {
    notifyError(tierCheck.error)
    return
  }
  if (!isDidipifaProtocol.value && !form.api_key.trim()) {
    errors.api_key = 'This field is required'
    return
  }
  if (isDidipifaProtocol.value && !isEditing.value && !form.api_secret.trim()) {
    errors.api_secret = 'This field is required'
    return
  }
  try {
    const payload = buildPayload()
    if (isDidipifaProtocol.value && !payload.api_key?.trim()) {
      payload.api_key = 'bearer'
    }
    let savedId = editingId.value
    if (isEditing.value && editingId.value) {
      await adminAPI.updateSiteConnection(editingId.value, payload)
    } else {
      const res = await adminAPI.createSiteConnection(payload)
      savedId = (res.data?.data as { id?: number } | undefined)?.id ?? null
    }
    closeModal()
    fetchConnections(isEditing.value ? pagination.page : 1)

    // 保存时后端只按本地已知分类 ID 重算，继承父分类、分类未配置和分类 ID 还是 0 的
    // 旧映射会被跳过。这里补一次完整重算（会拉分类树），否则页面显示成功但价格没变。
    const pricingChanged = !isEditing.value || pricingKey(payload) !== pricingSnapshot
    if (savedId && pricingChanged && Object.keys(payload.category_markups ?? {}).length > 0) {
      try {
        const res = await adminAPI.reapplyConnectionMarkup(savedId)
        const count = (res.data?.data as { updated_products?: number } | undefined)?.updated_products ?? 0
        notifySuccess(t('siteConnections.reapplyMarkup.success', { count }))
      } catch (err: any) {
        // 连接本身已保存成功，这里只提示重算失败，避免让人以为保存没生效。
        notifyError(t('siteConnections.reapplyMarkup.autoFailed') + ': ' + (err?.response?.data?.message || err?.message || ''))
      }
    } else {
      notifySuccess()
    }
  } catch (err: any) {
    notifyError(err?.response?.data?.message || err?.message)
  }
}

const handlePing = async (conn: AdminSiteConnection) => {
  pingingId.value = conn.id
  try {
    await adminAPI.pingSiteConnection(conn.id)
    notifySuccess(t('siteConnections.ping.success'))
    fetchConnections(pagination.page)
  } catch (err: any) {
    notifyError(t('siteConnections.ping.failed') + ': ' + (err?.response?.data?.message || err?.message || ''))
  } finally {
    pingingId.value = null
  }
}

const handleToggleStatus = async (conn: AdminSiteConnection) => {
  const nextStatus = conn.status === 'active' ? 'disabled' : 'active'
  try {
    await adminAPI.updateSiteConnectionStatus(conn.id, { status: nextStatus })
    fetchConnections(pagination.page)
    notifySuccess()
  } catch (err: any) {
    notifyError(err?.response?.data?.message || err?.message)
  }
}

const handleDelete = async (conn: AdminSiteConnection) => {
  const confirmed = await confirmAction({
    description: t('siteConnections.delete.confirm', { name: conn.name || '#' + conn.id }),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!confirmed) return
  try {
    await adminAPI.deleteSiteConnection(conn.id)
    fetchConnections(pagination.page)
    notifySuccess()
  } catch (err: any) {
    notifyError(err?.response?.data?.message || err?.message)
  }
}

const handleReapplyMarkup = async (conn: AdminSiteConnection) => {
  const confirmed = await confirmAction({
    description: t('siteConnections.reapplyMarkup.confirm', { name: conn.name || '#' + conn.id }),
    confirmText: t('siteConnections.actions.reapplyMarkup'),
  })
  if (!confirmed) return
  reapplyingId.value = conn.id
  try {
    const res = await adminAPI.reapplyConnectionMarkup(conn.id)
    const count = (res.data?.data as Record<string, number>)?.updated_products ?? 0
    notifySuccess(t('siteConnections.reapplyMarkup.success', { count }))
  } catch (err: any) {
    notifyError(err?.response?.data?.message || err?.message)
  } finally {
    reapplyingId.value = null
  }
}

const statusBadgeClass = (status?: string) => {
  switch (status) {
    case 'active':
      return 'text-emerald-700 border-emerald-200 bg-emerald-50'
    case 'pending':
      return 'text-yellow-700 border-yellow-200 bg-yellow-50'
    default:
      return 'text-muted-foreground border-border bg-muted/30'
  }
}

const statusLabel = (status?: string) => {
  const key = `siteConnections.status.${status}`
  const translated = t(key)
  return translated !== key ? translated : status
}

const formatTime = (raw?: string) => {
  if (!raw) return '-'
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleString()
}

onMounted(() => {
  fetchConnections()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <h1 class="text-2xl font-semibold">{{ t('siteConnections.title') }}</h1>
      <Button class="w-full sm:w-auto" @click="openCreateModal">{{ t('siteConnections.createButton') }}</Button>
    </div>

    <div class="rounded-xl border border-border bg-card overflow-x-auto">
      <Table class="min-w-[900px]">
        <TableHeader class="border-b border-border bg-muted/40 text-xs uppercase text-muted-foreground">
          <TableRow>
            <TableHead class="px-6 py-3">{{ t('siteConnections.columns.id') }}</TableHead>
            <TableHead class="min-w-[160px] px-6 py-3">{{ t('siteConnections.columns.name') }}</TableHead>
            <TableHead class="min-w-[200px] px-6 py-3">{{ t('siteConnections.columns.baseUrl') }}</TableHead>
            <TableHead class="min-w-[80px] px-6 py-3">{{ t('siteConnections.columns.protocol') }}</TableHead>
            <TableHead class="min-w-[80px] px-6 py-3">{{ t('siteConnections.columns.markup') }}</TableHead>
            <TableHead class="min-w-[90px] px-6 py-3">{{ t('siteConnections.columns.status') }}</TableHead>
            <TableHead class="min-w-[80px] px-6 py-3">{{ t('siteConnections.columns.lastPing') }}</TableHead>
            <TableHead class="min-w-[200px] px-6 py-3 text-right">{{ t('siteConnections.columns.actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="divide-y divide-border">
          <TableRow v-if="loading">
            <TableCell :colspan="8" class="p-0">
              <TableSkeleton :columns="8" :rows="5" />
            </TableCell>
          </TableRow>
          <TableRow v-else-if="connections.length === 0">
            <TableCell colspan="8" class="px-6 py-8 text-center text-muted-foreground">{{ t('siteConnections.empty') }}</TableCell>
          </TableRow>
          <TableRow v-for="conn in connections" :key="conn.id" class="hover:bg-muted/30">
            <TableCell class="px-6 py-4">
              <IdCell :value="conn.id" />
            </TableCell>
            <TableCell class="min-w-[160px] px-6 py-4 font-medium text-foreground break-words">{{ conn.name }}</TableCell>
            <TableCell class="min-w-[200px] px-6 py-4 text-xs text-muted-foreground font-mono break-all">{{ conn.base_url }}</TableCell>
            <TableCell class="min-w-[80px] px-6 py-4 text-xs text-muted-foreground break-words">{{ conn.protocol }}</TableCell>
            <TableCell class="min-w-[80px] px-6 py-4 text-xs text-muted-foreground">
              <div class="flex flex-wrap gap-1">
                <span v-if="conn.price_markup_tiers && conn.price_markup_tiers.length > 0" class="inline-flex rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-xs text-emerald-700">
                  {{ t('siteConnections.form.tieredBadge', { count: conn.price_markup_tiers.length }) }}
                </span>
                <span v-if="conn.price_markup_percent && Number(conn.price_markup_percent) !== 0" class="inline-flex rounded-full border border-blue-200 bg-blue-50 px-2 py-0.5 text-xs text-blue-700">
                  +{{ conn.price_markup_percent }}%
                </span>
                <span v-if="(!conn.price_markup_tiers || conn.price_markup_tiers.length === 0) && (!conn.price_markup_percent || Number(conn.price_markup_percent) === 0)" class="text-muted-foreground">-</span>
              </div>
            </TableCell>
            <TableCell class="min-w-[90px] px-6 py-4">
              <span
                class="inline-flex rounded-full border px-2.5 py-1 text-xs"
                :class="statusBadgeClass(conn.status)"
              >
                {{ statusLabel(conn.status) }}
              </span>
            </TableCell>
            <TableCell class="min-w-[80px] px-6 py-4 text-xs text-muted-foreground">{{ formatTime(conn.last_ping_at) }}</TableCell>
            <TableCell class="min-w-[160px] px-6 py-4 text-right">
              <div class="flex flex-wrap items-center justify-end gap-2">
                <Button size="sm" variant="outline" @click="openEditModal(conn)">{{ t('admin.common.edit') }}</Button>
                <Button
                  size="sm"
                  variant="outline"
                  :disabled="pingingId === conn.id"
                  @click="handlePing(conn)"
                >
                  {{ pingingId === conn.id ? t('siteConnections.ping.loading') : 'Ping' }}
                </Button>
                <Button
                  v-if="(conn.price_markup_percent && Number(conn.price_markup_percent) !== 0) || (conn.exchange_rate != null && Number(conn.exchange_rate) !== 1) || (conn.price_markup_tiers && conn.price_markup_tiers.length > 0) || (conn.category_markups && Object.keys(conn.category_markups).length > 0)"
                  size="sm"
                  variant="outline"
                  :disabled="reapplyingId === conn.id"
                  @click="handleReapplyMarkup(conn)"
                >
                  {{ reapplyingId === conn.id ? '...' : t('siteConnections.actions.reapplyMarkup') }}
                </Button>
                <Button size="sm" variant="outline" @click="handleToggleStatus(conn)">
                  {{ conn.status === 'active' ? t('siteConnections.actions.disable') : t('siteConnections.actions.enable') }}
                </Button>
                <Button size="sm" variant="destructive" @click="handleDelete(conn)">{{ t('admin.common.delete') }}</Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>

      <ListPagination
        :page="pagination.page"
        :total-page="pagination.total_page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        :page-size-options="pageSizeOptions"
        @change-page="changePage"
        @change-page-size="changePageSize"
      />
    </div>

    <Dialog v-model:open="showModal" @update:open="(value: boolean) => { if (!value) closeModal() }">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-3xl p-4 sm:p-6" @interact-outside="(e: Event) => e.preventDefault()">
        <DialogHeader>
          <DialogTitle>{{ isEditing ? t('siteConnections.editTitle') : t('siteConnections.createTitle') }}</DialogTitle>
        </DialogHeader>

        <form class="space-y-6" @submit.prevent="handleSubmit">
          <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.name') }}</label>
              <Input v-model="form.name" required :placeholder="t('siteConnections.form.namePlaceholder')" />
              <p v-if="errors.name" class="text-xs text-destructive mt-1">{{ errors.name }}</p>
            </div>
            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.protocol') }}</label>
              <Select v-model="form.protocol">
                <SelectTrigger class="h-9 w-full">
                  <SelectValue :placeholder="t('siteConnections.form.protocolPlaceholder')" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="dujiao-next">{{ t('siteConnections.form.protocolDujiaoNext') }}</SelectItem>
                  <SelectItem value="didipifa">{{ t('siteConnections.form.protocolDidipifa') }}</SelectItem>
                </SelectContent>
              </Select>
              <p v-if="isDidipifaProtocol" class="mt-1 text-xs text-muted-foreground">
                {{ t('siteConnections.form.didipifaHint') }}
              </p>
            </div>
            <div class="md:col-span-2">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.baseUrl') }}</label>
              <Input
                v-model="form.base_url"
                required
                :placeholder="isDidipifaProtocol ? t('siteConnections.form.baseUrlDidipifaPlaceholder') : t('siteConnections.form.baseUrlPlaceholder')"
              />
              <p v-if="errors.base_url" class="text-xs text-destructive mt-1">{{ errors.base_url }}</p>
            </div>
            <div v-if="!isDidipifaProtocol">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.apiKey') }}</label>
              <Input v-model="form.api_key" :placeholder="t('siteConnections.form.apiKeyPlaceholder')" />
              <p v-if="errors.api_key" class="text-xs text-destructive mt-1">{{ errors.api_key }}</p>
            </div>
            <div :class="isDidipifaProtocol ? 'md:col-span-2' : ''">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
                {{ isDidipifaProtocol ? t('siteConnections.form.apiToken') : t('siteConnections.form.apiSecret') }}
              </label>
              <Input
                v-model="form.api_secret"
                type="password"
                :placeholder="
                  isDidipifaProtocol
                    ? (isEditing ? t('siteConnections.form.apiTokenEditPlaceholder') : t('siteConnections.form.apiTokenPlaceholder'))
                    : t('siteConnections.form.apiSecretPlaceholder')
                "
              />
              <p v-if="errors.api_secret" class="text-xs text-destructive mt-1">{{ errors.api_secret }}</p>
            </div>
            <div v-if="!isDidipifaProtocol">
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.callbackUrl') }}</label>
              <Input v-model="form.callback_url" :placeholder="t('siteConnections.form.callbackUrlPlaceholder')" />
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.retryMax') }}</label>
              <Input v-model.number="form.retry_max" type="number" min="0" placeholder="3" />
            </div>
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.retryIntervals') }}</label>
              <Input v-model="form.retry_intervals" placeholder="30,60,120" />
            </div>
          </div>

          <div class="border-t border-border pt-4">
            <h3 class="mb-3 text-sm font-medium text-foreground">{{ t('siteConnections.form.markupSection') }}</h3>
            <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
              <div>
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.exchangeRate') }}</label>
                <Input v-model.number="form.exchange_rate" type="number" step="0.000001" min="0" placeholder="1" />
                <p class="mt-1 text-xs text-muted-foreground">{{ t('siteConnections.form.exchangeRateHint') }}</p>
              </div>
              <div>
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.priceMarkupPercent') }}</label>
                <div class="relative">
                  <Input v-model.number="form.price_markup_percent" type="number" step="0.01" min="0" placeholder="0" />
                  <span class="absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">%</span>
                </div>
                <p class="mt-1 text-xs text-muted-foreground">{{ t('siteConnections.form.priceMarkupPercentHint') }}</p>
              </div>
              <div>
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.priceRoundingMode') }}</label>
                <Select v-model="form.price_rounding_mode">
                  <SelectTrigger class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">{{ t('siteConnections.form.roundingNone') }}</SelectItem>
                    <SelectItem value="ceil_int">{{ t('siteConnections.form.roundingCeilInt') }}</SelectItem>
                    <SelectItem value="ceil_tenth">{{ t('siteConnections.form.roundingCeilTenth') }}</SelectItem>
                    <SelectItem value="ceil_5">{{ t('siteConnections.form.roundingCeil5') }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div>
                <label class="mb-1.5 block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.autoSyncPrice') }}</label>
                <Select v-model="form.auto_sync_price">
                  <SelectTrigger class="h-9 w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="false">{{ t('admin.common.no') }}</SelectItem>
                    <SelectItem value="true">{{ t('admin.common.yes') }}</SelectItem>
                  </SelectContent>
                </Select>
                <p class="mt-1 text-xs text-muted-foreground">{{ t('siteConnections.form.autoSyncPriceHint') }}</p>
              </div>
            </div>

            <div class="mt-5 rounded-lg border border-border bg-muted/20 p-3 space-y-3">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <label class="block text-xs font-medium text-foreground">{{ t('siteConnections.form.priceMarkupTiers') }}</label>
                <div class="flex flex-wrap items-center gap-1.5">
                  <Button type="button" variant="outline" size="sm" class="h-7 text-xs" @click="applyRecommendedTiers">
                    {{ t('siteConnections.form.tierPresetRecommended') }}
                  </Button>
                  <Button type="button" variant="outline" size="sm" class="h-7 text-xs" @click="addPriceMarkupTier">
                    {{ t('siteConnections.form.tierAdd') }}
                  </Button>
                  <Button v-if="priceMarkupTierRows.length > 0" type="button" variant="ghost" size="sm" class="h-7 text-xs" @click="clearPriceMarkupTiers">
                    {{ t('siteConnections.form.tierClear') }}
                  </Button>
                  <Button v-if="isEditing" type="button" variant="secondary" size="sm" class="h-7 text-xs" :disabled="previewLoading" @click="handlePreviewMarkup">
                    {{ previewLoading ? t('siteConnections.form.previewMarkupLoading') : t('siteConnections.form.previewMarkup') }}
                  </Button>
                </div>
              </div>
              <p class="text-xs text-muted-foreground">{{ t('siteConnections.form.priceMarkupTiersHint') }}</p>

              <p v-if="priceMarkupTierRows.length === 0" class="rounded-md border border-dashed border-border px-3 py-2 text-xs text-muted-foreground">
                {{ t('siteConnections.form.tierEmpty') }}
              </p>

              <div v-else class="space-y-2">
                <div class="hidden sm:grid sm:grid-cols-12 sm:gap-2 px-1 text-[11px] font-medium text-muted-foreground">
                  <div class="col-span-2">{{ t('siteConnections.form.tierMinPrice') }}</div>
                  <div class="col-span-3">{{ t('siteConnections.form.tierMaxPrice') }}</div>
                  <div class="col-span-3">{{ t('siteConnections.form.tierMarkupPercent') }}</div>
                  <div class="col-span-3">{{ t('siteConnections.form.tierRoundingMode') }}</div>
                  <div class="col-span-1"></div>
                </div>
                <div
                  v-for="(tier, idx) in priceMarkupTierRows"
                  :key="idx"
                  class="grid grid-cols-1 gap-2 rounded-md border border-border bg-background p-2 sm:grid-cols-12 sm:items-center sm:border-0 sm:bg-transparent sm:p-0"
                >
                  <div class="sm:col-span-2">
                    <Input v-model="tier.min_price" type="number" step="0.01" min="0" class="h-8 text-xs" />
                  </div>
                  <div class="sm:col-span-3">
                    <Input
                      v-model="tier.max_price"
                      type="number"
                      step="0.01"
                      min="0"
                      class="h-8 text-xs"
                      :placeholder="t('siteConnections.form.tierUnlimited')"
                    />
                  </div>
                  <div class="sm:col-span-3 flex items-center gap-1.5">
                    <div class="relative flex-1">
                      <Input v-model="tier.markup_percent" type="number" step="0.01" min="0" class="h-8 pr-6 text-xs" />
                      <span class="absolute right-2 top-1/2 -translate-y-1/2 text-[11px] text-muted-foreground">%</span>
                    </div>
                    <span class="shrink-0 text-[11px] text-emerald-600 font-mono">
                      {{ t('siteConnections.form.tierMarginApprox', { rate: calcApproxMargin(tier.markup_percent) }) }}
                    </span>
                  </div>
                  <div class="sm:col-span-3">
                    <Select v-model="tier.rounding_mode">
                      <SelectTrigger class="h-8 text-xs">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="inherit">{{ t('siteConnections.form.roundingInherit') }}</SelectItem>
                        <SelectItem value="none">{{ t('siteConnections.form.roundingNone') }}</SelectItem>
                        <SelectItem value="ceil_int">{{ t('siteConnections.form.roundingCeilInt') }}</SelectItem>
                        <SelectItem value="ceil_tenth">{{ t('siteConnections.form.roundingCeilTenth') }}</SelectItem>
                        <SelectItem value="ceil_5">{{ t('siteConnections.form.roundingCeil5') }}</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <div class="sm:col-span-1 text-right">
                    <Button type="button" variant="ghost" size="sm" class="h-8 px-2 text-xs text-destructive" @click="removePriceMarkupTier(idx)">
                      ×
                    </Button>
                  </div>
                </div>
              </div>

              <div v-if="previewResult" class="mt-3 space-y-2 border-t border-border pt-3">
                <div class="flex flex-wrap items-center gap-2 text-xs">
                  <span class="rounded-md bg-muted px-2 py-0.5 font-medium">{{ t('siteConnections.form.previewTotal', { count: previewResult.total_skus }) }}</span>
                  <span class="rounded-md bg-emerald-500/10 px-2 py-0.5 text-emerald-600">{{ t('siteConnections.form.previewIncreased', { count: previewResult.increased_count }) }}</span>
                  <span class="rounded-md bg-amber-500/10 px-2 py-0.5 text-amber-600">{{ t('siteConnections.form.previewDecreased', { count: previewResult.decreased_count }) }}</span>
                  <span class="rounded-md bg-muted px-2 py-0.5 text-muted-foreground">{{ t('siteConnections.form.previewUnchanged', { count: previewResult.unchanged_count }) }}</span>
                </div>
                <div v-if="previewResult.items.length === 0" class="py-3 text-center text-xs text-muted-foreground">
                  {{ t('siteConnections.form.previewEmpty') }}
                </div>
                <div v-else class="max-h-72 overflow-auto rounded-md border border-border bg-background">
                  <table class="w-full text-left text-xs">
                    <thead class="sticky top-0 border-b border-border bg-muted/90 text-[11px] text-muted-foreground">
                      <tr>
                        <th class="px-2.5 py-1.5">{{ t('siteConnections.form.previewColProduct') }}</th>
                        <th class="px-2 py-1.5">{{ t('siteConnections.form.previewColCost') }}</th>
                        <th class="px-2 py-1.5">{{ t('siteConnections.form.previewColRule') }}</th>
                        <th class="px-2 py-1.5">{{ t('siteConnections.form.previewColPrice') }}</th>
                        <th class="px-2.5 py-1.5 text-right">{{ t('siteConnections.form.previewColMargin') }}</th>
                      </tr>
                    </thead>
                    <tbody class="divide-y divide-border">
                      <tr v-for="item in previewResult.items" :key="`${item.product_id}-${item.sku_id}`" class="hover:bg-muted/30">
                        <td class="px-2.5 py-1.5 max-w-[220px] truncate" :title="item.product_title">
                          <span class="font-mono text-[11px] text-muted-foreground">#{{ item.product_id }}</span>
                          {{ item.product_title }}
                        </td>
                        <td class="px-2 py-1.5 font-mono">{{ item.cost_price.toFixed(2) }}</td>
                        <td class="px-2 py-1.5 font-mono text-[11px]">{{ item.rule_source }} (+{{ item.markup_percent }}%)</td>
                        <td class="px-2 py-1.5 font-mono">
                          <span class="text-muted-foreground">{{ item.current_price.toFixed(2) }}</span>
                          →
                          <span :class="item.price_diff > 0 ? 'text-emerald-600 font-semibold' : item.price_diff < 0 ? 'text-amber-600 font-semibold' : ''">
                            {{ item.new_price.toFixed(2) }}
                          </span>
                        </td>
                        <td class="px-2.5 py-1.5 text-right font-mono">{{ item.new_margin_percent.toFixed(1) }}%</td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </div>

            <div class="mt-4">
              <div class="flex items-center justify-between gap-2">
                <label class="block text-xs font-medium text-muted-foreground">{{ t('siteConnections.form.categoryMarkups') }}</label>
                <Button
                  v-if="isEditing"
                  type="button"
                  variant="outline"
                  size="sm"
                  class="h-7 text-xs"
                  :disabled="loadingUpstreamCategories"
                  @click="loadUpstreamCategories"
                >{{ upstreamCategoriesLoaded ? t('siteConnections.form.categoryMarkupsReload') : t('siteConnections.form.categoryMarkupsLoad') }}</Button>
              </div>
              <p class="mt-1 text-xs text-muted-foreground">{{ t('siteConnections.form.categoryMarkupsHint') }}</p>
              <p v-if="!isEditing" class="mt-2 text-xs text-amber-600">{{ t('siteConnections.form.categoryMarkupsSaveFirst') }}</p>
              <p v-else-if="upstreamCategoriesLoaded && !upstreamCategoriesSupported" class="mt-2 text-xs text-amber-600">{{ t('siteConnections.form.categoryMarkupsUnsupported') }}</p>
              <p v-else-if="upstreamCategoriesLoaded && categoryRows.length === 0" class="mt-2 text-xs text-muted-foreground">{{ t('siteConnections.form.categoryMarkupsEmpty') }}</p>
              <div v-else-if="categoryRows.length > 0" class="mt-2 max-h-64 divide-y divide-border overflow-y-auto rounded-lg border border-border">
                <div v-for="row in categoryRows" :key="row.category.id" class="flex items-center gap-3 px-3 py-2">
                  <span class="min-w-0 flex-1 truncate text-sm text-foreground" :style="{ paddingLeft: `${row.depth * 16}px` }">{{ getLocalizedText(row.category.name) }}</span>
                  <div class="relative w-32 shrink-0">
                    <Input
                      v-model.number="categoryMarkupInputs[String(row.category.id)]"
                      type="number"
                      step="0.01"
                      min="0"
                      :placeholder="t('siteConnections.form.categoryMarkupsDefaultPlaceholder')"
                    />
                    <span class="absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">%</span>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="flex flex-col-reverse gap-3 border-t border-border pt-6 sm:flex-row sm:justify-end">
            <Button type="button" variant="outline" class="w-full sm:w-auto" @click="closeModal">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" class="w-full sm:w-auto">{{ isEditing ? t('admin.common.save') : t('admin.common.create') }}</Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
