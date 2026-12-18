<template>
  <div class="mx-auto w-full max-w-[1280px] px-4 sm:px-6">
    <div class="flex flex-col items-start gap-6 lg:flex-row">
      <!-- 左侧：分类导航卡（仅桌面端显示，吸顶） -->
      <aside class="hidden shrink-0 lg:sticky lg:top-[88px] lg:block lg:w-[264px]">
        <div class="pure-card p-5">
          <div class="text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
            {{ t('pure.categoriesEyebrow') }}
          </div>
          <h2 class="mt-0.5 text-[20px] font-bold tracking-[-0.02em] text-[var(--pure-ink)]">
            {{ t('pure.categoriesTitle') }}
          </h2>

          <PureCategoryList
            :loading="loading"
            :categories="categories"
            :groups="categoryTreeItems"
            :selected-key="selectedCategoryKey"
            :total-count="allTotalCount"
            :hot-count="showHotCategory ? hotCount : 0"
            :show-count="showCategoryCount"
            @select="selectCategory"
          />
        </div>
      </aside>

      <section class="pure-card w-full min-w-0 flex-1 p-5 sm:p-6">
        <div class="flex flex-col justify-between gap-4 pb-5 lg:flex-row lg:items-center">
          <div class="min-w-0">
            <div class="text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
              {{ t('pure.catalogEyebrow') }}
            </div>
            <h1 class="mt-0.5 truncate text-[22px] font-bold tracking-[-0.02em] text-[var(--pure-ink)]">
              {{ activeCategoryTitle }}
            </h1>
          </div>

          <div class="flex w-full items-center gap-2 lg:w-auto">
            <!-- 手机端：与搜索框水平并排的分类触发按钮 -->
            <button
              type="button"
              class="flex h-10 shrink-0 items-center gap-1.5 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-soft)] px-3.5 text-xs font-semibold text-[var(--pure-ink)] transition-colors hover:border-[var(--pure-border-strong)] lg:hidden"
              @click="mobileCategoryDrawerOpen = true"
            >
              <SlidersHorizontal class="h-3.5 w-3.5 shrink-0 text-[var(--pure-ink-2)]" />
              <span>{{ t('pure.categoryShort') }}</span>
            </button>

            <form
              class="flex min-w-0 flex-1 items-center gap-1.5 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] p-1 pl-3 transition-colors focus-within:border-[var(--pure-ink)] sm:gap-2 sm:pl-3.5 lg:w-[320px] lg:flex-none"
              @submit.prevent="applySearch"
            >
              <Search class="h-4 w-4 shrink-0 text-[var(--pure-ink-3)]" />
              <input
                v-model="searchInput"
                type="search"
                class="pure-search-input h-8 min-w-0 flex-1 bg-transparent text-[13px] text-[var(--pure-ink)] outline-none placeholder:text-[var(--pure-ink-3)]"
                :placeholder="t('pure.searchPlaceholder')"
                :aria-label="t('pure.searchPlaceholder')"
                @keydown.esc="clearSearch"
              />
              <button
                v-if="searchInput"
                type="button"
                class="grid h-6 w-6 shrink-0 place-items-center rounded-full text-[var(--pure-ink-3)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]"
                :aria-label="t('products.clearFilters')"
                @click="clearSearch"
              >
                <X class="h-3.5 w-3.5" />
              </button>
              <button
                type="submit"
                class="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full bg-[var(--pure-ink)] px-3 text-xs font-medium text-[var(--ui-text-on-accent)] transition-colors hover:bg-[var(--pure-ink-hover)] sm:px-3.5"
              >
                <Search class="h-3.5 w-3.5" />
                <span class="hidden sm:inline">{{ t('pure.searchButton') }}</span>
              </button>
            </form>
          </div>
        </div>

        <div v-if="loading" class="space-y-3 py-2">
          <div class="h-10 rounded-xl bg-[var(--pure-bg-soft)]"></div>
          <div v-for="i in 5" :key="`d-skel-${i}`" class="h-16 rounded-xl bg-[var(--pure-bg-soft)]/60 animate-pulse"></div>
        </div>

        <template v-else-if="products.length > 0">
          <div class="hidden md:block">
          <div class="grid grid-cols-[minmax(0,1fr)_116px_96px_104px_104px] items-center rounded-xl bg-[var(--pure-bg-soft)] px-4 py-2.5 text-xs font-medium text-[var(--pure-ink-3)]">
            <span>{{ t('pure.colProduct') }}</span>
            <span class="text-center">{{ t('pure.colPrice') }}</span>
            <span class="text-center">{{ t('pure.colStock') }}</span>
            <span class="text-center">{{ t('pure.colSpecs') }}</span>
            <span></span>
          </div>

          <div class="divide-y divide-[var(--pure-border)]">
            <div
              v-for="product in products"
              :key="`d-${product.id}`"
              class="grid grid-cols-[minmax(0,1fr)_116px_96px_104px_104px] items-center px-4 py-4 transition-colors hover:bg-[var(--pure-bg-soft)]/45"
              :class="isSoldOut(product) && 'opacity-70'"
            >
              <div class="flex min-w-0 items-center gap-3.5 pr-4">
                <RouterLink
                  :to="`/products/${product.slug}`"
                  class="pure-icon-stage grid h-11 w-11 shrink-0 place-items-center overflow-hidden rounded-xl border border-[var(--pure-border)] p-1"
                >
                  <img
                    v-if="productImage(product)"
                    :src="productImage(product)"
                    :alt="getLocalizedText(product.title)"
                    loading="lazy"
                    class="h-full w-full rounded-lg object-contain"
                  />
                  <span v-else class="text-sm font-bold text-[var(--pure-ink-2)]">
                    {{ productMonogram(product) }}
                  </span>
                </RouterLink>

                <div class="min-w-0 flex-1">
                  <RouterLink
                    :to="`/products/${product.slug}`"
                    class="block truncate text-[15px] font-medium text-[var(--pure-ink)] transition-colors hover:opacity-75"
                  >
                    {{ getLocalizedText(product.title) }}
                  </RouterLink>

                  <div class="mt-1 flex flex-wrap items-center gap-1.5">
                    <span
                      class="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium"
                      :style="product.fulfillment_type === 'auto'
                        ? { backgroundColor: 'var(--pure-auto-bg)', color: 'var(--pure-auto-ink)' }
                        : { backgroundColor: 'var(--pure-manual-bg)', color: 'var(--pure-manual-ink)' }"
                    >
                      {{ getFulfillmentTypeLabel(product.fulfillment_type) }}
                    </span>
                  </div>
                </div>
              </div>

              <div class="text-center tabular-nums">
                <span class="text-[15px] font-bold text-[var(--pure-ink)]">
                  {{ formatProductPrice(product) }}
                </span>
              </div>

              <div
                v-if="showStockBadge"
                class="text-center text-xs font-medium"
                :class="isSoldOut(product) ? 'text-[var(--pure-ink-3)]' : 'text-[var(--pure-ink-2)]'"
              >
                {{ formatProductStock(product) }}
              </div>
              <div v-else class="text-center text-xs text-[var(--pure-ink-3)]">-</div>

              <div v-if="showSpecBadge" class="text-center text-xs text-[var(--pure-ink-2)] tabular-nums">
                {{ formatSpecsLabel(product) }}
              </div>
              <div v-else class="text-center text-xs text-[var(--pure-ink-3)]">-</div>

              <div class="flex justify-end">
                <RouterLink
                  v-if="!isSoldOut(product)"
                  :to="`/products/${product.slug}`"
                  class="inline-flex h-8.5 items-center justify-center gap-1.5 rounded-full bg-[var(--pure-ink)] px-4 text-xs font-medium text-[var(--ui-text-on-accent)] transition-colors hover:bg-[var(--pure-ink-hover)]"
                >
                  <ShoppingBag class="h-3.5 w-3.5" />
                  <span>{{ t('pure.buyNow') }}</span>
                </RouterLink>
                <span
                  v-else
                  class="inline-flex h-8.5 cursor-not-allowed items-center justify-center gap-1.5 rounded-full px-4 text-xs font-medium"
                  :style="{ backgroundColor: 'var(--pure-soldout-bg)', color: 'var(--pure-soldout-ink)' }"
                >
                  <Ban class="h-3.5 w-3.5" />
                  <span>{{ t('pure.soldOut') }}</span>
                </span>
              </div>
            </div>
          </div>
          </div>

          <!-- 移动端紧凑列表 -->
          <div class="divide-y divide-[var(--pure-border)] md:hidden">
            <div
              v-for="product in products"
              :key="`m-${product.id}`"
              class="flex items-center gap-3 py-3.5"
              :class="isSoldOut(product) && 'opacity-70'"
            >
              <RouterLink
                :to="`/products/${product.slug}`"
                class="pure-icon-stage grid h-11 w-11 shrink-0 place-items-center overflow-hidden rounded-xl border border-[var(--pure-border)] p-1"
              >
                <img
                  v-if="productImage(product)"
                  :src="productImage(product)"
                  :alt="getLocalizedText(product.title)"
                  loading="lazy"
                  class="h-full w-full rounded-lg object-contain"
                />
                <span v-else class="text-sm font-bold text-[var(--pure-ink-2)]">
                  {{ productMonogram(product) }}
                </span>
              </RouterLink>

              <div class="min-w-0 flex-1">
                <RouterLink
                  :to="`/products/${product.slug}`"
                  class="block truncate text-sm font-semibold text-[var(--pure-ink)]"
                >
                  {{ getLocalizedText(product.title) }}
                </RouterLink>
                <div class="mt-1 flex flex-wrap items-center gap-2 text-xs">
                  <span
                    class="inline-flex items-center rounded-full px-2 py-0.5 text-[10.5px] font-medium"
                    :style="product.fulfillment_type === 'auto'
                      ? { backgroundColor: 'var(--pure-auto-bg)', color: 'var(--pure-auto-ink)' }
                      : { backgroundColor: 'var(--pure-manual-bg)', color: 'var(--pure-manual-ink)' }"
                  >
                    {{ getFulfillmentTypeLabel(product.fulfillment_type) }}
                  </span>
                  <span class="font-bold text-[var(--pure-ink)] tabular-nums">{{ formatProductPrice(product) }}</span>
                  <span v-if="showStockBadge" class="text-[var(--pure-ink-3)]">{{ formatProductStock(product) }}</span>
                  <span v-if="showSpecBadge" class="text-[var(--pure-ink-3)]">· {{ formatSpecsLabel(product) }}</span>
                </div>
              </div>

              <RouterLink
                v-if="!isSoldOut(product)"
                :to="`/products/${product.slug}`"
                class="inline-flex h-8 shrink-0 items-center justify-center rounded-full bg-[var(--pure-ink)] px-3.5 text-xs font-medium text-[var(--ui-text-on-accent)]"
              >
                {{ t('pure.buyNow') }}
              </RouterLink>
              <span
                v-else
                class="inline-flex h-8 shrink-0 items-center justify-center rounded-full px-3 text-xs font-medium"
                :style="{ backgroundColor: 'var(--pure-soldout-bg)', color: 'var(--pure-soldout-ink)' }"
              >
                {{ t('pure.soldOut') }}
              </span>
            </div>
          </div>

          <nav
            v-if="totalPages > 1 || customPageSize !== null"
            :aria-label="t('pagination.label')"
            class="mt-5 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--pure-border)] pt-4"
          >
            <button
              type="button"
              :disabled="currentPage <= 1 || loading"
              class="inline-flex h-8.5 items-center justify-center rounded-full border border-[var(--pure-border)] px-4 text-xs font-medium text-[var(--pure-ink)] transition-colors hover:bg-[var(--pure-bg-soft)] disabled:cursor-not-allowed disabled:opacity-45"
              @click="goToPage(currentPage - 1)"
            >
              {{ t('pagination.previous') }}
            </button>

            <div class="flex flex-wrap items-center justify-center gap-2.5">
              <span class="text-xs font-medium text-[var(--pure-ink-2)] tabular-nums">
                {{ currentPage }} / {{ totalPages }}
              </span>
              <label class="flex items-center gap-1.5">
                <span class="text-xs text-[var(--pure-ink-3)]">{{ t('pagination.perPage') }}</span>
                <select
                  :value="pageSize"
                  :disabled="loading"
                  :aria-label="t('pagination.perPage')"
                  class="h-8 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-2.5 text-xs font-medium text-[var(--pure-ink)] tabular-nums outline-none transition-colors focus:border-[var(--pure-ink)] disabled:cursor-not-allowed disabled:opacity-45"
                  @change="handlePageSizeChange"
                >
                  <option v-for="size in pageSizeOptions" :key="`d-ps-${size}`" :value="size">
                    {{ size }}
                  </option>
                </select>
                <span class="text-xs text-[var(--pure-ink-3)]">{{ t('pagination.itemsUnit') }}</span>
              </label>
            </div>

            <button
              type="button"
              :disabled="currentPage >= totalPages || loading"
              class="inline-flex h-8.5 items-center justify-center rounded-full border border-[var(--pure-border)] px-4 text-xs font-medium text-[var(--pure-ink)] transition-colors hover:bg-[var(--pure-bg-soft)] disabled:cursor-not-allowed disabled:opacity-45"
              @click="goToPage(currentPage + 1)"
            >
              {{ t('pagination.next') }}
            </button>
          </nav>
        </template>

        <div v-else class="flex flex-col items-center justify-center py-16 text-center">
          <Package class="h-10 w-10 text-[var(--pure-ink-3)] opacity-60" />
          <p class="mt-3 text-sm font-medium text-[var(--pure-ink-2)]">{{ t('pure.emptyProducts') }}</p>
          <button
            v-if="searchInput || selectedCategoryKey !== 'all'"
            type="button"
            class="mt-4 inline-flex h-8.5 items-center rounded-full border border-[var(--pure-border)] px-4 text-xs font-medium text-[var(--pure-ink)] hover:bg-[var(--pure-bg-soft)]"
            @click="resetFilters"
          >
            {{ t('products.clearFilters') }}
          </button>
        </div>
      </section>
    </div>

    <!-- 手机端左侧弹出分类抽屉 -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition-opacity duration-200 ease-out"
        enter-from-class="opacity-0"
        enter-to-class="opacity-100"
        leave-active-class="transition-opacity duration-150 ease-in"
        leave-from-class="opacity-100"
        leave-to-class="opacity-0"
      >
        <div
          v-if="mobileCategoryDrawerOpen"
          class="fixed inset-0 z-[60] bg-black/40 backdrop-blur-[2px] lg:hidden"
          @click="mobileCategoryDrawerOpen = false"
        ></div>
      </Transition>

      <Transition
        enter-active-class="transition-transform duration-200 ease-out"
        enter-from-class="-translate-x-full"
        enter-to-class="translate-x-0"
        leave-active-class="transition-transform duration-150 ease-in"
        leave-from-class="translate-x-0"
        leave-to-class="-translate-x-full"
      >
        <div
          v-if="mobileCategoryDrawerOpen"
          class="fixed inset-y-0 left-0 z-[70] w-[280px] max-w-[82vw] overflow-y-auto rounded-r-3xl border-r border-[var(--pure-border)] bg-[var(--pure-bg-surface)] p-5 shadow-2xl lg:hidden"
        >
          <div class="flex items-start justify-between gap-2">
            <div>
              <div class="text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
                {{ t('pure.categoriesEyebrow') }}
              </div>
              <h2 class="mt-0.5 text-[20px] font-bold tracking-[-0.02em] text-[var(--pure-ink)]">
                {{ t('pure.categoriesTitle') }}
              </h2>
            </div>
            <button
              type="button"
              class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-[var(--pure-bg-soft)] text-[var(--pure-ink)]"
              :aria-label="t('common.cancel')"
              @click="mobileCategoryDrawerOpen = false"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <PureCategoryList
            :loading="loading"
            :categories="categories"
            :groups="categoryTreeItems"
            :selected-key="selectedCategoryKey"
            :total-count="allTotalCount"
            :hot-count="showHotCategory ? hotCount : 0"
            :show-count="showCategoryCount"
            @select="selectCategory"
          />
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Ban, Package, Search, ShoppingBag, SlidersHorizontal, X } from 'lucide-vue-next'
import { categoryAPI, productAPI } from '../../../api'
import { useLocalized, useProductLabels } from '../../../composables/useProduct'
import { useAppStore } from '../../../stores/app'
import { buildCategoryGroups, normalizeCategoryParentId, type PublicCategory } from '../../../utils/category'
import { getFirstImageUrl, getImageUrl } from '../../../utils/image'
import { amountToCents, centsToAmount } from '../../../utils/money'
import { isPureMockEnabled, MOCK_CATEGORIES, MOCK_PRODUCTS } from '../utils/mockCatalog'
import PureCategoryList, { type PureCategoryGroupItem, type PureCategorySelection } from './PureCategoryList.vue'

