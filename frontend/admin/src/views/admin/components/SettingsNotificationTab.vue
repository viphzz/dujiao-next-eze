<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { adminAPI } from '@/api/admin'
import type { AdminCategory, AdminProduct } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { buildAdminCategoryPath, createAdminCategoryMap, flattenAdminCategories } from '@/utils/category'
import { getLocalizedText } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'

const { t } = useI18n()
const router = useRouter()

const supportedLanguages = ['zh-CN', 'zh-TW', 'en-US'] as const
type SupportedLanguage = (typeof supportedLanguages)[number]

type NotificationLocalizedTemplate = { title: string; body: string }
type NotificationSceneTemplate = Record<SupportedLanguage, NotificationLocalizedTemplate>

interface NotificationData {
  default_locale: string
  dedupe_ttl_seconds: number
  inventory_alert_interval_seconds: number
  payment_order_alert_interval_seconds: number
  payment_order_alert_check_interval_seconds: number
  ignored_product_ids_text: string
  ignore_upstream_inventory_alerts: boolean
  ignored_category_ids: number[]
  upstream_only_imported_categories: boolean
  channels: {
    email: {
      enabled: boolean
      recipients_text: string
    }
    telegram: {
      enabled: boolean
      recipients_text: string
    }
    feishu: {
      enabled: boolean
      app_id: string
      app_secret: string
      has_app_secret: boolean
      receive_id_type: string
      recipients_text: string
    }
  }
  scenes: {
    wallet_recharge_success: boolean
    order_paid_success: boolean
    manual_fulfillment_pending: boolean
    exception_alert: boolean
    upstream_product_change: boolean
    customer_support_message: boolean
  }
  templates: {
    wallet_recharge_success: NotificationSceneTemplate
    order_paid_success: NotificationSceneTemplate
    manual_fulfillment_pending: NotificationSceneTemplate
    exception_alert: NotificationSceneTemplate
    upstream_product_change: NotificationSceneTemplate
    customer_support_message: NotificationSceneTemplate
  }
}

const props = defineProps<{
  data: NotificationData
  currentLang: SupportedLanguage
}>()

const emit = defineEmits<{
  saved: []
}>()

interface IgnoredProductEntry {
  id: number
  label: string
  categoryId: number
}

const submitting = ref(false)
const productOptionsLoading = ref(false)
const ignoringCategory = ref(false)
const ignoredListExpanded = ref(false)
const categories = ref<AdminCategory[]>([])
const selectedCategoryId = ref('all')
const productKeyword = ref('')
const productOptions = ref<AdminProduct[]>([])
const selectedIgnoredProductValue = ref('')
const ignoredProducts = ref<IgnoredProductEntry[]>([])

const categoryMap = computed(() => createAdminCategoryMap(categories.value))
const flattenedCategories = computed(() => flattenAdminCategories(categories.value))
const categoryOrderMap = computed(() => {
  const map = new Map<number, number>()
  flattenedCategories.value.forEach((item, idx) => map.set(item.category.id, idx))
  return map
})

const ignoredProductGroups = computed(() => {
  const groups = new Map<number, { categoryId: number; categoryName: string; items: IgnoredProductEntry[] }>()
  for (const item of ignoredProducts.value) {
    const cid = Number(item.categoryId || 0)
    if (!groups.has(cid)) {
      const cat = cid > 0 ? categoryMap.value.get(cid) : undefined
      const categoryName = cat
        ? buildAdminCategoryPath(cat, categoryMap.value, (c) => getLocalizedText(c.name))
        : t('admin.settings.notification.inventory.uncategorized')
      groups.set(cid, { categoryId: cid, categoryName, items: [] })
    }
    groups.get(cid)!.items.push(item)
  }
  return Array.from(groups.values()).sort((a, b) => {
    if (a.categoryId === 0) return 1
    if (b.categoryId === 0) return -1
    const orderA = categoryOrderMap.value.get(a.categoryId) ?? Number.MAX_SAFE_INTEGER
    const orderB = categoryOrderMap.value.get(b.categoryId) ?? Number.MAX_SAFE_INTEGER
    return orderA - orderB
  })
})

const createNotificationLocalizedTemplate = (): NotificationLocalizedTemplate => ({ title: '', body: '' })
const createNotificationSceneTemplate = (): NotificationSceneTemplate => ({
  'zh-CN': createNotificationLocalizedTemplate(),
  'zh-TW': createNotificationLocalizedTemplate(),
  'en-US': createNotificationLocalizedTemplate(),
})

const deepCloneTemplate = (src: NotificationSceneTemplate): NotificationSceneTemplate => {
  const result = createNotificationSceneTemplate()
  ;(['zh-CN', 'zh-TW', 'en-US'] as const).forEach((lang) => {
    result[lang].title = src[lang]?.title || ''
    result[lang].body = src[lang]?.body || ''
  })
  return result
}

