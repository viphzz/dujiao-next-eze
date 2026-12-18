<template>
  <div v-if="currentNotice" class="w-full">
    <div
      class="group relative flex items-center gap-3 rounded-2xl border border-border/80 bg-card/90 px-3.5 py-2.5 shadow-sm backdrop-blur-sm transition-colors hover:border-border hover:bg-card sm:px-4"
      @mouseenter="paused = true"
      @mouseleave="paused = false"
    >
      <span class="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-primary/10 px-2.5 py-1 text-xs font-semibold text-primary">
        <Bell class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('nav.notice') }}</span>
      </span>

      <router-link
        :to="`/blog/${currentNotice.slug}`"
        class="flex min-w-0 flex-1 items-center gap-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        <Transition name="notice-slide" mode="out-in">
          <div :key="currentNotice.id" class="flex min-w-0 flex-1 items-center gap-2">
            <span
              v-if="currentNotice.is_pinned"
              class="inline-flex shrink-0 items-center rounded-md border border-indigo-500/30 bg-indigo-500/10 px-1.5 py-0.5 text-[11px] font-medium text-indigo-600 dark:text-indigo-300"
            >
              {{ t('notice.pinned') }}
            </span>
            <span class="truncate text-sm font-medium text-foreground transition-colors group-hover:text-primary">
              {{ getLocalizedText(currentNotice.title) }}
            </span>
            <time
              v-if="currentNotice.published_at"
              class="ml-auto hidden shrink-0 text-xs tabular-nums text-muted-foreground sm:inline"
            >
              {{ formatDate(currentNotice.published_at) }}
            </time>
          </div>
        </Transition>
      </router-link>

      <div v-if="displayedNotices.length > 1" class="flex shrink-0 items-center gap-1">
        <button
          type="button"
          class="inline-flex h-6 w-6 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
          :aria-label="t('common.prev')"
          @click="prevNotice"
        >
          <ChevronLeft class="h-3.5 w-3.5" />
        </button>
        <span class="min-w-[2.25rem] text-center text-[11px] tabular-nums text-muted-foreground">
          {{ activeIndex + 1 }}/{{ displayedNotices.length }}
        </span>
        <button
          type="button"
          class="inline-flex h-6 w-6 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
          :aria-label="t('common.next')"
          @click="nextNotice"
        >
          <ChevronRight class="h-3.5 w-3.5" />
        </button>
      </div>
      <router-link
        v-else
        :to="`/blog/${currentNotice.slug}`"
        class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-foreground"
        :aria-label="getLocalizedText(currentNotice.title)"
      >
        <ChevronRight class="h-4 w-4" aria-hidden="true" />
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Bell, ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { postAPI } from '../api'
import { useAppStore } from '../stores/app'

interface NoticeItem {
  id: number
  slug: string
  title: Record<string, string>
  is_pinned?: boolean
  published_at?: string | null
}

const { t, locale } = useI18n()
const appStore = useAppStore()

const allNotices = ref<NoticeItem[]>([])
const activeIndex = ref(0)
const paused = ref(false)
let rotateTimer: ReturnType<typeof setInterval> | null = null

const selectedBannerIds = computed<number[]>(() => {
  const raw = appStore.config?.notice_banner_ids
  if (!Array.isArray(raw)) return []
  return raw.map((id: unknown) => Number(id)).filter((id: number) => Number.isFinite(id) && id > 0)
})

const displayedNotices = computed<NoticeItem[]>(() => {
  if (allNotices.value.length === 0) return []
  if (selectedBannerIds.value.length > 0) {
    const byId = new Map<number, NoticeItem>()
    for (const item of allNotices.value) {
      byId.set(item.id, item)
    }
    const picked = selectedBannerIds.value
      .map((id) => byId.get(id))
      .filter((item): item is NoticeItem => Boolean(item))
    if (picked.length > 0) return picked
  }
  return allNotices.value
})

const currentNotice = computed<NoticeItem | null>(() => {
  if (displayedNotices.value.length === 0) return null
  const idx = activeIndex.value % displayedNotices.value.length
  return displayedNotices.value[idx] ?? displayedNotices.value[0] ?? null
})

const getLocalizedText = (json: Record<string, string> | undefined): string => {
  if (!json) return ''
  return json[locale.value] || json['zh-CN'] || json['en-US'] || Object.values(json)[0] || ''
}

const formatDate = (raw?: string | null): string => {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleDateString(locale.value || 'zh-CN', {
    month: '2-digit',
    day: '2-digit',
  })
}

const nextNotice = () => {
  const total = displayedNotices.value.length
  if (total <= 1) return
  activeIndex.value = (activeIndex.value + 1) % total
}

const prevNotice = () => {
  const total = displayedNotices.value.length
  if (total <= 1) return
  activeIndex.value = (activeIndex.value - 1 + total) % total
}

const stopRotation = () => {
  if (rotateTimer) {
    clearInterval(rotateTimer)
    rotateTimer = null
  }
}

const startRotation = () => {
  stopRotation()
  if (displayedNotices.value.length <= 1) return
  rotateTimer = setInterval(() => {
    if (!paused.value) {
      nextNotice()
    }
  }, 4500)
}

watch(displayedNotices, (items) => {
  if (activeIndex.value >= items.length) {
    activeIndex.value = 0
  }
  startRotation()
})

const loadNotices = async () => {
  try {
    const res = await postAPI.list({ type: 'notice', page: 1, page_size: 50 })
    allNotices.value = Array.isArray(res.data?.data) ? res.data.data : []
  } catch {
    if (import.meta.env.DEV && import.meta.env.VITE_PURE_MOCK === '1') {
      allNotices.value = [
        {
          id: 9001,
          slug: 'mock-notice-1',
          is_pinned: true,
          title: {
            'zh-CN': '全品类账号 24 小时自动发货，售后问题请联系在线客服',
            'zh-TW': '全品類帳號 24 小時自動發貨，售後問題請聯繫線上客服',
            'en-US': '24/7 instant auto delivery across all categories',
          },
        },
        {
          id: 9002,
          slug: 'mock-notice-2',
          title: {
            'zh-CN': 'Telegram 会员链接与 AI 会员代充每日稳定补货',
            'zh-TW': 'Telegram 會員連結與 AI 會員代充每日穩定補貨',
            'en-US': 'Daily restocks for Telegram Premium & AI subscriptions',
          },
        },
      ]
      return
    }
    allNotices.value = []
  }
}

onMounted(() => {
  loadNotices()
  startRotation()
})

onBeforeUnmount(() => {
  stopRotation()
})
</script>

<style scoped>
.notice-slide-enter-active,
.notice-slide-leave-active {
  transition: opacity 0.25s ease, transform 0.25s ease;
}

.notice-slide-enter-from {
  opacity: 0;
  transform: translateY(6px);
}

.notice-slide-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}
</style>