const emit = defineEmits<{
  categoryName: [name: string]
}>()

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const { getLocalizedText, siteCurrency } = useLocalized()
const { getFulfillmentTypeLabel, getStockStatusLabel, isSoldOut, getCardExclusivePrice } = useProductLabels()

const pureConfig = computed(() => (appStore.config?.pure_template_config || {}) as Record<string, unknown>)
const defaultPageSize = computed(() => {
  const n = Number(pureConfig.value?.page_size)
  if (Number.isFinite(n) && n >= 5 && n <= 50) return Math.trunc(n)
  return 10
})
const customPageSize = ref<number | null>(null)
const pageSize = computed(() => customPageSize.value ?? defaultPageSize.value)
const pageSizeOptions = computed(() => {
  const base = [10, 20, 30, 50]
  if (!base.includes(defaultPageSize.value)) {
    return [defaultPageSize.value, ...base].sort((a, b) => a - b)
  }
  return base
})
const showHotCategory = computed(() => pureConfig.value?.show_hot_category !== false)
const showCategoryCount = computed(() => pureConfig.value?.show_category_count !== false)
const showStockBadge = computed(() => pureConfig.value?.show_stock_badge !== false)
const showSpecBadge = computed(() => pureConfig.value?.show_spec_badge !== false)
const defaultCategory = computed<'hot' | 'all'>(() => (pureConfig.value?.default_category === 'all' ? 'all' : 'hot'))