const form = reactive({
  default_locale: 'zh-CN',
  dedupe_ttl_seconds: 300,
  inventory_alert_interval_seconds: 1800,
  payment_order_alert_interval_seconds: 1800,
  payment_order_alert_check_interval_seconds: 86400,
  ignored_product_ids_text: '',
  ignore_upstream_inventory_alerts: false,
  ignored_category_ids: [] as number[],
  upstream_only_imported_categories: false,
  channels: {
    email: {
      enabled: false,
      recipients_text: '',
    },
    telegram: {
      enabled: false,
      recipients_text: '',
    },
    feishu: {
      enabled: false,
      app_id: '',
      app_secret: '',
      has_app_secret: false,
      receive_id_type: 'chat_id',
      recipients_text: '',
    },
  },
  scenes: {
    wallet_recharge_success: true,
    order_paid_success: true,
    manual_fulfillment_pending: true,
    exception_alert: true,
    upstream_product_change: true,
    customer_support_message: true,
  },
  templates: {
    wallet_recharge_success: createNotificationSceneTemplate(),
    order_paid_success: createNotificationSceneTemplate(),
    manual_fulfillment_pending: createNotificationSceneTemplate(),
    exception_alert: createNotificationSceneTemplate(),
    upstream_product_change: createNotificationSceneTemplate(),
    customer_support_message: createNotificationSceneTemplate(),
  },
})

const isIgnoredCategory = (categoryId: number) => form.ignored_category_ids.includes(categoryId)
const toggleIgnoredCategory = (categoryId: number) => {
  if (isIgnoredCategory(categoryId)) {
    form.ignored_category_ids = form.ignored_category_ids.filter((id) => id !== categoryId)
  } else {
    form.ignored_category_ids = [...form.ignored_category_ids, categoryId]
  }
}

const syncFromProps = () => {
  form.default_locale = props.data.default_locale
  form.dedupe_ttl_seconds = props.data.dedupe_ttl_seconds
  form.inventory_alert_interval_seconds = props.data.inventory_alert_interval_seconds
  form.payment_order_alert_interval_seconds = props.data.payment_order_alert_interval_seconds
  form.payment_order_alert_check_interval_seconds = props.data.payment_order_alert_check_interval_seconds
  form.ignored_product_ids_text = props.data.ignored_product_ids_text
  form.ignore_upstream_inventory_alerts = !!props.data.ignore_upstream_inventory_alerts
  form.ignored_category_ids = Array.isArray(props.data.ignored_category_ids) ? [...props.data.ignored_category_ids] : []
  form.upstream_only_imported_categories = !!props.data.upstream_only_imported_categories
  form.channels.email.enabled = props.data.channels.email.enabled
  form.channels.email.recipients_text = props.data.channels.email.recipients_text
  form.channels.telegram.enabled = props.data.channels.telegram.enabled
  form.channels.telegram.recipients_text = props.data.channels.telegram.recipients_text
  form.channels.feishu.enabled = props.data.channels.feishu.enabled
  form.channels.feishu.app_id = props.data.channels.feishu.app_id
  form.channels.feishu.app_secret = ''
  form.channels.feishu.has_app_secret = props.data.channels.feishu.has_app_secret
  form.channels.feishu.receive_id_type = props.data.channels.feishu.receive_id_type || 'chat_id'
  form.channels.feishu.recipients_text = props.data.channels.feishu.recipients_text
  Object.assign(form.scenes, props.data.scenes)
  form.templates.wallet_recharge_success = deepCloneTemplate(props.data.templates.wallet_recharge_success)
  form.templates.order_paid_success = deepCloneTemplate(props.data.templates.order_paid_success)
  form.templates.manual_fulfillment_pending = deepCloneTemplate(props.data.templates.manual_fulfillment_pending)
  form.templates.exception_alert = deepCloneTemplate(props.data.templates.exception_alert)
  form.templates.upstream_product_change = deepCloneTemplate(props.data.templates.upstream_product_change)
  form.templates.customer_support_message = deepCloneTemplate(props.data.templates.customer_support_message)
}

syncFromProps()

const splitRecipients = (raw: string) => {
  return raw
    .split(/\r?\n|,/)
    .map((item) => item.trim())
    .filter((item) => item !== '')
}

const splitNumericIDs = (raw: string) => {
  const seen = new Set<number>()
  return raw
    .split(/\r?\n|,/)
    .map((item) => Number(item.trim()))
    .filter((item) => Number.isInteger(item) && item > 0)
    .filter((item) => {
      if (seen.has(item)) return false
      seen.add(item)
      return true
    })
}

const notifyErrorIfNeeded = (err: unknown, fallback: string) => {
  const known = err as Error & { __notified?: boolean }
  if (known?.__notified) return
  notifyError(known?.message || fallback)
}

