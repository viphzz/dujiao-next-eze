<template>
  <div v-if="loading && categories.length === 0" class="mt-4 space-y-2">
    <div v-for="i in 4" :key="i" class="h-10 rounded-2xl bg-[var(--pure-bg-soft)] animate-pulse"></div>
  </div>

  <nav v-else class="mt-4 flex flex-col gap-2" :aria-label="t('pure.categoriesTitle')">
    <!-- 热销分类（由后台商品 is_hot 控制，有热销商品时展示在最上方） -->
    <button
      v-if="hotCount > 0"
      type="button"
      class="flex w-full items-center justify-between gap-2.5 rounded-2xl border px-3 py-2.5 text-left text-[13.5px] font-semibold transition-all"
      :class="selectedKey === 'hot'
        ? 'border-[var(--pure-ink)] bg-[var(--pure-bg-soft)] text-[var(--pure-ink)] shadow-2xs'
        : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] text-[var(--pure-ink)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)]'"
      @click="handleSelectTop('hot')"
    >
      <span class="flex min-w-0 items-center gap-2.5">
        <span
          class="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-[var(--pure-bg-surface)] shadow-2xs ring-1 ring-[var(--pure-border)]"
          :class="selectedKey === 'hot' ? 'text-orange-600' : 'text-orange-500'"
        >
          <Flame class="h-3.5 w-3.5" />
        </span>
        <span class="truncate">{{ t('pure.hotProducts') }}</span>
      </span>
      <span
        v-if="showCount !== false"
        class="shrink-0 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-2 py-0.5 text-[11px] font-semibold text-[var(--pure-ink-2)] tabular-nums"
      >
        {{ hotCount }}
      </span>
    </button>

    <!-- 全部商品 -->
    <button
      type="button"
      class="flex w-full items-center justify-between gap-2.5 rounded-2xl border px-3 py-2.5 text-left text-[13.5px] font-semibold transition-all"
      :class="selectedKey === 'all'
        ? 'border-[var(--pure-ink)] bg-[var(--pure-bg-soft)] text-[var(--pure-ink)] shadow-2xs'
        : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] text-[var(--pure-ink)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)]'"
      @click="handleSelectTop('all')"
    >
      <span class="flex min-w-0 items-center gap-2.5">
        <span class="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-[var(--pure-bg-surface)] text-[var(--pure-ink-2)] shadow-2xs ring-1 ring-[var(--pure-border)]">
          <LayoutGrid class="h-3.5 w-3.5" />
        </span>
        <span class="truncate">{{ t('pure.allProducts') }}</span>
      </span>
      <span v-if="showCount !== false && totalCount > 0" class="shrink-0 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-2 py-0.5 text-[11px] font-semibold text-[var(--pure-ink-2)] tabular-nums">
        {{ totalCount }}
      </span>
    </button>

    <!-- 一级分类与子分类（子分类默认隐藏，点击父分类才展开） -->
    <div v-for="group in groups" :key="group.id" class="flex flex-col">
      <!-- 一级父分类 -->
      <button
        type="button"
        class="flex w-full items-center justify-between gap-2.5 rounded-2xl border px-3 py-2.5 text-left text-[13.5px] font-semibold transition-all"
        :class="selectedKey === group.id
          ? 'border-[var(--pure-ink)] bg-[var(--pure-bg-soft)] text-[var(--pure-ink)] shadow-2xs'
          : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] text-[var(--pure-ink)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)]'"
        @click="handleSelectParent(group)"
      >
        <span class="flex min-w-0 items-center gap-2.5">
          <span class="grid h-6 w-6 shrink-0 place-items-center overflow-hidden rounded-full bg-[var(--pure-bg-surface)] text-[var(--pure-ink-2)] ring-1 ring-[var(--pure-border)]">
            <img
              v-if="group.icon"
              :src="getImageUrl(group.icon)"
              alt=""
              class="h-full w-full object-cover"
            />
            <Folder v-else class="h-3.5 w-3.5 opacity-80" />
          </span>
          <span class="truncate">{{ getLocalizedText(group.name) }}</span>
        </span>
        <span class="flex shrink-0 items-center gap-1.5">
          <ChevronDown
            v-if="group.children.length > 0 && expandedGroupId === group.id"
            class="h-3.5 w-3.5 text-[var(--pure-ink-3)]"
          />
          <ChevronRight
            v-else-if="group.children.length > 0"
            class="h-3.5 w-3.5 text-[var(--pure-ink-3)]"
          />
          <span v-if="group.productCount > 0" class="rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-2 py-0.5 text-[11px] font-semibold text-[var(--pure-ink-2)] tabular-nums">
            {{ group.productCount }}
          </span>
        </span>
      </button>

      <!-- 二级子分类：点击父分类后才展开 -->
      <div
        v-if="group.children.length > 0 && expandedGroupId === group.id"
        class="ml-4 mt-1.5 mb-1 space-y-1.5 border-l-2 border-[var(--pure-border)] pl-3"
      >
        <button
          v-for="child in group.children"
          :key="child.id"
          type="button"
          class="flex w-full items-center justify-between gap-2 rounded-xl border px-2.5 py-2 text-left text-[12.5px] transition-all"
          :class="selectedKey === child.id
            ? 'border-[var(--pure-ink)] bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]'
            : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] font-normal text-[var(--pure-ink-2)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
          @click="handleSelectChild(group.id, child.id)"
        >
          <span class="flex min-w-0 items-center gap-2">
            <img
              v-if="child.icon"
              :src="getImageUrl(child.icon)"
              alt=""
              class="h-4 w-4 shrink-0 rounded-full object-cover"
            />
            <span
              v-else
              class="h-1.5 w-1.5 shrink-0 rounded-full transition-colors"
              :class="selectedKey === child.id ? 'bg-[var(--pure-ink)]' : 'bg-[var(--pure-ink-3)]/55'"
            ></span>
            <span class="truncate">{{ getLocalizedText(child.name) }}</span>
          </span>
          <span
            v-if="child.productCount > 0"
            class="shrink-0 rounded-full bg-[var(--pure-bg-soft)] px-1.5 py-0.5 text-[11px] leading-none tabular-nums"
            :class="selectedKey === child.id ? 'font-semibold text-[var(--pure-ink)]' : 'text-[var(--pure-ink-3)]'"
          >
            {{ child.productCount }}
          </span>
        </button>
      </div>
    </div>
  </nav>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown, ChevronRight, Flame, Folder, LayoutGrid } from 'lucide-vue-next'