const loading = ref(true)
const categories = ref<PublicCategory[]>([])
const products = ref<any[]>([])
const currentPage = ref(1)
const totalPages = ref(1)
const totalProducts = ref(0)
const hotTotalCount = ref(0)
const allTotalCount = ref(0)
const selectedCategoryKey = ref<PureCategorySelection>('hot')
const searchInput = ref('')
const activeKeyword = ref('')
const mobileCategoryDrawerOpen = ref(false)

const categoryGroups = computed(() => buildCategoryGroups(categories.value))

const categoryTreeItems = computed<PureCategoryGroupItem[]>(() =>
  categoryGroups.value.map((group) => ({
    ...group,
    productCount: 0,
    children: group.children.map((child) => ({
      ...child,
      productCount: 0,
    })),
  }))
)

const hotCount = computed(() => hotTotalCount.value)

const selectedCategoryObj = computed(() =>
  typeof selectedCategoryKey.value === 'number'
    ? categories.value.find((c) => Number(c.id) === selectedCategoryKey.value)
    : undefined
)

const activeCategoryTitle = computed(() => {
  if (selectedCategoryKey.value === 'hot') return t('pure.hotProducts')
  if (selectedCategoryObj.value) return getLocalizedText(selectedCategoryObj.value.name)
  return t('pure.allProducts')
})