const buildProductLabel = (product: AdminProduct) => {
  const name = getLocalizedText(product.title || {})
  return name ? `#${product.id} ${name}` : `#${product.id}`
}

const syncIgnoredProductIDsText = () => {
  form.ignored_product_ids_text = ignoredProducts.value.map((item) => String(item.id)).join('\n')
}

const syncIgnoredProductsFromText = async () => {
  const ids = splitNumericIDs(form.ignored_product_ids_text)
  if (ids.length === 0) {
    ignoredProducts.value = []
    return
  }
  const results = await Promise.all(
    ids.map(async (id): Promise<IgnoredProductEntry> => {
      try {
        const response = await adminAPI.getProduct(id, { skipErrorToast: true })
        const product = response.data?.data
        if (!product) return { id, label: `#${id}`, categoryId: 0 }
        return {
          id,
          label: buildProductLabel(product),
          categoryId: Number(product.category_id || product.category?.id || 0),
        }
      } catch {
        return { id, label: `#${id}`, categoryId: 0 }
      }
    }),
  )
  ignoredProducts.value = results
}

const loadCategories = async () => {
  try {
    const response = await adminAPI.getCategories({ page: 1, page_size: 200 })
    categories.value = Array.isArray(response.data?.data) ? response.data.data : []
  } catch {
    categories.value = []
  }
}

const searchProducts = async () => {
  productOptionsLoading.value = true
  try {
    const isHotFilter = selectedCategoryId.value === 'hot' ? true : undefined
    const categoryID =
      selectedCategoryId.value !== 'all' && selectedCategoryId.value !== 'hot'
        ? Number(selectedCategoryId.value)
        : undefined
    const response = await adminAPI.getProducts({
      page: 1,
      page_size: 20,
      category_id: categoryID && Number.isInteger(categoryID) && categoryID > 0 ? categoryID : undefined,
      is_hot: isHotFilter,
      search: productKeyword.value.trim() || undefined,
    })
    productOptions.value = Array.isArray(response.data?.data) ? response.data.data : []
  } catch (err) {
    notifyErrorIfNeeded(err, t('admin.settings.notification.inventory.searchFailed'))
  } finally {
    productOptionsLoading.value = false
  }
}

const ignoreCategoryProducts = async () => {
  if (selectedCategoryId.value === 'all') {
    notifyError(t('admin.settings.notification.inventory.categoryRequired'))
    return
  }
  const isHotFilter = selectedCategoryId.value === 'hot'
  const categoryID = isHotFilter ? undefined : Number(selectedCategoryId.value)
  if (!isHotFilter && (!Number.isInteger(categoryID) || (categoryID ?? 0) <= 0)) {
    notifyError(t('admin.settings.notification.inventory.categoryRequired'))
    return
  }
  ignoringCategory.value = true
  try {
    const fetched: AdminProduct[] = []
    let page = 1
    let totalPages = 1
    do {
      const response = await adminAPI.getProducts({
        page,
        page_size: 100,
        category_id: categoryID,
        is_hot: isHotFilter ? true : undefined,
      })
      const items = Array.isArray(response.data?.data) ? response.data.data : []
      fetched.push(...items)
      const pagination = response.data?.pagination as { total_page?: number } | undefined
      totalPages = Math.max(1, Number(pagination?.total_page || 1))
      page += 1
    } while (page <= totalPages)

    if (fetched.length === 0) {
      notifyError(t('admin.settings.notification.inventory.categoryEmpty'))
      return
    }

    const existingIDs = new Set(ignoredProducts.value.map((item) => item.id))
    const addedItems: IgnoredProductEntry[] = []
    for (const product of fetched) {
      if (!product.id || existingIDs.has(product.id)) continue
      existingIDs.add(product.id)
      addedItems.push({
        id: product.id,
        label: buildProductLabel(product),
        categoryId: Number(product.category_id || product.category?.id || 0),
      })
    }

    if (addedItems.length > 0) {
      ignoredProducts.value = [...ignoredProducts.value, ...addedItems]
      syncIgnoredProductIDsText()
    }
    notifySuccess(
      t('admin.settings.notification.inventory.ignoreCategorySuccess', {
        added: addedItems.length,
        total: fetched.length,
      }),
    )
  } catch (err) {
    notifyErrorIfNeeded(err, t('admin.settings.notification.inventory.ignoreCategoryFailed'))
  } finally {
    ignoringCategory.value = false
  }
}

const handleCategoryFilterChange = () => {
  selectedIgnoredProductValue.value = ''
  searchProducts()
}

onMounted(() => {
  loadCategories()
})

