<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, Play, Save, ShieldAlert } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { confirmAction } from '@/utils/confirm'
import { notifyError, notifySuccess } from '@/utils/notify'

interface SyncRuleItem {
  product_id: number
  product_title: string
  sku_id: number
  sku_code: string
  sku_name: string
  enabled: boolean
  provider: string
  country: string
  plan_key: string
  tax_mode: string
  markup_percent: number
  round_step: number
  current_cost: number
  current_retail: number
  source_currency?: string
  source_amount?: number
  source_cny?: number
  fx_rate?: number
  new_cost?: number
  new_retail?: number
  retail_diff?: number
  retail_diff_percent?: number
  margin_percent?: number
  internal_ref_price?: number
  status?: string
  reason?: string
}

interface CountryOption {
  code: string
  label: string
}

const { t } = useI18n()

const loading = ref(false)
const saving = ref(false)
const previewing = ref(false)
const syncing = ref(false)

const form = reactive({
  enabled: false,
  interval_hours: 6,
  fixed_cost_add: 5,
  safety_guard_enabled: true,
  max_change_percent: 25,
  min_diff_amount: 2,
  min_diff_percent: 2,
  notify_feishu: true,
  last_sync_at: '',
})

const items = ref<SyncRuleItem[]>([])
const countryOptions = ref<CountryOption[]>([])
const previewMeta = ref<{
  previewed_at?: string
  fx_rates?: Record<string, number>
  summary?: {
    total: number
    updated: number
    will_update: number
    cost_only?: number
    unchanged: number
    circuit_breaker: number
    disabled: number
    errors: number
  }
} | null>(null)

const providerLabel = (provider: string) => {
  switch ((provider || '').toLowerCase()) {
    case 'openai': return 'ChatGPT'
    case 'claude': return 'Claude'
    case 'grok': return 'Grok'
    case 'gemini': return 'Gemini'
    default: return provider
  }
}

const statusBadgeClass = (status?: string) => {
  switch (status) {
    case 'will_update':
      return 'bg-blue-100 text-blue-800 dark:bg-blue-900/40 dark:text-blue-200'
    case 'updated':
      return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-200'
    case 'cost_only':
      return 'bg-sky-100 text-sky-800 dark:bg-sky-900/40 dark:text-sky-200'
    case 'circuit_breaker':
      return 'bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-200'
    case 'error':
      return 'bg-rose-100 text-rose-800 dark:bg-rose-900/40 dark:text-rose-200'
    case 'disabled':
      return 'bg-muted text-muted-foreground'
    default:
      return 'bg-muted text-muted-foreground'
  }
}

const statusLabel = (status?: string) => {
  if (!status) return '-'
  const key = `admin.channelPriceSync.status.${status}`
  const translated = t(key)
  return translated === key ? status : translated
}

const formatLastSync = computed(() => {
  if (!form.last_sync_at) return t('admin.channelPriceSync.neverSynced')
  const dt = new Date(form.last_sync_at)
  return Number.isNaN(dt.getTime()) ? form.last_sync_at : dt.toLocaleString()
})

const buildPayload = () => ({
  enabled: form.enabled,
  interval_hours: Number(form.interval_hours) || 6,
  fixed_cost_add: Number(form.fixed_cost_add) || 0,
  safety_guard_enabled: form.safety_guard_enabled,
  max_change_percent: Number(form.max_change_percent) || 25,
  min_diff_amount: Number(form.min_diff_amount) || 0,
  min_diff_percent: Number(form.min_diff_percent) || 0,
  notify_feishu: form.notify_feishu,
  last_sync_at: form.last_sync_at,
  rules: items.value.map((item) => ({
    product_id: item.product_id,
    sku_id: item.sku_id,
    sku_code: item.sku_code,
    enabled: item.enabled,
    provider: item.provider,
    country: item.country,
    plan_key: item.plan_key,
    tax_mode: item.tax_mode || 'exclusive',
    markup_percent: Number(item.markup_percent) || 0,
    round_step: Number(item.round_step) || 5,
  })),
})

const applyConfigView = (data: Record<string, unknown> | undefined) => {
  if (!data) return
  const cfg = (data.config || {}) as Record<string, unknown>
  form.enabled = !!cfg.enabled
  form.interval_hours = Number(cfg.interval_hours ?? 6)
  form.fixed_cost_add = Number(cfg.fixed_cost_add ?? 5)
  form.safety_guard_enabled = cfg.safety_guard_enabled != null ? !!cfg.safety_guard_enabled : true
  form.max_change_percent = Number(cfg.max_change_percent ?? 25)
  form.min_diff_amount = Number(cfg.min_diff_amount ?? 2)
  form.min_diff_percent = Number(cfg.min_diff_percent ?? 2)
  form.notify_feishu = cfg.notify_feishu != null ? !!cfg.notify_feishu : true
  form.last_sync_at = String(cfg.last_sync_at ?? '')
  items.value = Array.isArray(data.items) ? (data.items as SyncRuleItem[]) : []
  countryOptions.value = Array.isArray(data.country_options) ? (data.country_options as CountryOption[]) : []
}