watch(hotCount, (count) => {
  if (count === 0 && selectedCategoryKey.value === 'hot') {
    selectedCategoryKey.value = 'all'
  }
})

watch(activeCategoryTitle, (val) => {
  if (selectedCategoryKey.value === 'hot') {
    emit('categoryName', val)
    return
  }
  emit('categoryName', selectedCategoryObj.value ? val : '')
}, { immediate: true })

// 计算选中分类包含的全部子分类 ID
const allowedCategoryIds = computed<Set<number> | null>(() => {
  if (typeof selectedCategoryKey.value !== 'number') return null
  const ids = new Set<number>([selectedCategoryKey.value])
  const group = categoryGroups.value.find((g) => g.id === selectedCategoryKey.value)
  if (group) {
    for (const child of group.children) {
      ids.add(child.id)
    }
  }
  return ids
})

const filteredMockProducts = () => {
  const keyword = activeKeyword.value.trim().toLowerCase()
  return MOCK_PRODUCTS.filter((p) => {
    if (selectedCategoryKey.value === 'hot' && !p?.is_hot) {
      return false
    }
    if (allowedCategoryIds.value) {
      const cid = Number(p?.category_id || p?.category?.id || 0)
      if (!allowedCategoryIds.value.has(cid)) return false
    }
    if (keyword) {
      const titles = Object.values(p?.title || {}).join(' ').toLowerCase()
      const descs = Object.values(p?.description || {}).join(' ').toLowerCase()
      const slug = String(p?.slug || '').toLowerCase()
      const tags = Array.isArray(p?.tags) ? p.tags.join(' ').toLowerCase() : ''
      if (!titles.includes(keyword) && !descs.includes(keyword) && !slug.includes(keyword) && !tags.includes(keyword)) {
        return false
      }
    }
    return true
  })
}

