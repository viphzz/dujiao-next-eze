<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { History } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import { Dialog, DialogScrollContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { formatDate } from '@/utils/format'

export interface UpstreamChangeDetailItem {
  field: string
  label: string
  before: string
  after: string
}

export interface UpstreamSKUHistorySnapshot {
  id?: number
  sku_code?: string
  price_amount?: string | number
  cost_price_amount?: string | number
  spec_values_json?: Record<string, any>
  is_active?: boolean
}

export interface UpstreamProductHistorySnapshot {
  is_active?: boolean
  price_amount?: string | number
  cost_price_amount?: string | number
  fulfillment_type?: string
  purchase_type?: string
  min_purchase_quantity?: number
  max_purchase_quantity?: number
  title_json?: Record<string, string>
  description_json?: Record<string, string>
  content_json?: Record<string, string>
  instructions_json?: Record<string, string>
  manual_form_schema_json?: Record<string, any>
  skus?: UpstreamSKUHistorySnapshot[]
}

export interface UpstreamChangeLogRecord {
  id: number
  connection_id: number
  connection_name: string
  mapping_id: number
  local_product_id: number
  upstream_product_id: number
  upstream_category_id?: number
  category_name?: string
  is_imported_category?: boolean
  notify_matched?: boolean
  product_title: string
  change_type: string
  sync_status?: string
  summary: string
  details?: {
    items?: UpstreamChangeDetailItem[]
    before_snapshot?: UpstreamProductHistorySnapshot
    rollback_snapshot?: UpstreamProductHistorySnapshot
  }
  is_read: boolean
  created_at: string
}

const props = defineProps<{
  open: boolean
  log: UpstreamChangeLogRecord | null
}>()

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
}>()

const { t } = useI18n()

const activeLog = ref<UpstreamChangeLogRecord | null>(null)
const relatedLogs = ref<UpstreamChangeLogRecord[]>([])
const loadingHistory = ref(false)

const snapshot = computed<UpstreamProductHistorySnapshot | null>(() => {
  const details = activeLog.value?.details
  if (!details) return null
  return details.before_snapshot || details.rollback_snapshot || null
})

const localizedEntries = (obj?: Record<string, string>) => {
  if (!obj || typeof obj !== 'object') return []
  return Object.entries(obj).filter(([, val]) => typeof val === 'string' && val.trim() !== '')
}

const formatSpecValues = (spec?: Record<string, any>) => {
  if (!spec || typeof spec !== 'object') return '-'
  const entries = Object.entries(spec).filter(([, v]) => v !== null && v !== undefined && String(v).trim() !== '')
  if (!entries.length) return '-'
  return entries.map(([k, v]) => `${k}: ${String(v)}`).join(' / ')
}

const manualFormFields = computed(() => {
  const schema = snapshot.value?.manual_form_schema_json
  if (!schema || typeof schema !== 'object') return []
  const fields = (schema as any).fields
  return Array.isArray(fields) ? fields : []
})

const syncStatusLabel = (status?: string) => {
  const value = status || 'synced'
  const key = `admin.settings.notification.upstreamChanges.syncStatuses.${value}`
  const translated = t(key)
  return translated === key ? value : translated
}

const changeTypeLabel = (type?: string) => {
  if (!type) return '-'
  const key = `admin.settings.notification.upstreamChanges.types.${type}`
  const translated = t(key)
  return translated === key ? type : translated
}

const fetchRelatedLogs = async (target: UpstreamChangeLogRecord) => {
  loadingHistory.value = true
  try {
    const res = await adminAPI.getUpstreamChangeLogs({
      page: 1,
      page_size: 20,
      search: target.product_title || undefined,
    })
    const list: UpstreamChangeLogRecord[] = Array.isArray(res.data?.data) ? res.data.data : []
    relatedLogs.value = list.filter((item) => {
      if (target.upstream_product_id > 0 && item.upstream_product_id > 0) {
        return item.connection_id === target.connection_id && item.upstream_product_id === target.upstream_product_id
      }
      if (target.local_product_id > 0 && item.local_product_id > 0) {
        return item.local_product_id === target.local_product_id
      }
      return item.id === target.id
    })
  } catch {
    relatedLogs.value = [target]
  } finally {
    loadingHistory.value = false
  }
}

