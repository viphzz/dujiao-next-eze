<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown, ChevronRight, Folder, FolderOpen, Package, Search } from 'lucide-vue-next'
import { adminAPI } from '@/api/admin'
import type { AdminCategory, AdminProduct } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { getLocalizedText } from '@/utils/format'
import { buildAdminCategoryPath, createAdminCategoryMap } from '@/utils/category'

const props = defineProps<{
  categories: AdminCategory[]
  excludeProductId?: number
  modelValue?: AdminProduct | null
}>()

const emit = defineEmits<{
  'update:modelValue': [value: AdminProduct | null]
  select: [value: AdminProduct]
}>()

const { t } = useI18n()
const open = ref(false)
const searchKeyword = ref('')
const searchLoading = ref(false)
const searchResults = ref<AdminProduct[]>([])
const expandedParentIds = ref<Set<number>>(new Set())
const expandedChildIds = ref<Set<number>>(new Set())
const categoryProducts = ref<Record<number, AdminProduct[]>>({})
const categoryLoading = ref<Record<number, boolean>>({})

let searchTimer: ReturnType<typeof setTimeout> | null = null

const categoryMap = computed(() => createAdminCategoryMap(props.categories || []))

const parentCategories = computed(() =>
  (props.categories || [])
    .filter((c) => !c.parent_id || c.parent_id === 0)
    .slice()
    .sort((a, b) => Number(a.sort_order || 0) - Number(b.sort_order || 0) || a.id - b.id),
)

const childrenByParent = computed(() => {
  const map = new Map<number, AdminCategory[]>()
  for (const cat of props.categories || []) {
    const pid = Number(cat.parent_id || 0)
    if (pid > 0) {
      if (!map.has(pid)) map.set(pid, [])
      map.get(pid)!.push(cat)
    }
  }
  for (const list of map.values()) {
    list.sort((a, b) => Number(a.sort_order || 0) - Number(b.sort_order || 0) || a.id - b.id)
  }
  return map
})

const filterExcluded = (list: AdminProduct[]) =>
  list.filter((item) => !props.excludeProductId || item.id !== props.excludeProductId)

const loadCategoryProducts = async (catId: number) => {
  if (categoryProducts.value[catId] || categoryLoading.value[catId]) return
  categoryLoading.value = { ...categoryLoading.value, [catId]: true }
  try {
    const res = await adminAPI.getProducts({ category_id: catId, page: 1, page_size: 100 })
    const rows = Array.isArray(res.data?.data) ? (res.data.data as AdminProduct[]) : []
    categoryProducts.value = { ...categoryProducts.value, [catId]: filterExcluded(rows) }
  } catch {
    categoryProducts.value = { ...categoryProducts.value, [catId]: [] }
  } finally {
    categoryLoading.value = { ...categoryLoading.value, [catId]: false }
  }
}