const applyPageResponse = (res: any, fallbackPage: number) => {
  const list = Array.isArray(res?.data?.data) ? res.data.data : []
  const pagination = res?.data?.pagination
  products.value = list
  currentPage.value = Math.max(1, Number(pagination?.page || fallbackPage))
  totalProducts.value = Math.max(0, Number(pagination?.total ?? list.length))
  totalPages.value = Math.max(1, Number(pagination?.total_page || 1))
  if (selectedCategoryKey.value === 'all' && !activeKeyword.value.trim()) {
    allTotalCount.value = totalProducts.value
  }
}

const fetchProducts = async (page = 1) => {
  const limit = pageSize.value
  if (isPureMockEnabled()) {
    const matched = filteredMockProducts()
    const total = matched.length
    const pages = Math.max(1, Math.ceil(total / limit))
    const safePage = Math.min(Math.max(1, page), pages)
    const start = (safePage - 1) * limit
    products.value = matched.slice(start, start + limit)
    currentPage.value = safePage
    totalProducts.value = total
    totalPages.value = pages
    return
  }

  loading.value = true
  try {
    const params: Record<string, unknown> = {
      page,
      page_size: limit,
    }
    if (selectedCategoryKey.value === 'hot') {
      params.is_hot = true
    } else if (typeof selectedCategoryKey.value === 'number') {
      params.category_id = selectedCategoryKey.value
    }
    if (activeKeyword.value.trim()) {
      params.search = activeKeyword.value.trim()
    }
    const res = await productAPI.list(params)
    applyPageResponse(res, page)
  } catch (error) {
    console.error('Failed to fetch pure catalog products:', error)
    products.value = []
    totalProducts.value = 0
    totalPages.value = 1
  } finally {
    loading.value = false
  }
}