import { useLocalized } from '../../../composables/useProduct'
import { getImageUrl } from '../../../utils/image'
import type { PublicCategory } from '../../../utils/category'

export type PureCategorySelection = 'all' | 'hot' | number

export interface PureCategoryChildItem extends PublicCategory {
  productCount: number
}

export interface PureCategoryGroupItem extends PublicCategory {
  productCount: number
  children: PureCategoryChildItem[]
}

const props = defineProps<{
  loading: boolean
  categories: PublicCategory[]
  groups: PureCategoryGroupItem[]
  selectedKey: PureCategorySelection
  totalCount: number
  hotCount: number
  showCount?: boolean
}>()

const emit = defineEmits<{
  select: [key: PureCategorySelection]
}>()

const { t } = useI18n()
const { getLocalizedText } = useLocalized()

// 子分类默认隐藏（null），点击父分类或选中其子分类时才展开
const expandedGroupId = ref<number | null>(null)

watch(
  () => [props.selectedKey, props.groups] as const,
  ([key, groups]) => {
    if (typeof key !== 'number') return
    const owner = groups.find((g) => g.children.some((c) => c.id === key))
    if (owner) {
      expandedGroupId.value = owner.id
    }
  },
  { immediate: true },
)

const handleSelectTop = (key: 'all' | 'hot') => {
  expandedGroupId.value = null
  emit('select', key)
}

const handleSelectParent = (group: PureCategoryGroupItem) => {
  if (group.children.length > 0) {
    if (props.selectedKey === group.id && expandedGroupId.value === group.id) {
      expandedGroupId.value = null
    } else {
      expandedGroupId.value = group.id
    }
  } else {
    expandedGroupId.value = null
  }
  emit('select', group.id)
}

const handleSelectChild = (parentId: number, childId: number) => {
  expandedGroupId.value = parentId
  emit('select', childId)
}
</script>