const runFuzzySearch = async (rawKeyword: string) => {
  const trimmed = rawKeyword.trim()
  if (!trimmed) {
    searchResults.value = []
    searchLoading.value = false
    return
  }
  searchLoading.value = true
  try {
    const tokens = trimmed.toLowerCase().split(/\s+/).filter(Boolean)
    const primaryQuery = tokens[0] || trimmed
    const requests: Promise<any>[] = [
      adminAPI.getProducts({ page: 1, page_size: 60, search: primaryQuery }),
    ]
    if (/^#?\d+$/.test(trimmed)) {
      const idNum = Number(trimmed.replace(/^#/, ''))
      if (Number.isFinite(idNum) && idNum > 0) {
        requests.push(adminAPI.getProduct(idNum, { skipErrorToast: true }).catch(() => null))
      }
    }
    const [listRes, idRes] = await Promise.all(requests)
    const merged = new Map<number, AdminProduct>()
    if (idRes?.data?.data?.id) {
      const p = idRes.data.data as AdminProduct
      merged.set(p.id, p)
    }
    const rows = Array.isArray(listRes?.data?.data) ? (listRes.data.data as AdminProduct[]) : []
    for (const p of rows) {
      if (p?.id && !merged.has(p.id)) merged.set(p.id, p)
    }
    const filtered = filterExcluded(Array.from(merged.values())).filter((product) => {
      if (tokens.length <= 1) return true
      const cat = product.category_id ? categoryMap.value.get(product.category_id) : undefined
      const catPath = cat ? buildAdminCategoryPath(cat, categoryMap.value, (c) => getLocalizedText(c.name)) : ''
      const haystack = [
        String(product.id),
        `#${product.id}`,
        String(product.slug || ''),
        catPath,
        ...Object.values(product.title || {}).map((v) => String(v || '')),
      ]
        .join(' ')
        .toLowerCase()
      return tokens.every((tok) => haystack.includes(tok))
    })
    searchResults.value = filtered
  } catch {
    searchResults.value = []
  } finally {
    searchLoading.value = false
  }
}

watch(searchKeyword, (val) => {
  if (searchTimer) clearTimeout(searchTimer)
  if (!val.trim()) {
    searchResults.value = []
    searchLoading.value = false
    return
  }
  searchLoading.value = true
  searchTimer = setTimeout(() => {
    void runFuzzySearch(val)
  }, 250)
})

const toggleParent = (id: number) => {
  const next = new Set(expandedParentIds.value)
  if (next.has(id)) {
    next.delete(id)
  } else {
    next.add(id)
    // 仅当该父分类没有子分类时按需拉取其直属商品
    if ((childrenByParent.value.get(id) || []).length === 0) {
      void loadCategoryProducts(id)
    }
  }
  expandedParentIds.value = next
}

const toggleChild = (id: number) => {
  const next = new Set(expandedChildIds.value)
  if (next.has(id)) {
    next.delete(id)
  } else {
    next.add(id)
    void loadCategoryProducts(id)
  }
  expandedChildIds.value = next
}

const selectProduct = (product: AdminProduct) => {
  emit('update:modelValue', product)
  emit('select', product)
  open.value = false
}

const selectedLabel = computed(() => {
  if (!props.modelValue) return ''
  const title = getLocalizedText(props.modelValue.title) || props.modelValue.slug
  return `#${props.modelValue.id} ${title}`
})

const categoryPathFor = (categoryId?: number) => {
  if (!categoryId) return ''
  const cat = categoryMap.value.get(categoryId)
  return cat ? buildAdminCategoryPath(cat, categoryMap.value, (c) => getLocalizedText(c.name)) : ''
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button
        type="button"
        variant="outline"
        size="sm"
        class="h-8 w-full justify-between px-3 text-xs font-normal"
      >
        <span class="truncate" :class="!selectedLabel && 'text-muted-foreground'">
          {{ selectedLabel || t('admin.products.batch.importConfigSelectPlaceholder') }}
        </span>
        <ChevronDown class="ml-2 h-3.5 w-3.5 shrink-0 opacity-60" />
      </Button>
    </PopoverTrigger>
    <PopoverContent class="w-[340px] p-2 sm:w-[420px]" align="start">
      <div class="space-y-2">
        <div class="relative">
          <Search class="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-muted-foreground" />
          <Input
            v-model="searchKeyword"
            class="h-8 pl-8 text-xs"
            :placeholder="t('admin.products.batch.importConfigSearchPlaceholder')"
          />
        </div>

        <div class="max-h-72 overflow-y-auto pr-1 text-xs">
          <!-- 模糊搜索结果（按输入按需查询） -->
          <template v-if="searchKeyword.trim()">
            <div v-if="searchLoading" class="py-6 text-center text-muted-foreground">
              {{ t('admin.common.loading') }}
            </div>
            <div v-else-if="searchResults.length === 0" class="py-6 text-center text-muted-foreground">
              {{ t('admin.products.empty') }}
            </div>
            <button
              v-for="item in searchResults"
              v-else
              :key="`search-${item.id}`"
              type="button"
              class="flex w-full items-start gap-2 rounded-md px-2 py-1.5 text-left transition-colors hover:bg-muted"
              @click="selectProduct(item)"
            >
              <Package class="mt-0.5 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
              <div class="min-w-0 flex-1">
                <div class="truncate font-medium text-foreground">
                  #{{ item.id }} {{ getLocalizedText(item.title) || item.slug }}
                </div>
                <div v-if="categoryPathFor(item.category_id)" class="truncate text-[11px] text-muted-foreground">
                  {{ categoryPathFor(item.category_id) }}
                </div>
              </div>
            </button>
          </template>

          <!-- 默认分类树：打开即刻展示父分类，点击子分类时才按需加载商品 -->
          <template v-else>
            <div v-if="parentCategories.length === 0" class="py-6 text-center text-muted-foreground">
              {{ t('admin.products.empty') }}
            </div>
            <div v-for="parent in parentCategories" :key="`parent-${parent.id}`" class="space-y-0.5">
              <button
                type="button"
                class="flex w-full items-center justify-between rounded-md px-2 py-1.5 text-left font-medium text-foreground transition-colors hover:bg-muted/70"
                @click="toggleParent(parent.id)"
              >
                <span class="flex min-w-0 items-center gap-1.5">
                  <ChevronDown v-if="expandedParentIds.has(parent.id)" class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                  <ChevronRight v-else class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                  <FolderOpen v-if="expandedParentIds.has(parent.id)" class="h-3.5 w-3.5 shrink-0 text-amber-500" />
                  <Folder v-else class="h-3.5 w-3.5 shrink-0 text-amber-500" />
                  <span class="truncate">{{ getLocalizedText(parent.name) }}</span>
                </span>
                <span v-if="(childrenByParent.get(parent.id) || []).length > 0" class="ml-2 shrink-0 text-[11px] text-muted-foreground tabular-nums">
                  {{ (childrenByParent.get(parent.id) || []).length }}
                </span>
              </button>

              <div v-if="expandedParentIds.has(parent.id)" class="ml-4 space-y-0.5 border-l border-border/70 pl-2">
                <!-- 子分类列表 -->
                <div v-for="child in childrenByParent.get(parent.id) || []" :key="`child-${child.id}`" class="space-y-0.5">
                  <button
                    type="button"
                    class="flex w-full items-center justify-between rounded-md px-2 py-1 text-left text-foreground/90 transition-colors hover:bg-muted/70"
                    @click="toggleChild(child.id)"
                  >
                    <span class="flex min-w-0 items-center gap-1.5">
                      <ChevronDown v-if="expandedChildIds.has(child.id)" class="h-3 w-3 shrink-0 text-muted-foreground" />
                      <ChevronRight v-else class="h-3 w-3 shrink-0 text-muted-foreground" />
                      <span class="truncate">{{ getLocalizedText(child.name) }}</span>
                    </span>
                    <span v-if="categoryProducts[child.id]" class="ml-2 shrink-0 text-[11px] text-muted-foreground tabular-nums">
                      {{ categoryProducts[child.id]?.length || 0 }}
                    </span>
                  </button>

                  <div v-if="expandedChildIds.has(child.id)" class="ml-4 space-y-0.5 border-l border-border/60 pl-2">
                    <div v-if="categoryLoading[child.id]" class="px-2 py-1 text-[11px] text-muted-foreground">
                      {{ t('admin.common.loading') }}
                    </div>
                    <div v-else-if="!(categoryProducts[child.id]?.length)" class="px-2 py-1 text-[11px] text-muted-foreground">
                      {{ t('admin.products.empty') }}
                    </div>
                    <button
                      v-for="prod in categoryProducts[child.id] || []"
                      v-else
                      :key="`prod-${prod.id}`"
                      type="button"
                      class="flex w-full items-center gap-1.5 rounded-md px-2 py-1 text-left text-foreground transition-colors hover:bg-primary/10 hover:text-primary"
                      @click="selectProduct(prod)"
                    >
                      <Package class="h-3 w-3 shrink-0 opacity-70" />
                      <span class="truncate">#{{ prod.id }} {{ getLocalizedText(prod.title) || prod.slug }}</span>
                    </button>
                  </div>
                </div>

                <!-- 无子分类的父分类，按需展示其直属商品 -->
                <template v-if="(childrenByParent.get(parent.id) || []).length === 0">
                  <div v-if="categoryLoading[parent.id]" class="px-2 py-1 text-[11px] text-muted-foreground">
                    {{ t('admin.common.loading') }}
                  </div>
                  <div v-else-if="!(categoryProducts[parent.id]?.length)" class="px-2 py-1 text-[11px] text-muted-foreground">
                    {{ t('admin.products.empty') }}
                  </div>
                  <button
                    v-for="prod in categoryProducts[parent.id] || []"
                    v-else
                    :key="`direct-prod-${prod.id}`"
                    type="button"
                    class="flex w-full items-center gap-1.5 rounded-md px-2 py-1 text-left text-foreground transition-colors hover:bg-primary/10 hover:text-primary"
                    @click="selectProduct(prod)"
                  >
                    <Package class="h-3 w-3 shrink-0 opacity-70" />
                    <span class="truncate">#{{ prod.id }} {{ getLocalizedText(prod.title) || prod.slug }}</span>
                  </button>
                </template>
              </div>
            </div>
          </template>
        </div>
      </div>
    </PopoverContent>
  </Popover>
</template>