const goToPage = (page: number) => {
  if (page < 1 || page > totalPages.value || page === currentPage.value) return
  void fetchProducts(page)
  if (typeof window !== 'undefined') {
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }
}

const handlePageSizeChange = (event: Event) => {
  const target = event.target as HTMLSelectElement | null
  const parsed = Number(target?.value)
  if (!Number.isFinite(parsed) || parsed < 5 || parsed > 50) return
  customPageSize.value = Math.trunc(parsed)
  currentPage.value = 1
  void fetchProducts(1)
  if (typeof window !== 'undefined') {
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }
}

const selectCategory = (selection: PureCategorySelection) => {
  selectedCategoryKey.value = selection
  currentPage.value = 1
  if (typeof selection === 'number') {
    const hasChildren = categoryGroups.value.some((g) => g.id === selection && g.children.length > 0)
    if (!hasChildren) {
      mobileCategoryDrawerOpen.value = false
    }
  } else {
    mobileCategoryDrawerOpen.value = false
  }
  const query: Record<string, string> = {}
  if (activeKeyword.value.trim()) query.q = activeKeyword.value.trim()
  if (typeof selection !== 'number') {
    if (route.name === 'category-products') {
      void router.push({ path: '/', query })
    }
    void fetchProducts(1)
    return
  }
  const matched = categories.value.find((c) => Number(c.id) === selection)
  if (matched?.slug && route.name === 'category-products') {
    void router.push({ name: 'category-products', params: { slug: matched.slug }, query })
  }
  void fetchProducts(1)
}