const applyPreviewResult = (resData: Record<string, unknown> | undefined) => {
  if (!resData) return
  if (Array.isArray(resData.items)) {
    items.value = resData.items as SyncRuleItem[]
  }
  if (resData.last_sync_at) {
    form.last_sync_at = String(resData.last_sync_at)
  }
  previewMeta.value = {
    previewed_at: resData.previewed_at ? String(resData.previewed_at) : undefined,
    fx_rates: (resData.fx_rates || undefined) as Record<string, number> | undefined,
    summary: (resData.summary || undefined) as NonNullable<typeof previewMeta.value>['summary'],
  }
}

const loadConfig = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getChannelPriceSync()
    applyConfigView(res.data?.data as Record<string, unknown> | undefined)
  } catch (err) {
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) notifyError(known?.message || t('admin.channelPriceSync.loadFailed'))
  } finally {
    loading.value = false
  }
}

const saveConfig = async () => {
  saving.value = true
  try {
    const res = await adminAPI.updateChannelPriceSync(buildPayload())
    applyConfigView(res.data?.data as Record<string, unknown> | undefined)
    notifySuccess(t('admin.settings.alerts.saveSuccess'))
  } catch (err) {
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) notifyError(known?.message || t('admin.settings.alerts.saveFailed'))
  } finally {
    saving.value = false
  }
}

const runPreview = async () => {
  previewing.value = true
  try {
    const res = await adminAPI.previewChannelPriceSync(buildPayload())
    applyPreviewResult(res.data?.data as Record<string, unknown> | undefined)
    notifySuccess(t('admin.channelPriceSync.previewSuccess'))
  } catch (err) {
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) notifyError(known?.message || t('admin.channelPriceSync.previewFailed'))
  } finally {
    previewing.value = false
  }
}

const runSyncNow = async (ignoreDebounce = false) => {
  if (ignoreDebounce) {
    const confirmed = await confirmAction({
      description: t('admin.channelPriceSync.forceRunConfirm'),
      confirmText: t('admin.channelPriceSync.forceRunBtn'),
    })
    if (!confirmed) return
  }
  syncing.value = true
  try {
    await adminAPI.updateChannelPriceSync(buildPayload())
    const res = await adminAPI.runChannelPriceSync({ ignore_debounce: ignoreDebounce })
    const data = res.data?.data as Record<string, unknown> | undefined
    applyPreviewResult(data)
    const updatedCount = Number((data?.summary as Record<string, unknown> | undefined)?.updated ?? 0)
    notifySuccess(t('admin.channelPriceSync.runSuccess', { count: updatedCount }))
    await loadConfig()
    applyPreviewResult(data)
  } catch (err) {
    const known = err as Error & { __notified?: boolean }
    if (!known?.__notified) notifyError(known?.message || t('admin.channelPriceSync.runFailed'))
  } finally {
    syncing.value = false
  }
}

onMounted(loadConfig)
</script>

