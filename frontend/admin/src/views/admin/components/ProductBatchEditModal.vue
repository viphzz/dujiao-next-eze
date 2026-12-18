<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminCategory, AdminPaymentChannel, AdminProduct } from '@/api/types'
import { Dialog, DialogScrollContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import RichEditor from '@/components/RichEditor.vue'
import ReferenceProductPicker from './ReferenceProductPicker.vue'
import { Switch } from '@/components/ui/switch'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { notifyError, notifySuccess } from '@/utils/notify'
import { getLocalizedText } from '@/utils/format'
import MediaPicker from '@/components/admin/MediaPicker.vue'
import { buildAdminCategoryPath, createAdminCategoryChildCountMap, createAdminCategoryMap, flattenAdminCategories, isAdminProductCategorySelectable } from '@/utils/category'
import {
  formatBatchSequenceNumber,
  parseBatchVariableValues,
  renderBatchTemplate,
  type BatchTemplateVariable,
} from '@/utils/batchTemplate'

const props = defineProps<{
  modelValue: boolean
  productIds: number[]
  selectedProducts?: AdminProduct[]
  categories: AdminCategory[]
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  success: [successCount: number]
}>()

const { t } = useI18n()
const submitting = ref(false)
const paymentChannels = ref<AdminPaymentChannel[]>([])
const newTag = ref('')
const selectedReferenceProduct = ref<AdminProduct | null>(null)

const enabled = reactive({
  slug: false,
  title: false,
  description: false,
  content: false,
  is_active: false,
  is_hot: false,
  category_id: false,
  purchase_type: false,
  stock_display_mode: false,
  purchase_limits: false,
  payment_channel_ids: false,
  affiliate: false,
  sort_order: false,
  images: false,
  tags: false,
  admin_remark: false,
})

const supportedLocales = ['zh-CN', 'zh-TW', 'en-US'] as const

const form = reactive({
  slugTemplate: '',
  titleTemplate: '',
  descriptionTemplate: '',
  contentTemplate: '',
  targetLocale: 'all' as 'all' | 'zh-CN' | 'zh-TW' | 'en-US',
  numStart: 1,
  numStep: 1,
  numPadWidth: 0,
  variables: [{ name: 'name', valuesRaw: '' }] as BatchTemplateVariable[],
  is_active: true,
  is_hot: true,
  category_id: '',
  purchase_type: 'guest',
  stock_display_mode: 'exact',
  min_purchase_quantity: 0,
  max_purchase_quantity: 0,
  payment_channel_ids: [] as number[],
  affiliate_mode: 'disabled' as 'inherit' | 'disabled' | 'custom',
  affiliate_rate_percent: '' as number | '',
  sort_order: 0,
  images: [] as string[],
  tags: [] as string[],
  admin_remark: '',
})

const hasTemplateFieldEnabled = computed(
  () => enabled.slug || enabled.title || enabled.description || enabled.content,
)

const orderedSelectedProducts = computed(() => {
  const byId = new Map<number, AdminProduct>()
  for (const p of props.selectedProducts || []) {
    byId.set(p.id, p)
  }
  return props.productIds.map((id) => ({
    id,
    product: byId.get(id),
  }))
})

const parsedVariablesMap = computed(() => {
  const total = orderedSelectedProducts.value.length
  const out: Record<string, string[]> = {}
  for (const v of form.variables) {
    const key = v.name.trim()
    if (!key) continue
    out[key] = parseBatchVariableValues(v.valuesRaw, total)
  }
  return out
})

const renderedPreviewItems = computed(() => {
  return orderedSelectedProducts.value.map(({ id, product }, index) => {
    const origTitle = product ? getLocalizedText(product.title) : `#${id}`
    const origSlug = product?.slug || ''
    const vars: Record<string, string> = {
      num: formatBatchSequenceNumber(index, {
        start: form.numStart,
        step: form.numStep,
        padWidth: form.numPadWidth,
      }),
      index: String(index + 1),
      orig_title: origTitle,
      orig_slug: origSlug,
    }
    for (const [k, list] of Object.entries(parsedVariablesMap.value)) {
      vars[k] = list[index] ?? ''
    }
    return {
      id,
      product,
      origTitle,
      origSlug,
      slug: enabled.slug ? renderBatchTemplate(form.slugTemplate, vars).trim() : origSlug,
      title: enabled.title ? renderBatchTemplate(form.titleTemplate, vars).trim() : origTitle,
      description: enabled.description ? renderBatchTemplate(form.descriptionTemplate, vars) : '',
      content: enabled.content ? renderBatchTemplate(form.contentTemplate, vars) : '',
    }
  })
})

const addTemplateVariable = () => {
  const used = new Set(form.variables.map((v) => v.name.trim()))
  let idx = form.variables.length + 1
  let candidate = `var${idx}`
  while (used.has(candidate)) {
    idx++
    candidate = `var${idx}`
  }
  form.variables.push({ name: candidate, valuesRaw: '' })
}

const removeTemplateVariable = (idx: number) => {
  form.variables.splice(idx, 1)
}

const categoryMap = ref(new Map<number, AdminCategory>())
const categoryChildCountMap = ref(new Map<number, number>())

watch(
  () => props.categories,
  (list) => {
    categoryMap.value = createAdminCategoryMap(list || [])
    categoryChildCountMap.value = createAdminCategoryChildCountMap(list || [])
  },
  { immediate: true },
)

const loadPaymentChannels = async () => {
  try {
    const res = await adminAPI.getPaymentChannels({ page: 1, page_size: 200 })
    paymentChannels.value = (res.data?.data ?? []).filter((ch: AdminPaymentChannel) => ch.is_active)
  } catch {
    paymentChannels.value = []
  }
}

const pickLocalizedField = (src: Record<string, string> | undefined, preferredLocale: string) => {
  if (!src) return ''
  if (preferredLocale !== 'all' && src[preferredLocale]) return src[preferredLocale]
  return src['zh-CN'] || src['zh-TW'] || src['en-US'] || Object.values(src).find((v) => Boolean(v)) || ''
}

const isHtmlEmpty = (html: string) =>
  !String(html || '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/gi, ' ')
    .trim()

const applyImportedConfigToBatch = async () => {
  const picked = selectedReferenceProduct.value
  if (!picked?.id) {
    notifyError(t('admin.products.batch.importConfigEmpty'))
    return
  }
  let source = picked
  try {
    const res = await adminAPI.getProduct(picked.id, { skipErrorToast: true })
    if (res.data?.data) source = res.data.data as AdminProduct
  } catch {}

  const slug = String(source.slug || '').trim()
  const title = pickLocalizedField(source.title as Record<string, string>, form.targetLocale)
  const desc = pickLocalizedField(source.description as Record<string, string>, form.targetLocale)
  const content = pickLocalizedField(source.content as Record<string, string>, form.targetLocale)

  if (!form.slugTemplate.trim() && slug) {
    form.slugTemplate = slug
    enabled.slug = true
  }
  if (!form.titleTemplate.trim() && title) {
    form.titleTemplate = title
    enabled.title = true
  }
  if (!form.descriptionTemplate.trim() && desc) {
    form.descriptionTemplate = desc
    enabled.description = true
  }
  if (isHtmlEmpty(form.contentTemplate) && !isHtmlEmpty(content)) {
    form.contentTemplate = content
    enabled.content = true
  }
  if (form.images.length === 0 && Array.isArray(source.images) && source.images.length > 0) {
    form.images = [...source.images]
    enabled.images = true
  }
  notifySuccess(t('admin.products.batch.importConfigSuccess'))
}

const resetState = () => {
  Object.keys(enabled).forEach((k) => {
    enabled[k as keyof typeof enabled] = false
  })
  form.slugTemplate = ''
  form.titleTemplate = ''
  form.descriptionTemplate = ''
  form.contentTemplate = ''
  form.targetLocale = 'all'
  form.numStart = 1
  form.numStep = 1
  form.numPadWidth = 0
  form.variables = [{ name: 'name', valuesRaw: '' }]
  form.is_active = true
  form.is_hot = true
  form.category_id = ''
  form.purchase_type = 'guest'
  form.stock_display_mode = 'exact'
  form.min_purchase_quantity = 0
  form.max_purchase_quantity = 0
  form.payment_channel_ids = []
  form.affiliate_mode = 'disabled'
  form.affiliate_rate_percent = ''
  form.sort_order = 0
  form.images = []
  form.tags = []
  form.admin_remark = ''
  newTag.value = ''
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      resetState()
      selectedReferenceProduct.value = props.selectedProducts?.[0] || null
      void loadPaymentChannels()
    }
  },
)