const applySearch = () => {
  activeKeyword.value = searchInput.value.trim()
  currentPage.value = 1
  void fetchProducts(1)
}

const clearSearch = () => {
  searchInput.value = ''
  activeKeyword.value = ''
  currentPage.value = 1
  void fetchProducts(1)
}

const resetFilters = () => {
  searchInput.value = ''
  activeKeyword.value = ''
  selectCategory('all')
}

const currencySymbol = computed(() => {
  const cur = siteCurrency.value
  if (cur === 'CNY') return '¥'
  if (cur === 'USD') return '$'
  if (cur === 'EUR') return '€'
  return `${cur} `
})

const formatCleanMoney = (amount: unknown): string => {
  const cents = amountToCents(amount)
  if (cents === null) return String(amount ?? '-')
  const numStr = centsToAmount(cents).replace(/\.00$/, '')
  return `${currencySymbol.value}${numStr}`
}

const activeSkusOf = (product: any): any[] => {
  const skus = Array.isArray(product?.skus) ? product.skus : []
  return skus.filter((s: any) => s?.is_active !== false)
}

const formatProductPrice = (product: any): string => {
  const exclusive = getCardExclusivePrice(product)
  if (exclusive !== null) {
    return formatCleanMoney(exclusive)
  }
  const activeSkus = activeSkusOf(product)
  if (activeSkus.length > 0) {
    const prices = activeSkus
      .map((s) => {
        const promo = amountToCents(s?.promotion_price_amount)
        const base = amountToCents(s?.price_amount)
        if (promo !== null && base !== null && promo >= 0 && promo < base) return promo
        return base
      })
      .filter((v): v is number => v !== null)
    if (prices.length > 0) {
      const min = Math.min(...prices)
      const max = Math.max(...prices)
      const baseText = `${currencySymbol.value}${centsToAmount(min).replace(/\.00$/, '')}`
      return max > min ? `${baseText} ${t('pure.startingFrom')}` : baseText
    }
  }
  const promo = amountToCents(product?.promotion_price_amount)
  const base = amountToCents(product?.price_amount)
  if (promo !== null && base !== null && promo >= 0 && promo < base) {
    return formatCleanMoney(product.promotion_price_amount)
  }
  return formatCleanMoney(product?.price_amount)
}