const addIgnoredProduct = () => {
  const productID = Number(selectedIgnoredProductValue.value)
  if (!Number.isInteger(productID) || productID <= 0) {
    notifyError(t('admin.settings.notification.inventory.productRequired'))
    return
  }
  if (ignoredProducts.value.some((item) => item.id === productID)) {
    return
  }
  const product = productOptions.value.find((item) => item.id === productID)
  ignoredProducts.value = [
    ...ignoredProducts.value,
    {
      id: productID,
      label: product ? buildProductLabel(product) : `#${productID}`,
      categoryId: Number(product?.category_id || product?.category?.id || 0),
    },
  ]
  syncIgnoredProductIDsText()
  selectedIgnoredProductValue.value = ''
}

const removeIgnoredProduct = (productID: number) => {
  ignoredProducts.value = ignoredProducts.value.filter((item) => item.id !== productID)
  syncIgnoredProductIDsText()
}

const clearIgnoredCategoryGroup = (categoryId: number) => {
  ignoredProducts.value = ignoredProducts.value.filter((item) => Number(item.categoryId || 0) !== categoryId)
  syncIgnoredProductIDsText()
}

void syncIgnoredProductsFromText()

watch(() => props.data, () => {
  syncFromProps()
  void syncIgnoredProductsFromText()
}, { deep: true })

const save = async () => {
  submitting.value = true
  try {
    syncIgnoredProductIDsText()
    const payload = {
      default_locale: form.default_locale,
      dedupe_ttl_seconds: Number(form.dedupe_ttl_seconds),
      inventory_alert_interval_seconds: Number(form.inventory_alert_interval_seconds),
      payment_order_alert_interval_seconds: Number(form.payment_order_alert_interval_seconds),
      payment_order_alert_check_interval_seconds: Number(form.payment_order_alert_check_interval_seconds),
      ignored_product_ids: splitNumericIDs(form.ignored_product_ids_text),
      ignore_upstream_inventory_alerts: form.ignore_upstream_inventory_alerts,
      ignored_category_ids: form.ignored_category_ids,
      upstream_only_imported_categories: form.upstream_only_imported_categories,
      channels: {
        email: {
          enabled: form.channels.email.enabled,
          recipients: splitRecipients(form.channels.email.recipients_text),
        },
        telegram: {
          enabled: form.channels.telegram.enabled,
          recipients: splitRecipients(form.channels.telegram.recipients_text),
        },
        feishu: {
          enabled: form.channels.feishu.enabled,
          app_id: form.channels.feishu.app_id.trim(),
          app_secret: form.channels.feishu.app_secret.trim(),
          receive_id_type: form.channels.feishu.receive_id_type,
          recipients: splitRecipients(form.channels.feishu.recipients_text),
        },
      },
      scenes: {
        wallet_recharge_success: form.scenes.wallet_recharge_success,
        order_paid_success: form.scenes.order_paid_success,
        manual_fulfillment_pending: form.scenes.manual_fulfillment_pending,
        exception_alert: form.scenes.exception_alert,
        upstream_product_change: form.scenes.upstream_product_change,
        customer_support_message: form.scenes.customer_support_message,
      },
      templates: form.templates,
    }
    await adminAPI.updateNotificationCenterSettings(payload)
    notifySuccess(t('admin.settings.alerts.saveSuccess'))
    emit('saved')
  } catch (err) {
    notifyErrorIfNeeded(err, t('admin.settings.alerts.saveFailed'))
  } finally {
    submitting.value = false
  }
}

defineExpose({ save, submitting })
</script>