const togglePaymentChannel = (id: number) => {
  if (!enabled.payment_channel_ids) return
  const idx = form.payment_channel_ids.indexOf(id)
  if (idx >= 0) {
    form.payment_channel_ids.splice(idx, 1)
  } else {
    form.payment_channel_ids.push(id)
  }
}

const addTag = () => {
  if (!enabled.tags) return
  const trimmed = newTag.value.trim()
  if (trimmed && !form.tags.includes(trimmed)) {
    form.tags.push(trimmed)
  }
  newTag.value = ''
}

const removeTag = (idx: number) => {
  if (!enabled.tags) return
  form.tags.splice(idx, 1)
}

const handleSubmit = async () => {
  if (!props.productIds.length) return

  const payload: Record<string, unknown> = {
    ids: props.productIds,
  }

  let fieldCount = 0
  if (enabled.is_active) {
    payload.is_active = form.is_active
    fieldCount++
  }
  if (enabled.is_hot) {
    payload.is_hot = form.is_hot
    fieldCount++
  }
  if (enabled.category_id && form.category_id) {
    payload.category_id = Number(form.category_id)
    fieldCount++
  }
  if (enabled.purchase_type) {
    payload.purchase_type = form.purchase_type
    fieldCount++
  }
  if (enabled.stock_display_mode) {
    payload.stock_display_mode = form.stock_display_mode
    fieldCount++
  }
  if (enabled.purchase_limits) {
    const minQty = Math.max(0, Math.floor(Number(form.min_purchase_quantity) || 0))
    const maxQty = Math.max(0, Math.floor(Number(form.max_purchase_quantity) || 0))
    if (minQty > 0 && maxQty > 0 && minQty > maxQty) {
      notifyError(t('admin.products.errors.operationFailed', { message: 'min > max' }))
      return
    }
    payload.min_purchase_quantity = minQty
    payload.max_purchase_quantity = maxQty
    fieldCount++
  }
  if (enabled.payment_channel_ids) {
    payload.payment_channel_ids = [...form.payment_channel_ids]
    fieldCount++
  }
  if (enabled.affiliate) {
    if (form.affiliate_mode === 'inherit') {
      payload.affiliate_rate_percent = null
    } else if (form.affiliate_mode === 'disabled') {
      payload.affiliate_rate_percent = '0.00'
    } else {
      const rateNum = Number(form.affiliate_rate_percent)
      if (!Number.isFinite(rateNum) || rateNum <= 0 || rateNum > 100) {
        notifyError(t('admin.products.form.affiliateRateHint'))
        return
      }
      payload.affiliate_rate_percent = rateNum.toFixed(2)
    }
    fieldCount++
  }
  if (enabled.sort_order) {
    payload.sort_order = Math.floor(Number(form.sort_order) || 0)
    fieldCount++
  }
  if (enabled.images) {
    payload.images = [...form.images]
    fieldCount++
  }
  if (enabled.tags) {
    payload.tags = [...form.tags]
    fieldCount++
  }
  if (enabled.admin_remark) {
    payload.admin_remark = String(form.admin_remark || '').trim()
    fieldCount++
  }

  const buildLocalizedPayload = (
    original: Record<string, string> | undefined,
    rendered: string,
  ): Record<string, string> => {
    if (form.targetLocale === 'all') {
      return {
        'zh-CN': rendered,
        'zh-TW': rendered,
        'en-US': rendered,
      }
    }
    const base: Record<string, string> = {}
    for (const loc of supportedLocales) {
      base[loc] = original?.[loc] || ''
    }
    base[form.targetLocale] = rendered
    return base
  }

  if (hasTemplateFieldEnabled.value) {
    if (enabled.slug) {
      const seenSlugs = new Set<string>()
      for (const item of renderedPreviewItems.value) {
        if (!item.slug) {
          notifyError(t('admin.products.batch.slugEmptyError'))
          return
        }
        if (seenSlugs.has(item.slug)) {
          notifyError(t('admin.products.batch.slugDuplicateError', { slug: item.slug }))
          return
        }
        seenSlugs.add(item.slug)
      }
      fieldCount++
    }
    if (enabled.title) {
      for (const item of renderedPreviewItems.value) {
        if (!item.title) {
          notifyError(t('admin.products.batch.titleEmptyError'))
          return
        }
      }
      fieldCount++
    }
    if (enabled.description) fieldCount++
    if (enabled.content) fieldCount++

    payload.items = renderedPreviewItems.value.map((item) => {
      const entry: Record<string, unknown> = { id: item.id }
      if (enabled.slug) entry.slug = item.slug
      if (enabled.title) entry.title = buildLocalizedPayload(item.product?.title, item.title)
      if (enabled.description) entry.description = buildLocalizedPayload(item.product?.description, item.description)
      if (enabled.content) entry.content = buildLocalizedPayload(item.product?.content, item.content)
      return entry
    })
  }

  if (fieldCount === 0) {
    notifyError(t('admin.products.batch.selectAtLeastOneField'))
    return
  }

  submitting.value = true
  try {
    const res = await adminAPI.batchUpdateProducts(payload)
    const data = res.data?.data as { success_count?: number } | null
    const successCount = data?.success_count ?? props.productIds.length
    notifySuccess(t('admin.products.batch.batchEditResult', { success: successCount, total: props.productIds.length }))
    emit('update:modelValue', false)
    emit('success', successCount)
  } catch (err: any) {
    notifyError(err?.response?.data?.message || err?.message)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <Dialog :open="modelValue" @update:open="emit('update:modelValue', $event)">
    <DialogScrollContent class="max-w-3xl">
      <DialogHeader>
        <DialogTitle>{{ t('admin.products.batch.editModalTitle') }}</DialogTitle>
        <p class="text-xs text-muted-foreground">
          {{ t('admin.products.batch.editModalHint', { count: productIds.length }) }}
        </p>
      </DialogHeader>

      <div class="space-y-4 py-2">
        <!-- 模板化批量修改：Slug / 标题 / 简介 / 详情 -->
        <div class="space-y-3 rounded-lg border border-border bg-muted/20 p-3.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div class="text-xs font-semibold text-foreground">{{ t('admin.products.batch.templateSectionTitle') }}</div>
              <p class="text-[11px] text-muted-foreground">{{ t('admin.products.batch.templateSectionHint') }}</p>
            </div>
            <Select v-model="form.targetLocale">
              <SelectTrigger class="h-8 w-[150px] text-xs">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{{ t('admin.products.batch.targetLocaleAll') }}</SelectItem>
                <SelectItem value="zh-CN">zh-CN</SelectItem>
                <SelectItem value="zh-TW">zh-TW</SelectItem>
                <SelectItem value="en-US">en-US</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="flex flex-col gap-2 rounded-lg border border-dashed border-border bg-card p-3 sm:flex-row sm:items-center">
            <span class="shrink-0 text-xs font-medium text-foreground">{{ t('admin.products.batch.importConfigTitle') }}</span>
            <div class="min-w-0 flex-1">
              <ReferenceProductPicker
                v-model="selectedReferenceProduct"
                :categories="props.categories"
              />
            </div>
            <Button type="button" size="sm" variant="secondary" class="h-8 shrink-0 text-xs" @click="applyImportedConfigToBatch">
              {{ t('admin.products.batch.importConfigAction') }}
            </Button>
          </div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="space-y-1.5 rounded-lg border border-border bg-card p-3" :class="!enabled.slug && 'opacity-70'">
              <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
                <Checkbox v-model="enabled.slug" />
                <span>{{ t('admin.products.batch.slugField') }}</span>
              </label>
              <Input
                v-model="form.slugTemplate"
                :placeholder="t('admin.products.batch.slugTemplatePlaceholder')"
                :disabled="!enabled.slug"
              />
            </div>

            <div class="space-y-1.5 rounded-lg border border-border bg-card p-3" :class="!enabled.title && 'opacity-70'">
              <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
                <Checkbox v-model="enabled.title" />
                <span>{{ t('admin.products.batch.titleField') }}</span>
              </label>
              <Input
                v-model="form.titleTemplate"
                :placeholder="t('admin.products.batch.titleTemplatePlaceholder')"
                :disabled="!enabled.title"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="space-y-1.5 rounded-lg border border-border bg-card p-3" :class="!enabled.description && 'opacity-70'">
              <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
                <Checkbox v-model="enabled.description" />
                <span>{{ t('admin.products.batch.descriptionField') }}</span>
              </label>
              <Textarea
                v-model="form.descriptionTemplate"
                rows="3"
                :placeholder="t('admin.products.batch.descriptionTemplatePlaceholder')"
                :disabled="!enabled.description"
              />
            </div>

            <div class="space-y-1.5 rounded-lg border border-border bg-card p-3" :class="!enabled.content && 'opacity-70'">
              <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
                <Checkbox v-model="enabled.content" />
                <span>{{ t('admin.products.batch.contentField') }}</span>
              </label>
              <div :class="!enabled.content && 'pointer-events-none opacity-60'">
                <RichEditor
                  v-model="form.contentTemplate"
                  :placeholder="t('admin.products.batch.contentTemplatePlaceholder')"
                />
              </div>
            </div>
          </div>

          <!-- 变量与序号配置区 -->
          <div v-if="hasTemplateFieldEnabled" class="space-y-3 rounded-lg border border-dashed border-border bg-card p-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-xs font-semibold text-foreground">{{ t('admin.products.batch.variablesTitle') }}</span>
              <span class="text-[11px] text-muted-foreground">{{ t('admin.products.batch.builtinVarsHint') }}</span>
            </div>

            <div class="grid grid-cols-3 gap-2">
              <div>
                <span class="mb-1 block text-[11px] text-muted-foreground">{{ t('admin.products.batch.numStart') }}</span>
                <Input v-model.number="form.numStart" type="number" class="h-8 text-xs" />
              </div>
              <div>
                <span class="mb-1 block text-[11px] text-muted-foreground">{{ t('admin.products.batch.numStep') }}</span>
                <Input v-model.number="form.numStep" type="number" class="h-8 text-xs" />
              </div>
              <div>
                <span class="mb-1 block text-[11px] text-muted-foreground">{{ t('admin.products.batch.numPadWidth') }}</span>
                <Input v-model.number="form.numPadWidth" type="number" min="0" max="8" class="h-8 text-xs" />
              </div>
            </div>

            <div class="space-y-2">
              <div
                v-for="(variable, vIdx) in form.variables"
                :key="vIdx"
                class="flex flex-col gap-2 rounded-md border border-border p-2.5 sm:flex-row sm:items-start"
              >
                <div class="w-full sm:w-32 shrink-0">
                  <span class="mb-1 block text-[11px] text-muted-foreground">{{ t('admin.products.batch.varName') }}</span>
                  <Input v-model="variable.name" class="h-8 font-mono text-xs" placeholder="name" />
                </div>
                <div class="min-w-0 flex-1">
                  <span class="mb-1 block text-[11px] text-muted-foreground">{{ t('admin.products.batch.varValuesLabel', { name: variable.name || 'name' }) }}</span>
                  <Textarea
                    v-model="variable.valuesRaw"
                    rows="2"
                    class="text-xs"
                    :placeholder="t('admin.products.batch.varValuesPlaceholder')"
                  />
                </div>
                <Button
                  v-if="form.variables.length > 1"
                  type="button"
                  size="sm"
                  variant="ghost"
                  class="self-end sm:self-center text-destructive"
                  @click="removeTemplateVariable(vIdx)"
                >
                  {{ t('admin.common.delete') }}
                </Button>
              </div>
              <Button type="button" size="sm" variant="outline" @click="addTemplateVariable">
                + {{ t('admin.products.batch.addVariable') }}
              </Button>
            </div>

            <!-- 实时预览 -->
            <div class="space-y-1.5">
              <div class="text-xs font-medium text-foreground">
                {{ t('admin.products.batch.previewTitle', { count: renderedPreviewItems.length }) }}
              </div>
              <div class="max-h-44 overflow-auto rounded-md border border-border">
                <table class="w-full text-left text-xs">
                  <thead class="sticky top-0 bg-muted/80 text-muted-foreground">
                    <tr>
                      <th class="px-2.5 py-1.5 font-medium">#</th>
                      <th class="px-2.5 py-1.5 font-medium">{{ t('admin.products.batch.previewOriginal') }}</th>
                      <th v-if="enabled.slug" class="px-2.5 py-1.5 font-medium">Slug</th>
                      <th v-if="enabled.title" class="px-2.5 py-1.5 font-medium">{{ t('admin.products.batch.titleField') }}</th>
                      <th v-if="enabled.description" class="px-2.5 py-1.5 font-medium">{{ t('admin.products.batch.descriptionField') }}</th>
                      <th v-if="enabled.content" class="px-2.5 py-1.5 font-medium">{{ t('admin.products.batch.contentField') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-border">
                    <tr v-for="(item, idx) in renderedPreviewItems" :key="item.id">
                      <td class="px-2.5 py-1.5 font-mono text-muted-foreground">{{ idx + 1 }}</td>
                      <td class="max-w-[140px] truncate px-2.5 py-1.5 text-muted-foreground">{{ item.origTitle }}</td>
                      <td v-if="enabled.slug" class="max-w-[140px] truncate px-2.5 py-1.5 font-mono text-foreground">{{ item.slug || '-' }}</td>
                      <td v-if="enabled.title" class="max-w-[180px] truncate px-2.5 py-1.5 text-foreground">{{ item.title || '-' }}</td>
                      <td v-if="enabled.description" class="max-w-[140px] truncate px-2.5 py-1.5 text-foreground">{{ item.description || '-' }}</td>
                      <td v-if="enabled.content" class="max-w-[140px] truncate px-2.5 py-1.5 text-foreground">{{ item.content ? item.content.replace(/<[^>]+>/g, ' ').trim() : '-' }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </div>

        <!-- 上架状态 + 热销状态 -->
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div class="flex items-center justify-between rounded-lg border border-border p-3" :class="!enabled.is_active && 'opacity-70'">
            <label class="flex items-center gap-2 text-sm font-medium cursor-pointer">
              <Checkbox v-model="enabled.is_active" />
              <span>{{ t('admin.products.table.status') }}</span>
            </label>
            <div class="flex items-center gap-2">
              <span class="text-xs text-muted-foreground">{{ form.is_active ? t('admin.products.status.active') : t('admin.products.status.inactive') }}</span>
              <Switch v-model="form.is_active" :disabled="!enabled.is_active" />
            </div>
          </div>

          <div class="flex items-center justify-between rounded-lg border border-border p-3" :class="!enabled.is_hot && 'opacity-70'">
            <label class="flex items-center gap-2 text-sm font-medium cursor-pointer">
              <Checkbox v-model="enabled.is_hot" />
              <span>{{ t('admin.products.form.hotNow') }}</span>
            </label>
            <div class="flex items-center gap-2">
              <span class="text-xs text-muted-foreground">{{ form.is_hot ? t('admin.products.status.hot') : t('admin.products.status.notHot') }}</span>
              <Switch v-model="form.is_hot" :disabled="!enabled.is_hot" />
            </div>
          </div>
        </div>

        <!-- 分类 + 购买身份 + 库存展示 + 排序 -->
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div class="space-y-1.5 rounded-lg border border-border p-3" :class="!enabled.category_id && 'opacity-70'">
            <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
              <Checkbox v-model="enabled.category_id" />
              <span>{{ t('admin.products.table.category') }}</span>
            </label>
            <Select v-model="form.category_id" :disabled="!enabled.category_id">
              <SelectTrigger class="h-9 w-full">
                <SelectValue :placeholder="t('admin.products.batch.categoryPlaceholder')" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem
                  v-for="item in flattenAdminCategories(categories).map(i => ({ ...i, selectable: isAdminProductCategorySelectable(i.category, categoryChildCountMap) }))"
                  :key="item.category.id"
                  :value="String(item.category.id)"
                  :disabled="!item.selectable"
                  :class="item.depth > 0 ? 'pl-5' : ''"
                >
                  {{ buildAdminCategoryPath(item.category, categoryMap, (c) => getLocalizedText(c.name)) }}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="space-y-1.5 rounded-lg border border-border p-3" :class="!enabled.purchase_type && 'opacity-70'">
            <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
              <Checkbox v-model="enabled.purchase_type" />
              <span>{{ t('admin.products.batch.purchaseTypePlaceholder') }}</span>
            </label>
            <Select v-model="form.purchase_type" :disabled="!enabled.purchase_type">
              <SelectTrigger class="h-9 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="member">{{ t('admin.products.purchaseType.member') }}</SelectItem>
                <SelectItem value="guest">{{ t('admin.products.purchaseType.guest') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="space-y-1.5 rounded-lg border border-border p-3" :class="!enabled.stock_display_mode && 'opacity-70'">
            <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
              <Checkbox v-model="enabled.stock_display_mode" />
              <span>{{ t('admin.products.batch.stockDisplayPlaceholder') }}</span>
            </label>
            <Select v-model="form.stock_display_mode" :disabled="!enabled.stock_display_mode">
              <SelectTrigger class="h-9 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="mode in ['exact', 'status', 'range', 'hidden']" :key="mode" :value="mode">
                  {{ t(`admin.products.form.stockDisplayModes.${mode}`) }}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="space-y-1.5 rounded-lg border border-border p-3" :class="!enabled.sort_order && 'opacity-70'">
            <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
              <Checkbox v-model="enabled.sort_order" />
              <span>{{ t('admin.products.table.sort') }}</span>
            </label>
            <Input v-model.number="form.sort_order" type="number" :disabled="!enabled.sort_order" />
          </div>
        </div>

        <!-- 单次购买限制 -->
        <div class="space-y-2 rounded-lg border border-border p-3" :class="!enabled.purchase_limits && 'opacity-70'">
          <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
            <Checkbox v-model="enabled.purchase_limits" />
            <span>{{ t('admin.products.batch.minPurchaseQuantity') }} / {{ t('admin.products.batch.maxPurchaseQuantity') }}</span>
          </label>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <span class="block text-[11px] text-muted-foreground mb-1">{{ t('admin.products.batch.minPurchaseQuantity') }}</span>
              <Input v-model.number="form.min_purchase_quantity" type="number" min="0" :disabled="!enabled.purchase_limits" />
            </div>
            <div>
              <span class="block text-[11px] text-muted-foreground mb-1">{{ t('admin.products.batch.maxPurchaseQuantity') }}</span>
              <Input v-model.number="form.max_purchase_quantity" type="number" min="0" :disabled="!enabled.purchase_limits" />
            </div>
          </div>
          <p class="text-[11px] text-muted-foreground">{{ t('admin.products.batch.purchaseLimitHint') }}</p>
        </div>

        <!-- 推广返利 -->
        <div class="space-y-2 rounded-lg border border-border p-3" :class="!enabled.affiliate && 'opacity-70'">
          <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
            <Checkbox v-model="enabled.affiliate" />
            <span>{{ t('admin.products.form.affiliateMode') }}</span>
          </label>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Select v-model="form.affiliate_mode" :disabled="!enabled.affiliate">
              <SelectTrigger class="h-9 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="inherit">{{ t('admin.products.form.affiliateModeInherit') }}</SelectItem>
                <SelectItem value="disabled">{{ t('admin.products.form.affiliateModeDisabled') }}</SelectItem>
                <SelectItem value="custom">{{ t('admin.products.form.affiliateModeCustom') }}</SelectItem>
              </SelectContent>
            </Select>
            <Input
              v-if="form.affiliate_mode === 'custom'"
              v-model.number="form.affiliate_rate_percent"
              type="number"
              min="0.01"
              max="100"
              step="0.01"
              :placeholder="t('admin.products.form.affiliateRateHint')"
              :disabled="!enabled.affiliate"
            />
          </div>
        </div>

        <!-- 支付渠道 -->
        <div v-if="paymentChannels.length > 0" class="space-y-2 rounded-lg border border-border p-3" :class="!enabled.payment_channel_ids && 'opacity-70'">
          <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
            <Checkbox v-model="enabled.payment_channel_ids" />
            <span>{{ t('admin.products.form.paymentChannels') }}</span>
          </label>
          <div class="flex flex-wrap gap-2">
            <div
              v-for="ch in paymentChannels"
              :key="ch.id"
              class="inline-flex items-center gap-1.5 rounded-lg border border-border px-3 py-1.5 text-xs select-none"
              :class="[
                enabled.payment_channel_ids ? 'cursor-pointer' : 'cursor-not-allowed',
                form.payment_channel_ids.includes(ch.id) ? 'bg-primary/10 border-primary text-primary' : 'text-muted-foreground',
              ]"
              @click="togglePaymentChannel(ch.id)"
            >
              <Checkbox
                :model-value="form.payment_channel_ids.includes(ch.id)"
                :disabled="!enabled.payment_channel_ids"
                @update:model-value="() => togglePaymentChannel(ch.id)"
                @click.stop
              />
              {{ ch.name }}
            </div>
          </div>
          <p class="text-[11px] text-muted-foreground">{{ t('admin.products.form.paymentChannelsTip') }}</p>
        </div>

        <!-- 商品图片素材 -->
        <div class="space-y-2 rounded-lg border border-border p-3" :class="!enabled.images && 'opacity-70'">
          <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
            <Checkbox v-model="enabled.images" />
            <span>{{ t('admin.products.form.images') }}</span>
          </label>
          <div :class="!enabled.images && 'pointer-events-none opacity-60'">
            <MediaPicker v-model="form.images" :multiple="true" scene="product" />
          </div>
          <p class="text-[11px] text-muted-foreground">{{ t('admin.products.batch.imagesHint') }}</p>
        </div>

        <!-- 商品标签 -->
        <div class="space-y-2 rounded-lg border border-border p-3" :class="!enabled.tags && 'opacity-70'">
          <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
            <Checkbox v-model="enabled.tags" />
            <span>{{ t('admin.products.form.tags') }}</span>
          </label>
          <div v-if="form.tags.length > 0" class="flex flex-wrap gap-1.5">
            <span
              v-for="(tag, idx) in form.tags"
              :key="idx"
              class="inline-flex items-center gap-1 rounded-md border border-border px-2.5 py-0.5 text-xs text-muted-foreground"
            >
              # {{ tag }}
              <button v-if="enabled.tags" type="button" class="text-muted-foreground hover:text-destructive" @click="removeTag(idx)">×</button>
            </span>
          </div>
          <div class="flex gap-2">
            <Input v-model="newTag" :placeholder="t('admin.products.form.tagsPlaceholder')" :disabled="!enabled.tags" @keydown.enter.prevent="addTag" />
            <Button type="button" variant="outline" :disabled="!enabled.tags" @click="addTag">{{ t('admin.products.actions.addTag') }}</Button>
          </div>
          <p class="text-[11px] text-muted-foreground">{{ t('admin.products.batch.tagsHint') }}</p>
        </div>

        <!-- 内部备注 -->
        <div class="space-y-2 rounded-lg border border-border p-3" :class="!enabled.admin_remark && 'opacity-70'">
          <label class="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer">
            <Checkbox v-model="enabled.admin_remark" />
            <span>{{ t('admin.products.form.adminRemark') }}</span>
          </label>
          <Textarea
            v-model="form.admin_remark"
            rows="2"
            :placeholder="t('admin.products.form.adminRemarkPlaceholder')"
            :disabled="!enabled.admin_remark"
          />
          <p class="text-[11px] text-muted-foreground">{{ t('admin.products.batch.adminRemarkHint') }}</p>
        </div>
      </div>

      <div class="flex flex-col-reverse gap-2 border-t border-border pt-4 sm:flex-row sm:justify-end">
        <Button type="button" variant="outline" @click="emit('update:modelValue', false)">{{ t('admin.common.cancel') }}</Button>
        <Button type="button" :disabled="submitting" @click="handleSubmit">
          {{ submitting ? t('admin.products.actions.submitting') : t('admin.products.actions.saveChanges') }}
        </Button>
      </div>
    </DialogScrollContent>
  </Dialog>
</template>