const formatProductStock = (product: any): string => {
  if (isSoldOut(product)) return t('pure.soldOut')
  const mode = String(product?.stock_display_mode || '').trim()
  const display = String(product?.stock_display || '').trim()
  const status = String(product?.stock_status || '').trim()
  const isZh = appStore.locale.startsWith('zh')

  if (mode === 'exact' && !product?.stock_quantity_hidden) {
    const count = Number(product?.fulfillment_type === 'manual' ? product?.manual_stock_available : product?.auto_stock_available)
    if (Number.isFinite(count) && count >= 0) return String(count)
  }
  if (isZh) {
    if (status === 'unlimited' || display === 'range_100_plus' || display === 'range_51_100') {
      return appStore.locale === 'zh-TW' ? '非常多' : '非常多'
    }
    if (status === 'low_stock' || display === 'range_1_5') {
      return appStore.locale === 'zh-TW' ? '緊張' : '紧张'
    }
    if (display === 'range_6_20' || display === 'range_21_50' || status === 'in_stock') {
      return '充足'
    }
  }
  return getStockStatusLabel(product)
}

const formatSpecsLabel = (product: any): string => {
  const count = activeSkusOf(product).length
  if (count > 1) return t('pure.specsCount', { count })
  return t('pure.singleSpec')
}

const productImage = (product: any): string => {
  const first = getFirstImageUrl(product?.images)
  if (first) return first
  if (product?.category?.icon) return getImageUrl(product.category.icon)
  return ''
}

const productMonogram = (product: any): string => {
  const title = getLocalizedText(product?.title).trim()
  return Array.from(title)[0]?.toUpperCase() || 'P'
}

const syncRouteInitialFilters = () => {
  const q = typeof route.query.q === 'string' ? route.query.q : ''
  if (q) {
    searchInput.value = q
    activeKeyword.value = q
  }
  const slug = typeof route.params.slug === 'string' ? route.params.slug : ''
  if (slug && categories.value.length > 0) {
    const matched = categories.value.find((c) => c.slug === slug)
    if (matched) {
      selectedCategoryKey.value = Number(matched.id)
      const parentId = normalizeCategoryParentId(matched.parent_id)
      if (parentId > 0) {
        selectedCategoryKey.value = Number(matched.id)
      }
    }
  }
}

watch(() => route.params.slug, () => {
  syncRouteInitialFilters()
  void fetchProducts(1)
})

const loadCatalog = async () => {
  loading.value = true
  try {
    if (isPureMockEnabled()) {
      let apiCats: PublicCategory[] = []
      try {
        const catRes = await categoryAPI.list()
        apiCats = Array.isArray(catRes.data?.data) ? catRes.data.data : []
      } catch {
        apiCats = []
      }
      categories.value = [...apiCats, ...MOCK_CATEGORIES]
      hotTotalCount.value = MOCK_PRODUCTS.filter((p) => Boolean(p?.is_hot)).length
      allTotalCount.value = MOCK_PRODUCTS.length
      syncRouteInitialFilters()
      if (!route.params.slug) {
        selectedCategoryKey.value = hotTotalCount.value > 0 ? 'hot' : 'all'
      } else if (selectedCategoryKey.value === 'hot' && hotTotalCount.value === 0) {
        selectedCategoryKey.value = 'all'
      }
      await fetchProducts(1)
      return
    }

    const hasSlug = Boolean(route.params.slug)
    const preferHot = defaultCategory.value === 'hot' && showHotCategory.value
    const [catRes, hotRes] = await Promise.all([
      categoryAPI.list(),
      productAPI.list({ page: 1, page_size: !hasSlug && preferHot ? pageSize.value : 1, is_hot: true }),
    ])
    categories.value = Array.isArray(catRes.data?.data) ? catRes.data.data : []
    const hotTotal = Number(hotRes.data?.pagination?.total || 0)
    hotTotalCount.value = hotTotal

    syncRouteInitialFilters()
    if (!hasSlug) {
      if (preferHot && hotTotal > 0) {
        selectedCategoryKey.value = 'hot'
        applyPageResponse(hotRes, 1)
      } else {
        selectedCategoryKey.value = 'all'
        await fetchProducts(1)
      }
    } else {
      await fetchProducts(1)
    }
  } catch (error) {
    console.error('Failed to load pure catalog:', error)
    products.value = []
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadCatalog()
})
</script>
