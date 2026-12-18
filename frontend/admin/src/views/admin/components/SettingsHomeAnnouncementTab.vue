<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminPost } from '@/api/types'
import RichEditor from '@/components/RichEditor.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { getLocalizedText } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'

const { t } = useI18n()

const supportedLanguages = ['zh-CN', 'zh-TW', 'en-US'] as const
type SupportedLanguage = (typeof supportedLanguages)[number]

const props = defineProps<{
  currentLang: SupportedLanguage
}>()

const emit = defineEmits<{
  saved: []
}>()

const submitting = ref(false)
const loaded = ref(false)
const noticeList = ref<AdminPost[]>([])
const noticeLoading = ref(false)

const createLocalizedField = (): Record<SupportedLanguage, string> => ({
  'zh-CN': '',
  'zh-TW': '',
  'en-US': '',
})

const form = reactive({
  enabled: false,
  type: 'normal' as 'normal' | 'info' | 'warning',
  title: createLocalizedField(),
  content: createLocalizedField(),
  start_at: '',
  end_at: '',
  banner_post_ids: [] as number[],
})

// RFC3339 -> datetime-local 输入值（本地时区）
const toLocalInput = (rfc: string): string => {
  if (!rfc) return ''
  const date = new Date(rfc)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// datetime-local 输入值 -> RFC3339（UTC）
const toRFC3339 = (local: string): string => {
  if (!local) return ''
  const date = new Date(local)
  if (Number.isNaN(date.getTime())) return ''
  return date.toISOString()
}

// 判断富文本是否为空（保留纯图片/表格类内容）
const isRichTextEmpty = (html: string): boolean => {
  if (!html) return true
  if (/<(img|table|iframe|hr|video)\b/i.test(html)) return false
  return html.replace(/<[^>]*>/g, '').replace(/&nbsp;/gi, '').trim() === ''
}

const fetchAnnouncement = async () => {
  try {
    const res = await adminAPI.getHomeAnnouncement()
    const data = res.data?.data
    if (data && typeof data === 'object') {
      const d = data as Record<string, unknown>
      form.enabled = d.enabled === true
      form.type = d.type === 'info' || d.type === 'warning' ? d.type : 'normal'
      const title = (d.title as Record<string, string>) || {}
      const content = (d.content as Record<string, string>) || {}
      for (const lang of supportedLanguages) {
        form.title[lang] = title[lang] || ''
        form.content[lang] = content[lang] || ''
      }
      form.start_at = toLocalInput((d.start_at as string) || '')
      form.end_at = toLocalInput((d.end_at as string) || '')
      form.banner_post_ids = Array.isArray(d.banner_post_ids)
        ? d.banner_post_ids.map((v) => Number(v)).filter((v) => Number.isFinite(v) && v > 0)
        : []
    }
  } catch {
    // 首次使用，无数据
  } finally {
    loaded.value = true
  }
}

const save = async () => {
  submitting.value = true
  try {
    const content = createLocalizedField()
    for (const lang of supportedLanguages) {
      content[lang] = isRichTextEmpty(form.content[lang]) ? '' : form.content[lang]
    }
    await adminAPI.updateHomeAnnouncement({
      enabled: form.enabled,
      type: form.type,
      title: { ...form.title },
      content,
      start_at: toRFC3339(form.start_at),
      end_at: toRFC3339(form.end_at),
      banner_post_ids: [...form.banner_post_ids],
    })
    notifySuccess(t('admin.settings.alerts.saveSuccess'))
    emit('saved')
  } catch {
    notifyError(t('admin.settings.alerts.saveFailed'))
  } finally {
    submitting.value = false
  }
}

const fetchNotices = async () => {
  noticeLoading.value = true
  try {
    const res = await adminAPI.getPosts({ type: 'notice', page: 1, page_size: 100 })
    const items = (res.data?.data as AdminPost[]) || []
    noticeList.value = items.filter((item) => item.is_published)
  } catch {
    noticeList.value = []
  } finally {
    noticeLoading.value = false
  }
}

const toggleBannerPost = (id: number) => {
  const idx = form.banner_post_ids.indexOf(id)
  if (idx >= 0) {
    form.banner_post_ids.splice(idx, 1)
  } else {
    form.banner_post_ids.push(id)
  }
}

const clearBannerPosts = () => {
  form.banner_post_ids = []
}

onMounted(() => {
  fetchAnnouncement()
  fetchNotices()
})

defineExpose({ save, submitting })
</script>

<template>
  <div v-if="loaded" class="space-y-6">
    <div class="rounded-xl border border-border bg-card">
      <div class="border-b border-border bg-muted/40 px-6 py-4">
        <h2 class="text-lg font-semibold">{{ t('admin.settings.homeAnnouncement.title') }}</h2>
        <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.homeAnnouncement.subtitle') }}</p>
      </div>
      <div class="space-y-5 px-6 py-5">
        <!-- 启用开关 -->
        <div class="flex items-center justify-between gap-4">
          <div>
            <Label class="text-sm font-medium">{{ t('admin.settings.homeAnnouncement.enabled') }}</Label>
            <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.homeAnnouncement.enabledDesc') }}</p>
          </div>
          <Switch v-model="form.enabled" />
        </div>

        <!-- 公告类型 -->
        <div class="space-y-2">
          <Label class="text-sm font-medium">{{ t('admin.settings.homeAnnouncement.type') }}</Label>
          <Select v-model="form.type">
            <SelectTrigger class="h-10 w-full sm:w-60">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="normal">{{ t('admin.settings.homeAnnouncement.typeNormal') }}</SelectItem>
              <SelectItem value="info">{{ t('admin.settings.homeAnnouncement.typeInfo') }}</SelectItem>
              <SelectItem value="warning">{{ t('admin.settings.homeAnnouncement.typeWarning') }}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <!-- 公告标题 -->
        <div class="space-y-2">
          <div class="flex items-center gap-2">
            <Label class="text-sm font-medium">{{ t('admin.settings.homeAnnouncement.announceTitle') }}</Label>
            <span class="rounded bg-muted px-2 py-1 text-xs text-muted-foreground">{{ currentLang }}</span>
          </div>
          <Input v-model="form.title[currentLang]" :placeholder="t('admin.settings.homeAnnouncement.announceTitlePlaceholder')" />
        </div>

        <!-- 公告内容 -->
        <div class="space-y-2">
          <div class="flex items-center gap-2">
            <Label class="text-sm font-medium">{{ t('admin.settings.homeAnnouncement.content') }}</Label>
            <span class="rounded bg-muted px-2 py-1 text-xs text-muted-foreground">{{ currentLang }}</span>
          </div>
          <RichEditor :key="`announcement-${currentLang}`" v-model="form.content[currentLang]" :placeholder="t('admin.settings.homeAnnouncement.contentPlaceholder')" />
        </div>

        <!-- 排期 -->
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div class="space-y-2">
            <Label class="text-sm font-medium">{{ t('admin.settings.homeAnnouncement.startAt') }}</Label>
            <Input v-model="form.start_at" type="datetime-local" />
          </div>
          <div class="space-y-2">
            <Label class="text-sm font-medium">{{ t('admin.settings.homeAnnouncement.endAt') }}</Label>
            <Input v-model="form.end_at" type="datetime-local" />
          </div>
        </div>
        <p class="text-xs text-muted-foreground">{{ t('admin.settings.homeAnnouncement.scheduleHint') }}</p>
      </div>
    </div>

    <!-- 首页公告栏位设置 -->
    <div class="rounded-xl border border-border bg-card">
      <div class="flex flex-col gap-3 border-b border-border bg-muted/40 px-6 py-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 class="text-lg font-semibold">{{ t('admin.settings.homeAnnouncement.bannerTitle') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('admin.settings.homeAnnouncement.bannerSubtitle') }}</p>
        </div>
        <Button
          v-if="form.banner_post_ids.length > 0"
          type="button"
          size="sm"
          variant="outline"
          @click="clearBannerPosts"
        >
          {{ t('admin.settings.homeAnnouncement.bannerClear') }}
        </Button>
      </div>
      <div class="space-y-4 px-6 py-5">
        <p class="text-xs text-muted-foreground">{{ t('admin.settings.homeAnnouncement.bannerHint') }}</p>
        <div v-if="noticeLoading" class="text-xs text-muted-foreground">...</div>
        <div v-else-if="noticeList.length === 0" class="rounded-lg border border-dashed border-border p-4 text-xs text-muted-foreground">
          {{ t('admin.settings.homeAnnouncement.bannerEmpty') }}
        </div>
        <div v-else class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <button
            v-for="notice in noticeList"
            :key="notice.id"
            type="button"
            class="flex items-center justify-between gap-3 rounded-lg border px-3.5 py-2.5 text-left transition-colors"
            :class="form.banner_post_ids.includes(notice.id) ? 'border-primary bg-primary/5 text-foreground' : 'border-border bg-background hover:bg-muted/50 text-muted-foreground'"
            @click="toggleBannerPost(notice.id)"
          >
            <div class="flex min-w-0 items-center gap-2">
              <span
                class="flex h-4 w-4 shrink-0 items-center justify-center rounded border text-[10px]"
                :class="form.banner_post_ids.includes(notice.id) ? 'border-primary bg-primary text-primary-foreground' : 'border-muted-foreground/40'"
              >
                <span v-if="form.banner_post_ids.includes(notice.id)">✓</span>
              </span>
              <span class="truncate text-sm font-medium text-foreground">{{ getLocalizedText(notice.title) || notice.slug }}</span>
            </div>
            <span
              v-if="notice.is_pinned"
              class="shrink-0 rounded-full border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[10px] font-medium text-indigo-700"
            >
              {{ t('admin.posts.status.pinned') }}
            </span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