<template>
  <div class="space-y-6" :class="{ 'pointer-events-none opacity-60': loading }">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('admin.channelPriceSync.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('admin.channelPriceSync.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="outline" :disabled="previewing || syncing" @click="runPreview">
          <RefreshCw class="mr-1.5 h-4 w-4" :class="{ 'animate-spin': previewing }" />
          {{ previewing ? t('admin.channelPriceSync.previewing') : t('admin.channelPriceSync.previewBtn') }}
        </Button>
        <Button size="sm" variant="outline" :disabled="saving || syncing" @click="saveConfig">
          <Save class="mr-1.5 h-4 w-4" />
          {{ saving ? t('admin.settings.actions.saving') : t('admin.settings.actions.save') }}
        </Button>
        <Button size="sm" variant="outline" :disabled="syncing || previewing" @click="runSyncNow(true)">
          {{ t('admin.channelPriceSync.forceRunBtn') }}
        </Button>
        <Button size="sm" :disabled="syncing || previewing" @click="runSyncNow(false)">
          <Play class="mr-1.5 h-4 w-4" />
          {{ syncing ? t('admin.channelPriceSync.running') : t('admin.channelPriceSync.runBtn') }}
        </Button>
      </div>
    </div>

    <section class="rounded-xl border bg-card p-5 space-y-5">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between border-b pb-4">
        <div class="flex items-center gap-3">
          <Switch v-model="form.enabled" />
          <div>
            <div class="font-medium text-sm">{{ t('admin.channelPriceSync.enabledLabel') }}</div>
            <div class="text-xs text-muted-foreground">{{ t('admin.channelPriceSync.lastSyncLabel') }}: {{ formatLastSync }}</div>
          </div>
        </div>
        <div class="flex items-center gap-3">
          <Switch v-model="form.notify_feishu" />
          <span class="text-xs text-muted-foreground">{{ t('admin.channelPriceSync.notifyFeishu') }}</span>
        </div>
      </div>

      <div class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-6">
        <div class="space-y-1.5">
          <Label>{{ t('admin.channelPriceSync.intervalHours') }}</Label>
          <Input v-model.number="form.interval_hours" type="number" min="1" max="168" />
        </div>
        <div class="space-y-1.5">
          <Label>{{ t('admin.channelPriceSync.fixedCostAdd') }}</Label>
          <Input v-model.number="form.fixed_cost_add" type="number" min="0" max="10000" step="0.5" />
        </div>
        <div class="space-y-1.5">
          <Label class="flex items-center gap-2">
            <ShieldAlert class="h-3.5 w-3.5 text-amber-500" />
            {{ t('admin.channelPriceSync.safetyGuard') }}
          </Label>
          <div class="flex h-9 items-center gap-2 rounded-md border px-3">
            <Switch v-model="form.safety_guard_enabled" />
            <span class="text-xs text-muted-foreground">{{ form.safety_guard_enabled ? t('admin.common.enabled') : t('admin.common.disabled') }}</span>
          </div>
        </div>
        <div class="space-y-1.5">
          <Label>{{ t('admin.channelPriceSync.maxChangePercent') }}</Label>
          <Input v-model.number="form.max_change_percent" type="number" min="1" max="100" :disabled="!form.safety_guard_enabled" />
        </div>
        <div class="space-y-1.5">
          <Label>{{ t('admin.channelPriceSync.minDiffAmount') }}</Label>
          <Input v-model.number="form.min_diff_amount" type="number" min="0" max="1000" step="0.5" :disabled="!form.safety_guard_enabled" />
        </div>
        <div class="space-y-1.5">
          <Label>{{ t('admin.channelPriceSync.minDiffPercent') }}</Label>
          <Input v-model.number="form.min_diff_percent" type="number" min="0" max="50" step="0.1" :disabled="!form.safety_guard_enabled" />
        </div>
      </div>

      <p v-if="form.safety_guard_enabled" class="text-xs text-muted-foreground">
        {{ t('admin.channelPriceSync.debounceHint') }}
      </p>

      <div v-if="previewMeta?.summary" class="flex flex-wrap items-center gap-3 rounded-lg bg-muted/40 px-4 py-2.5 text-xs">
        <span class="font-medium">{{ t('admin.channelPriceSync.summaryTitle') }}:</span>
        <span>{{ t('admin.channelPriceSync.summaryTotal', { n: previewMeta.summary.total }) }}</span>
        <span v-if="previewMeta.summary.will_update > 0" class="text-blue-600 font-medium">{{ t('admin.channelPriceSync.summaryWillUpdate', { n: previewMeta.summary.will_update }) }}</span>
        <span v-if="previewMeta.summary.updated > 0" class="text-emerald-600 font-medium">{{ t('admin.channelPriceSync.summaryUpdated', { n: previewMeta.summary.updated }) }}</span>
        <span v-if="(previewMeta.summary.cost_only || 0) > 0" class="text-sky-600 font-medium">{{ t('admin.channelPriceSync.summaryCostOnly', { n: previewMeta.summary.cost_only }) }}</span>
        <span>{{ t('admin.channelPriceSync.summaryUnchanged', { n: previewMeta.summary.unchanged }) }}</span>
        <span v-if="previewMeta.summary.circuit_breaker > 0" class="text-amber-600 font-medium">{{ t('admin.channelPriceSync.summaryBreaker', { n: previewMeta.summary.circuit_breaker }) }}</span>
        <span v-if="previewMeta.summary.errors > 0" class="text-rose-600 font-medium">{{ t('admin.channelPriceSync.summaryErrors', { n: previewMeta.summary.errors }) }}</span>
      </div>
    </section>

    <section class="overflow-hidden rounded-xl border bg-card">
      <div class="overflow-x-auto">
        <Table>
          <TableHeader class="bg-muted/40">
            <TableRow>
              <TableHead class="w-[64px]">{{ t('admin.channelPriceSync.colEnabled') }}</TableHead>
              <TableHead class="min-w-[180px]">{{ t('admin.channelPriceSync.colProductSku') }}</TableHead>
              <TableHead class="w-[90px]">{{ t('admin.channelPriceSync.colProvider') }}</TableHead>
              <TableHead class="min-w-[155px]">{{ t('admin.channelPriceSync.colCountry') }}</TableHead>
              <TableHead class="w-[100px]">{{ t('admin.channelPriceSync.colMarkup') }}</TableHead>
              <TableHead class="w-[105px]">{{ t('admin.channelPriceSync.colRoundStep') }}</TableHead>
              <TableHead class="min-w-[125px]">{{ t('admin.channelPriceSync.colCurrentPrice') }}</TableHead>
              <TableHead class="min-w-[170px]">{{ t('admin.channelPriceSync.colSourceQuote') }}</TableHead>
              <TableHead class="min-w-[150px]">{{ t('admin.channelPriceSync.colNewPrice') }}</TableHead>
              <TableHead class="min-w-[110px]">{{ t('admin.channelPriceSync.colInternalRef') }}</TableHead>
              <TableHead class="min-w-[120px]">{{ t('admin.channelPriceSync.colStatus') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-if="items.length === 0">
              <TableCell colspan="11" class="py-8 text-center text-sm text-muted-foreground">
                {{ t('admin.channelPriceSync.emptyRules') }}
              </TableCell>
            </TableRow>
            <TableRow v-for="item in items" :key="item.sku_id">
              <TableCell><Switch v-model="item.enabled" /></TableCell>
              <TableCell>
                <div class="font-medium text-sm">{{ item.product_title }}</div>
                <div class="text-xs text-muted-foreground">{{ item.sku_name }} ({{ item.sku_code }})</div>
              </TableCell>
              <TableCell class="text-xs font-medium">{{ providerLabel(item.provider) }}</TableCell>
              <TableCell>
                <Select v-model="item.country" :disabled="item.provider === 'claude'">
                  <SelectTrigger class="h-8 text-xs">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="opt in countryOptions" :key="opt.code" :value="opt.code">
                      {{ opt.label }}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </TableCell>
              <TableCell>
                <Input v-model.number="item.markup_percent" type="number" min="0" max="500" step="1" class="h-8 w-20 text-xs" />
              </TableCell>
              <TableCell>
                <Select :model-value="String(item.round_step)" @update:model-value="(v) => item.round_step = Number(v)">
                  <SelectTrigger class="h-8 text-xs">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="1">1</SelectItem>
                    <SelectItem value="5">5</SelectItem>
                    <SelectItem value="10">10</SelectItem>
                  </SelectContent>
                </Select>
              </TableCell>
              <TableCell class="text-xs">
                <div>{{ t('admin.channelPriceSync.costShort') }}: <span class="font-mono">{{ item.current_cost.toFixed(2) }}</span></div>
                <div>{{ t('admin.channelPriceSync.retailShort') }}: <span class="font-mono font-semibold">{{ item.current_retail.toFixed(2) }}</span></div>
              </TableCell>
              <TableCell class="text-xs">
                <template v-if="item.source_currency">
                  <div class="font-mono">{{ item.source_amount?.toFixed(2) }} {{ item.source_currency }}</div>
                  <div class="text-muted-foreground">≈ {{ item.source_cny?.toFixed(2) }} CNY</div>
                </template>
                <span v-else class="text-muted-foreground">-</span>
              </TableCell>
              <TableCell class="text-xs">
                <template v-if="item.new_retail != null && item.new_retail > 0">
                  <div>{{ t('admin.channelPriceSync.costShort') }}: <span class="font-mono">{{ item.new_cost?.toFixed(2) }}</span></div>
                  <div>
                    {{ t('admin.channelPriceSync.retailShort') }}:
                    <span class="font-mono font-semibold">{{ item.new_retail?.toFixed(2) }}</span>
                    <span
                      v-if="item.retail_diff"
                      class="ml-1 font-mono"
                      :class="(item.retail_diff || 0) > 0 ? 'text-rose-600' : 'text-emerald-600'"
                    >
                      ({{ (item.retail_diff || 0) > 0 ? '+' : '' }}{{ item.retail_diff?.toFixed(0) }})
                    </span>
                  </div>
                </template>
                <span v-else class="text-muted-foreground">-</span>
              </TableCell>
              <TableCell class="text-xs font-mono">
                <span v-if="item.internal_ref_price">{{ item.internal_ref_price.toFixed(0) }}</span>
                <span v-else class="text-muted-foreground">-</span>
              </TableCell>
              <TableCell>
                <div class="space-y-1">
                  <span class="inline-flex rounded-full px-2 py-0.5 text-[11px] font-medium" :class="statusBadgeClass(item.status)">
                    {{ statusLabel(item.status) }}
                  </span>
                  <div v-if="item.reason" class="text-[11px] text-muted-foreground max-w-[160px] truncate" :title="item.reason">
                    {{ item.reason }}
                  </div>
                </div>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </section>
  </div>
</template>