<template>
  <div class="space-y-6">
    <div class="rounded-xl border border-border bg-card">
      <div class="border-b border-border bg-muted/40 px-6 py-4">
        <h2 class="text-lg font-semibold">{{ t('admin.settings.notification.title') }}</h2>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.notification.subtitle') }}</p>
      </div>

      <div class="space-y-6 p-6">
        <div class="grid grid-cols-1 gap-6 md:grid-cols-2">
          <div class="space-y-2">
            <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.defaultLocale') }}</label>
            <Select v-model="form.default_locale">
              <SelectTrigger class="h-10">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="zh-CN">{{ t('admin.common.lang.zhCN') }}</SelectItem>
                <SelectItem value="zh-TW">{{ t('admin.common.lang.zhTW') }}</SelectItem>
                <SelectItem value="en-US">{{ t('admin.common.lang.enUS') }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div class="space-y-2">
            <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.dedupeTTLSeconds') }}</label>
            <Input v-model.number="form.dedupe_ttl_seconds" type="number" min="30" max="86400" />
          </div>
        </div>

        <div class="rounded-xl border border-border bg-muted/20 p-4">
          <h3 class="text-sm font-semibold">{{ t('admin.settings.notification.inventory.title') }}</h3>
          <div class="mt-4 grid grid-cols-1 gap-6 md:grid-cols-2">
            <div class="space-y-2">
              <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.inventory.intervalSeconds') }}</label>
              <Input v-model.number="form.inventory_alert_interval_seconds" type="number" min="60" max="604800" />
              <p class="text-xs text-muted-foreground">{{ t('admin.settings.notification.inventory.intervalHint') }}</p>
            </div>
            <div class="space-y-2">
              <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.inventory.ignoredProducts') }}</label>
              <div class="rounded-lg border border-border bg-background/80 p-3">
                <div class="flex flex-col gap-2 sm:flex-row">
                  <Select v-model="selectedCategoryId" @update:model-value="handleCategoryFilterChange">
                    <SelectTrigger class="h-10 sm:w-[240px]">
                      <SelectValue :placeholder="t('admin.settings.notification.inventory.categoryPlaceholder')" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="all">{{ t('admin.settings.notification.inventory.allCategories') }}</SelectItem>
                      <SelectItem value="hot">{{ t('admin.settings.notification.inventory.hotCategory') }}</SelectItem>
                      <SelectItem
                        v-for="item in flattenedCategories"
                        :key="item.category.id"
                        :value="String(item.category.id)"
                        :class="item.depth > 0 ? 'pl-8 text-muted-foreground' : 'font-medium'"
                      >
                        {{
                          item.depth > 0
                            ? `└ ${getLocalizedText(item.category.name)}`
                            : getLocalizedText(item.category.name)
                        }}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  <Button
                    variant="secondary"
                    class="sm:w-auto"
                    :disabled="selectedCategoryId === 'all' || ignoringCategory"
                    @click="ignoreCategoryProducts"
                  >
                    {{ ignoringCategory ? t('admin.common.loading') : t('admin.settings.notification.inventory.ignoreCategoryAction') }}
                  </Button>
                </div>
                <div class="mt-3 flex flex-col gap-2 sm:flex-row">
                  <Input
                    v-model="productKeyword"
                    :placeholder="t('admin.settings.notification.inventory.searchPlaceholder')"
                    @keyup.enter="searchProducts"
                  />
                  <Button variant="outline" class="sm:w-auto" :disabled="productOptionsLoading" @click="searchProducts">
                    {{ productOptionsLoading ? t('admin.common.loading') : t('admin.settings.notification.inventory.searchAction') }}
                  </Button>
                </div>
                <div class="mt-3 flex flex-col gap-2 sm:flex-row">
                  <Select v-model="selectedIgnoredProductValue">
                    <SelectTrigger class="h-10">
                      <SelectValue :placeholder="t('admin.settings.notification.inventory.selectPlaceholder')" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem v-for="product in productOptions" :key="product.id" :value="String(product.id)">
                        {{ buildProductLabel(product) }}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  <Button variant="secondary" class="sm:w-auto" @click="addIgnoredProduct">
                    {{ t('admin.settings.notification.inventory.addAction') }}
                  </Button>
                </div>
                <div v-if="ignoredProducts.length > 0" class="mt-3 space-y-2.5">
                  <div class="flex items-center justify-between gap-2 rounded-md border border-border/80 bg-muted/30 px-3 py-2">
                    <span class="text-xs font-medium text-foreground">
                      {{ t('admin.settings.notification.inventory.ignoredSummary', { count: ignoredProducts.length }) }}
                    </span>
                    <button
                      type="button"
                      class="text-xs font-medium text-primary hover:underline"
                      @click="ignoredListExpanded = !ignoredListExpanded"
                    >
                      {{
                        ignoredListExpanded
                          ? t('admin.settings.notification.inventory.collapseIgnoredList')
                          : t('admin.settings.notification.inventory.expandIgnoredList')
                      }}
                    </button>
                  </div>
                  <div v-if="ignoredListExpanded" class="max-h-72 space-y-2.5 overflow-y-auto pr-1">
                    <div
                      v-for="group in ignoredProductGroups"
                      :key="group.categoryId"
                      class="rounded-md border border-border/70 bg-muted/15 p-2.5"
                    >
                      <div class="mb-2 flex items-center justify-between gap-2">
                        <span class="text-xs font-semibold text-foreground">
                          {{ group.categoryName }} ({{ group.items.length }})
                        </span>
                        <button
                          type="button"
                          class="text-[11px] text-muted-foreground hover:text-destructive"
                          @click="clearIgnoredCategoryGroup(group.categoryId)"
                        >
                          {{ t('admin.settings.notification.inventory.clearCategoryIgnored') }}
                        </button>
                      </div>
                      <div class="flex flex-wrap gap-1.5">
                        <button
                          v-for="product in group.items"
                          :key="product.id"
                          type="button"
                          class="inline-flex items-center gap-1.5 rounded-full border border-border bg-background px-2.5 py-1 text-xs text-foreground hover:border-destructive/50"
                          @click="removeIgnoredProduct(product.id)"
                        >
                          <span>{{ product.label }}</span>
                          <span class="text-muted-foreground">×</span>
                        </button>
                      </div>
                    </div>
                  </div>
                </div>
                <p v-else class="mt-3 text-xs text-muted-foreground">
                  {{ t('admin.settings.notification.inventory.emptyIgnoredProducts') }}
                </p>
              </div>
              <p class="text-xs text-muted-foreground">{{ t('admin.settings.notification.inventory.ignoredProductIDsHint') }}</p>
            </div>
            <div class="flex items-center justify-between gap-4 rounded-lg border border-border/80 bg-muted/20 px-4 py-3">
              <div class="space-y-0.5">
                <div class="text-sm font-medium">{{ t('admin.settings.notification.inventory.ignoreUpstreamTitle') }}</div>
                <p class="text-xs text-muted-foreground">{{ t('admin.settings.notification.inventory.ignoreUpstreamHint') }}</p>
              </div>
              <Switch v-model="form.ignore_upstream_inventory_alerts" />
            </div>
            <div class="space-y-2 rounded-lg border border-border/80 bg-muted/20 p-4">
              <div class="flex items-center justify-between gap-2">
                <div>
                  <div class="text-sm font-medium">{{ t('admin.settings.notification.inventory.ignoredCategoriesTitle') }}</div>
                  <p class="text-xs text-muted-foreground">{{ t('admin.settings.notification.inventory.ignoredCategoriesHint') }}</p>
                </div>
                <Button
                  v-if="form.ignored_category_ids.length > 0"
                  type="button"
                  size="sm"
                  variant="ghost"
                  class="h-7 px-2 text-xs text-muted-foreground"
                  @click="form.ignored_category_ids = []"
                >
                  {{ t('admin.settings.notification.inventory.clearIgnoredCategories') }}
                </Button>
              </div>
              <div v-if="flattenedCategories.length === 0" class="text-xs text-muted-foreground">
                {{ t('admin.settings.notification.inventory.noCategoriesAvailable') }}
              </div>
              <div v-else class="flex flex-wrap gap-2 pt-1">
                <button
                  v-for="item in flattenedCategories"
                  :key="`ignored-cat-${item.category.id}`"
                  type="button"
                  class="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs transition-colors"
                  :class="[
                    item.depth > 0 ? 'ml-2' : 'font-medium',
                    isIgnoredCategory(item.category.id)
                      ? 'border-primary bg-primary/10 text-primary'
                      : 'border-border bg-background text-foreground hover:bg-muted/60',
                  ]"
                  @click="toggleIgnoredCategory(item.category.id)"
                >
                  <span>{{ item.depth > 0 ? `└ ${getLocalizedText(item.category.name)}` : getLocalizedText(item.category.name) }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <div class="rounded-xl border border-border bg-muted/20 p-4">
          <h3 class="text-sm font-semibold">{{ t('admin.settings.notification.paymentOrder.title') }}</h3>
          <div class="mt-4 grid grid-cols-1 gap-6 md:grid-cols-2">
            <div class="space-y-2">
              <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.paymentOrder.checkIntervalSeconds') }}</label>
              <Input v-model.number="form.payment_order_alert_check_interval_seconds" type="number" min="60" max="604800" />
              <p class="text-xs text-muted-foreground">{{ t('admin.settings.notification.paymentOrder.checkIntervalHint') }}</p>
            </div>
            <div class="space-y-2">
              <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.paymentOrder.intervalSeconds') }}</label>
              <Input v-model.number="form.payment_order_alert_interval_seconds" type="number" min="60" max="604800" />
              <p class="text-xs text-muted-foreground">{{ t('admin.settings.notification.paymentOrder.intervalHint') }}</p>
            </div>
          </div>
        </div>

        <div class="grid grid-cols-1 gap-6 md:grid-cols-2">
          <div class="rounded-xl border border-border">
            <div class="border-b border-border bg-muted/30 px-4 py-3">
              <h3 class="text-sm font-semibold">{{ t('admin.settings.notification.channels.email.title') }}</h3>
            </div>
            <div class="space-y-3 p-4">
              <div class="flex items-center gap-2">
                <Switch v-model="form.channels.email.enabled" />
                <Label class="text-sm">{{ t('admin.settings.notification.channels.email.enabled') }}</Label>
              </div>
              <div class="space-y-2">
                <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.channels.email.recipients') }}</label>
                <Textarea
                  v-model="form.channels.email.recipients_text"
                  rows="5"
                  :placeholder="t('admin.settings.notification.channels.email.recipientsPlaceholder')"
                />
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border">
            <div class="border-b border-border bg-muted/30 px-4 py-3">
              <h3 class="text-sm font-semibold">{{ t('admin.settings.notification.channels.telegram.title') }}</h3>
            </div>
            <div class="space-y-3 p-4">
              <div class="flex items-center gap-2">
                <Switch v-model="form.channels.telegram.enabled" />
                <Label class="text-sm">{{ t('admin.settings.notification.channels.telegram.enabled') }}</Label>
              </div>
              <div class="space-y-2">
                <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.channels.telegram.recipients') }}</label>
                <Textarea
                  v-model="form.channels.telegram.recipients_text"
                  rows="5"
                  :placeholder="t('admin.settings.notification.channels.telegram.recipientsPlaceholder')"
                />
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border md:col-span-2">
            <div class="border-b border-border bg-muted/30 px-4 py-3">
              <h3 class="text-sm font-semibold">{{ t('admin.settings.notification.channels.feishu.title') }}</h3>
              <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.notification.channels.feishu.subtitle') }}</p>
            </div>
            <div class="space-y-4 p-4">
              <div class="flex items-center gap-2">
                <Switch v-model="form.channels.feishu.enabled" />
                <Label class="text-sm">{{ t('admin.settings.notification.channels.feishu.enabled') }}</Label>
              </div>
              <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
                <div class="space-y-2">
                  <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.channels.feishu.appID') }}</label>
                  <Input
                    v-model="form.channels.feishu.app_id"
                    :placeholder="t('admin.settings.notification.channels.feishu.appIDPlaceholder')"
                    autocomplete="off"
                  />
                </div>
                <div class="space-y-2">
                  <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.channels.feishu.appSecret') }}</label>
                  <Input
                    v-model="form.channels.feishu.app_secret"
                    type="password"
                    :placeholder="t('admin.settings.notification.channels.feishu.appSecretPlaceholder')"
                    autocomplete="new-password"
                  />
                  <p class="text-xs text-muted-foreground">
                    {{ t(form.channels.feishu.has_app_secret
                      ? 'admin.settings.notification.channels.feishu.appSecretHintKeep'
                      : 'admin.settings.notification.channels.feishu.appSecretHintEmpty') }}
                  </p>
                </div>
              </div>
              <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
                <div class="space-y-2">
                  <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.channels.feishu.receiveIDType') }}</label>
                  <Select v-model="form.channels.feishu.receive_id_type">
                    <SelectTrigger class="h-10">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="chat_id">{{ t('admin.settings.notification.channels.feishu.receiveIDTypes.chatID') }}</SelectItem>
                      <SelectItem value="open_id">{{ t('admin.settings.notification.channels.feishu.receiveIDTypes.openID') }}</SelectItem>
                      <SelectItem value="user_id">{{ t('admin.settings.notification.channels.feishu.receiveIDTypes.userID') }}</SelectItem>
                      <SelectItem value="union_id">{{ t('admin.settings.notification.channels.feishu.receiveIDTypes.unionID') }}</SelectItem>
                      <SelectItem value="email">{{ t('admin.settings.notification.channels.feishu.receiveIDTypes.email') }}</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div class="space-y-2">
                  <label class="text-xs font-medium text-muted-foreground">{{ t('admin.settings.notification.channels.feishu.recipients') }}</label>
                  <Textarea
                    v-model="form.channels.feishu.recipients_text"
                    rows="4"
                    :placeholder="t('admin.settings.notification.channels.feishu.recipientsPlaceholder')"
                  />
                </div>
              </div>
              <p class="text-xs text-muted-foreground">{{ t('admin.settings.notification.channels.feishu.permissionHint') }}</p>
            </div>
          </div>
        </div>

        <div class="rounded-xl border border-border bg-muted/20 p-4">
          <h3 class="text-sm font-semibold">{{ t('admin.settings.notification.scenes.title') }}</h3>
          <div class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
            <div class="flex items-center gap-2 text-sm">
              <Switch v-model="form.scenes.wallet_recharge_success" />
              <Label class="text-sm">{{ t('admin.settings.notification.scenes.walletRechargeSuccess') }}</Label>
            </div>
            <div class="flex items-center gap-2 text-sm">
              <Switch v-model="form.scenes.order_paid_success" />
              <Label class="text-sm">{{ t('admin.settings.notification.scenes.orderPaidSuccess') }}</Label>
            </div>
            <div class="flex items-center gap-2 text-sm">
              <Switch v-model="form.scenes.manual_fulfillment_pending" />
              <Label class="text-sm">{{ t('admin.settings.notification.scenes.manualFulfillmentPending') }}</Label>
            </div>
            <div class="flex items-center gap-2 text-sm">
              <Switch v-model="form.scenes.exception_alert" />
              <Label class="text-sm">{{ t('admin.settings.notification.scenes.exceptionAlert') }}</Label>
            </div>
            <div class="flex items-center gap-2 text-sm">
              <Switch v-model="form.scenes.upstream_product_change" />
              <Label class="text-sm">{{ t('admin.settings.notification.scenes.upstreamProductChange') }}</Label>
            </div>
            <div class="flex items-center gap-2 text-sm">
              <Switch v-model="form.scenes.customer_support_message" />
              <Label class="text-sm">{{ t('admin.settings.notification.scenes.customerSupportMessage') }}</Label>
            </div>
          </div>
          <div class="mt-4 flex flex-col gap-2 rounded-lg border border-border bg-background/80 p-3 sm:flex-row sm:items-center sm:justify-between">
            <p class="text-xs text-muted-foreground">
              {{ t('admin.settings.notification.scenes.upstreamMonitorConfigMovedHint') }}
            </p>
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="shrink-0"
              @click="router.push('/upstream-monitor')"
            >
              {{ t('admin.settings.notification.scenes.goToUpstreamMonitor') }}
            </Button>
          </div>
          <p class="mt-3 text-xs text-muted-foreground">{{ t('admin.settings.notification.scenes.exceptionThresholdHint') }}</p>
        </div>

        <div class="rounded-xl border border-border">
          <div class="flex flex-col gap-2 border-b border-border bg-muted/30 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
            <h3 class="text-sm font-semibold">{{ t('admin.settings.notification.templates.title') }}</h3>
            <span class="w-fit rounded bg-muted px-2 py-1 text-xs text-muted-foreground">{{ currentLang }}</span>
          </div>
          <div class="space-y-4 p-4">
            <div class="rounded-lg border border-border bg-muted/10 p-4">
              <h4 class="text-sm font-medium">{{ t('admin.settings.notification.scenes.walletRechargeSuccess') }}</h4>
              <div class="mt-3 space-y-2">
                <Input v-model="form.templates.wallet_recharge_success[currentLang].title" :placeholder="t('admin.settings.notification.templates.titlePlaceholder')" />
                <Textarea v-model="form.templates.wallet_recharge_success[currentLang].body" rows="4" :placeholder="t('admin.settings.notification.templates.bodyPlaceholder')" />
              </div>
            </div>

            <div class="rounded-lg border border-border bg-muted/10 p-4">
              <h4 class="text-sm font-medium">{{ t('admin.settings.notification.scenes.orderPaidSuccess') }}</h4>
              <div class="mt-3 space-y-2">
                <Input v-model="form.templates.order_paid_success[currentLang].title" :placeholder="t('admin.settings.notification.templates.titlePlaceholder')" />
                <Textarea v-model="form.templates.order_paid_success[currentLang].body" rows="4" :placeholder="t('admin.settings.notification.templates.bodyPlaceholder')" />
              </div>
            </div>

            <div class="rounded-lg border border-border bg-muted/10 p-4">
              <h4 class="text-sm font-medium">{{ t('admin.settings.notification.scenes.manualFulfillmentPending') }}</h4>
              <div class="mt-3 space-y-2">
                <Input v-model="form.templates.manual_fulfillment_pending[currentLang].title" :placeholder="t('admin.settings.notification.templates.titlePlaceholder')" />
                <Textarea v-model="form.templates.manual_fulfillment_pending[currentLang].body" rows="4" :placeholder="t('admin.settings.notification.templates.bodyPlaceholder')" />
              </div>
            </div>

            <div class="rounded-lg border border-border bg-muted/10 p-4">
              <h4 class="text-sm font-medium">{{ t('admin.settings.notification.scenes.exceptionAlert') }}</h4>
              <div class="mt-3 space-y-2">
                <Input v-model="form.templates.exception_alert[currentLang].title" :placeholder="t('admin.settings.notification.templates.titlePlaceholder')" />
                <Textarea v-model="form.templates.exception_alert[currentLang].body" rows="4" :placeholder="t('admin.settings.notification.templates.bodyPlaceholder')" />
              </div>
            </div>

            <div class="rounded-lg border border-border bg-muted/10 p-4">
              <h4 class="text-sm font-medium">{{ t('admin.settings.notification.scenes.upstreamProductChange') }}</h4>
              <div class="mt-3 space-y-2">
                <Input v-model="form.templates.upstream_product_change[currentLang].title" :placeholder="t('admin.settings.notification.templates.titlePlaceholder')" />
                <Textarea v-model="form.templates.upstream_product_change[currentLang].body" rows="4" :placeholder="t('admin.settings.notification.templates.bodyPlaceholder')" />
              </div>
              <p class="mt-2 text-xs text-muted-foreground">{{ t('admin.settings.notification.templates.variableHint') }}</p>
            </div>

            <div class="rounded-lg border border-border bg-muted/10 p-4">
              <h4 class="text-sm font-medium">{{ t('admin.settings.notification.scenes.customerSupportMessage') }}</h4>
              <div class="mt-3 space-y-2">
                <Input v-model="form.templates.customer_support_message[currentLang].title" :placeholder="t('admin.settings.notification.templates.titlePlaceholder')" />
                <Textarea v-model="form.templates.customer_support_message[currentLang].body" rows="4" :placeholder="t('admin.settings.notification.templates.bodyPlaceholder')" />
              </div>
              <p class="mt-2 text-xs text-muted-foreground">{{ t('admin.settings.notification.templates.variableHint') }}</p>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