watch(
  () => [props.open, props.log] as const,
  ([isOpen, newLog]) => {
    if (isOpen && newLog) {
      activeLog.value = newLog
      fetchRelatedLogs(newLog)
    } else if (!isOpen) {
      relatedLogs.value = []
    }
  },
  { immediate: true }
)
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogScrollContent class="max-w-3xl">
      <DialogHeader>
        <DialogTitle class="flex items-center gap-2 text-base">
          <History class="h-4 w-4 text-primary" />
          <span>{{ t('admin.settings.notification.upstreamChanges.historyDialogTitle') }}</span>
        </DialogTitle>
        <DialogDescription v-if="activeLog">
          {{ activeLog.product_title }} · {{ activeLog.connection_name }}
          <template v-if="activeLog.category_name"> · {{ activeLog.category_name }}</template>
          · {{ t('admin.settings.notification.upstreamChanges.historyUpstreamLabel') }} #{{ activeLog.upstream_product_id }}
          <template v-if="activeLog.local_product_id">
            · {{ t('admin.settings.notification.upstreamChanges.historyLocalLabel') }} #{{ activeLog.local_product_id }}
          </template>
        </DialogDescription>
      </DialogHeader>

      <div v-if="activeLog" class="space-y-5 text-sm">
        <!-- 变更前历史配置快照 -->
        <div class="rounded-xl border border-border bg-muted/20 p-4">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h4 class="font-semibold text-foreground">
              {{ t('admin.settings.notification.upstreamChanges.historyBeforeConfigTitle') }}
            </h4>
            <span class="text-xs text-muted-foreground">
              {{ formatDate(activeLog.created_at) }} · {{ changeTypeLabel(activeLog.change_type) }} · {{ syncStatusLabel(activeLog.sync_status) }}
            </span>
          </div>

          <template v-if="snapshot">
            <div class="grid grid-cols-2 gap-3 text-xs sm:grid-cols-3">
              <div class="rounded-lg border border-border bg-card p-2.5">
                <div class="text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.historyStatus') }}</div>
                <div class="mt-1 font-medium text-foreground">
                  {{ snapshot.is_active ? t('admin.common.enabled') : t('admin.common.disabled') }}
                </div>
              </div>
              <div class="rounded-lg border border-border bg-card p-2.5">
                <div class="text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.historyPrice') }}</div>
                <div class="mt-1 font-medium text-foreground">
                  {{ snapshot.price_amount ?? '-' }}
                  <span v-if="snapshot.cost_price_amount !== undefined" class="text-muted-foreground">
                    ({{ t('admin.settings.notification.upstreamChanges.historyCost') }}: {{ snapshot.cost_price_amount }})
                  </span>
                </div>
              </div>
              <div class="rounded-lg border border-border bg-card p-2.5">
                <div class="text-muted-foreground">{{ t('admin.settings.notification.upstreamChanges.historyFulfillment') }}</div>
                <div class="mt-1 font-medium text-foreground">
                  {{ snapshot.fulfillment_type || '-' }}
                  <span v-if="snapshot.purchase_type" class="text-muted-foreground"> / {{ snapshot.purchase_type }}</span>
                </div>
              </div>
            </div>

            <div v-if="localizedEntries(snapshot.title_json).length" class="mt-3 rounded-lg border border-border bg-card p-3 text-xs">
              <div class="mb-1.5 font-medium text-muted-foreground">
                {{ t('admin.settings.notification.upstreamChanges.historyTitles') }}
              </div>
              <div class="space-y-1">
                <div v-for="[lang, val] in localizedEntries(snapshot.title_json)" :key="`title-${lang}`" class="flex gap-2">
                  <span class="w-14 shrink-0 text-muted-foreground">{{ lang }}</span>
                  <span class="text-foreground">{{ val }}</span>
                </div>
              </div>
            </div>

            <div v-if="localizedEntries(snapshot.description_json).length" class="mt-3 rounded-lg border border-border bg-card p-3 text-xs">
              <div class="mb-1.5 font-medium text-muted-foreground">
                {{ t('admin.settings.notification.upstreamChanges.historyDescription') }}
              </div>
              <div class="space-y-1">
                <div v-for="[lang, val] in localizedEntries(snapshot.description_json)" :key="`desc-${lang}`" class="flex gap-2">
                  <span class="w-14 shrink-0 text-muted-foreground">{{ lang }}</span>
                  <span class="whitespace-pre-line text-foreground">{{ val }}</span>
                </div>
              </div>
            </div>

            <div v-if="localizedEntries(snapshot.instructions_json).length" class="mt-3 rounded-lg border border-border bg-card p-3 text-xs">
              <div class="mb-1.5 font-medium text-muted-foreground">
                {{ t('admin.settings.notification.upstreamChanges.historyInstructions') }}
              </div>
              <div class="space-y-1">
                <div v-for="[lang, val] in localizedEntries(snapshot.instructions_json)" :key="`inst-${lang}`" class="flex gap-2">
                  <span class="w-14 shrink-0 text-muted-foreground">{{ lang }}</span>
                  <span class="whitespace-pre-line text-foreground">{{ val }}</span>
                </div>
              </div>
            </div>

            <div v-if="manualFormFields.length" class="mt-3 rounded-lg border border-border bg-card p-3 text-xs">
              <div class="mb-1.5 font-medium text-muted-foreground">
                {{ t('admin.settings.notification.upstreamChanges.historyFormFields') }}
              </div>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="(f, idx) in manualFormFields"
                  :key="idx"
                  class="rounded border border-border bg-muted/40 px-2 py-0.5 text-foreground"
                >
                  {{ f.key || f.label?.['zh-CN'] || f.type || `field-${idx + 1}` }}
                </span>
              </div>
            </div>

            <div v-if="snapshot.skus?.length" class="mt-3 overflow-hidden rounded-lg border border-border bg-card text-xs">
              <div class="border-b border-border bg-muted/30 px-3 py-2 font-medium text-muted-foreground">
                {{ t('admin.settings.notification.upstreamChanges.historySkus') }} ({{ snapshot.skus.length }})
              </div>
              <div class="divide-y divide-border">
                <div
                  v-for="(sku, idx) in snapshot.skus"
                  :key="sku.id || idx"
                  class="flex flex-wrap items-center justify-between gap-2 px-3 py-2"
                >
                  <div class="min-w-0">
                    <span class="font-mono text-foreground">{{ sku.sku_code || `#${sku.id || idx + 1}` }}</span>
                    <span class="ml-2 text-muted-foreground">{{ formatSpecValues(sku.spec_values_json) }}</span>
                  </div>
                  <div class="flex items-center gap-3">
                    <span class="font-medium text-foreground">{{ sku.price_amount ?? '-' }}</span>
                    <span v-if="sku.cost_price_amount !== undefined" class="text-muted-foreground">
                      {{ t('admin.settings.notification.upstreamChanges.historyCost') }}: {{ sku.cost_price_amount }}
                    </span>
                    <span
                      class="rounded-full border px-2 py-0.5 text-[11px]"
                      :class="sku.is_active !== false ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-300' : 'border-border bg-muted text-muted-foreground'"
                    >
                      {{ sku.is_active !== false ? t('admin.common.enabled') : t('admin.common.disabled') }}
                    </span>
                  </div>
                </div>
              </div>
            </div>
          </template>

          <div v-else class="rounded-lg border border-dashed border-border bg-card p-3 text-xs text-muted-foreground">
            {{
              activeLog.change_type === 'new_product'
                ? t('admin.settings.notification.upstreamChanges.historyNewProductEmpty')
                : t('admin.settings.notification.upstreamChanges.historyNoSnapshot')
            }}
          </div>
        </div>

        <!-- 本次变更对比 -->
        <div class="rounded-xl border border-border bg-card p-4">
          <h4 class="mb-2.5 text-sm font-semibold text-foreground">
            {{ t('admin.settings.notification.upstreamChanges.historyDiffTitle') }}
          </h4>
          <div v-if="activeLog.details?.items?.length" class="space-y-2 text-xs">
            <div v-for="(d, idx) in activeLog.details.items" :key="idx" class="flex flex-wrap items-center gap-1.5">
              <span class="font-medium text-foreground">{{ d.label }}:</span>
              <span v-if="d.before" class="rounded bg-muted px-1.5 py-0.5 text-muted-foreground line-through">{{ d.before }}</span>
              <span v-if="d.before" class="text-muted-foreground">→</span>
              <span class="rounded bg-primary/10 px-1.5 py-0.5 font-medium text-foreground">{{ d.after }}</span>
            </div>
          </div>
          <div v-else class="whitespace-pre-line text-xs text-muted-foreground">{{ activeLog.summary || '-' }}</div>
        </div>

        <!-- 同商品历史变更记录 -->
        <div class="rounded-xl border border-border bg-card p-4">
          <div class="mb-2.5 flex items-center justify-between">
            <h4 class="text-sm font-semibold text-foreground">
              {{ t('admin.settings.notification.upstreamChanges.historyTimelineTitle') }}
            </h4>
            <span v-if="loadingHistory" class="text-xs text-muted-foreground">{{ t('admin.common.loading') }}</span>
          </div>
          <div v-if="relatedLogs.length" class="space-y-2">
            <button
              v-for="item in relatedLogs"
              :key="item.id"
              type="button"
              class="w-full rounded-lg border p-2.5 text-left text-xs transition-colors"
              :class="item.id === activeLog.id ? 'border-primary bg-primary/5' : 'border-border hover:bg-muted/40'"
              @click="activeLog = item"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="font-medium text-foreground">
                  {{ formatDate(item.created_at) }} · {{ changeTypeLabel(item.change_type) }}
                </span>
                <span class="rounded-full border border-border bg-muted px-2 py-0.5 text-[11px] text-muted-foreground">
                  {{ syncStatusLabel(item.sync_status) }}
                </span>
              </div>
              <div class="mt-1 line-clamp-2 whitespace-pre-line text-muted-foreground">{{ item.summary || '-' }}</div>
            </button>
          </div>
          <div v-else class="text-xs text-muted-foreground">-</div>
        </div>
      </div>
    </DialogScrollContent>
  </Dialog>
</template>
