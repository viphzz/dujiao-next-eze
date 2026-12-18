<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import IdCell from '@/components/IdCell.vue'
import TableSkeleton from '@/components/TableSkeleton.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Dialog, DialogHeader, DialogScrollContent, DialogTitle } from '@/components/ui/dialog'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { confirmAction } from '@/utils/confirm'
import { formatDate } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'
import { ExternalLink, Plus, Search } from 'lucide-vue-next'

interface FriendLinkItem {
  id: number
  name: string
  url: string
  description?: string
  contact?: string
  status: 'pending' | 'approved' | 'rejected'
  sort_order: number
  source: 'admin' | 'apply'
  applicant_ip?: string
  review_note?: string
  created_at: string
  updated_at: string
}

const { t } = useI18n()

const loading = ref(false)
const submitting = ref(false)
const savingConfig = ref(false)
const applyEnabled = ref(true)
const items = ref<FriendLinkItem[]>([])
const pendingCount = ref(0)
const statusFilter = ref<'all' | 'pending' | 'approved' | 'rejected'>('all')
const searchKeyword = ref('')
const page = ref(1)
const pageSize = 20
const total = ref(0)
const totalPages = ref(1)

const showModal = ref(false)
const isEditing = ref(false)
const form = reactive({
  id: 0,
  name: '',
  url: '',
  description: '',
  contact: '',
  status: 'approved' as 'pending' | 'approved' | 'rejected',
  sort_order: 0,
  review_note: '',
})
const formError = ref('')

const statusTabs = computed(() => [
  { key: 'all' as const, label: t('admin.friendLinks.tabs.all') },
  { key: 'pending' as const, label: t('admin.friendLinks.tabs.pending'), count: pendingCount.value },
  { key: 'approved' as const, label: t('admin.friendLinks.tabs.approved') },
  { key: 'rejected' as const, label: t('admin.friendLinks.tabs.rejected') },
])

const statusBadgeClass = (status: string) => {
  switch (status) {
    case 'approved':
      return 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-300'
    case 'pending':
      return 'border-amber-200 bg-amber-50 text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300'
    case 'rejected':
      return 'border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-500/30 dark:bg-rose-500/10 dark:text-rose-300'
    default:
      return 'border-border bg-muted/40 text-muted-foreground'
  }
}

const sourceBadgeClass = (source: string) =>
  source === 'apply'
    ? 'border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-500/30 dark:bg-sky-500/10 dark:text-sky-300'
    : 'border-border bg-muted/40 text-muted-foreground'

const safeHref = (rawUrl: string) => {
  try {
    const parsed = new URL(rawUrl)
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') return parsed.toString()
  } catch {
  }
  return '#'
}

const fetchFriendLinks = async () => {
  loading.value = true
  try {
    const params: Record<string, unknown> = {
      page: page.value,
      page_size: pageSize,
    }
    if (statusFilter.value !== 'all') {
      params.status = statusFilter.value
    }
    const q = searchKeyword.value.trim()
    if (q) {
      params.search = q
    }
    const res = await adminAPI.getFriendLinks(params)
    const data = res.data?.data || {}
    items.value = Array.isArray(data.items) ? data.items : []
    pendingCount.value = Number(data.pending_count || 0)
    if (typeof data.apply_enabled === 'boolean') {
      applyEnabled.value = data.apply_enabled
    }
    const pg = data.pagination || {}
    total.value = Number(pg.total || 0)
    totalPages.value = Math.max(1, Number(pg.total_page || 1))
  } catch (err: any) {
    items.value = []
    notifyError(err?.message || t('admin.friendLinks.errors.fetchFailed'))
  } finally {
    loading.value = false
  }
}

const handleToggleApply = async (next: boolean) => {
  const prev = applyEnabled.value
  applyEnabled.value = next
  savingConfig.value = true
  try {
    await adminAPI.updateFriendLinkConfig(next)
    notifySuccess()
  } catch (err: any) {
    applyEnabled.value = prev
    notifyError(err?.message || t('admin.friendLinks.errors.saveFailed'))
  } finally {
    savingConfig.value = false
  }
}

const selectStatusTab = (tab: 'all' | 'pending' | 'approved' | 'rejected') => {
  if (statusFilter.value === tab) return
  statusFilter.value = tab
  page.value = 1
  void fetchFriendLinks()
}

let searchTimer: ReturnType<typeof setTimeout> | null = null
watch(searchKeyword, () => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    page.value = 1
    void fetchFriendLinks()
  }, 300)
})

const openCreate = () => {
  isEditing.value = false
  formError.value = ''
  Object.assign(form, {
    id: 0,
    name: '',
    url: '',
    description: '',
    contact: '',
    status: 'approved',
    sort_order: 0,
    review_note: '',
  })
  showModal.value = true
}

const openEdit = (item: FriendLinkItem) => {
  isEditing.value = true
  formError.value = ''
  Object.assign(form, {
    id: item.id,
    name: item.name || '',
    url: item.url || '',
    description: item.description || '',
    contact: item.contact || '',
    status: item.status || 'approved',
    sort_order: Number(item.sort_order || 0),
    review_note: item.review_note || '',
  })
  showModal.value = true
}

const closeModal = () => {
  showModal.value = false
  formError.value = ''
}

const submitForm = async () => {
  formError.value = ''
  if (!form.name.trim()) {
    formError.value = t('admin.friendLinks.errors.nameRequired')
    return
  }
  if (!form.url.trim()) {
    formError.value = t('admin.friendLinks.errors.urlRequired')
    return
  }

  submitting.value = true
  try {
    const payload = {
      name: form.name.trim(),
      url: form.url.trim(),
      description: form.description.trim(),
      contact: form.contact.trim(),
      status: form.status,
      sort_order: Number(form.sort_order || 0),
      review_note: form.review_note.trim(),
    }
    if (isEditing.value && form.id > 0) {
      await adminAPI.updateFriendLink(form.id, payload)
    } else {
      await adminAPI.createFriendLink(payload)
    }
    notifySuccess()
    closeModal()
    void fetchFriendLinks()
  } catch (err: any) {
    formError.value = err?.message || t('admin.friendLinks.errors.saveFailed')
  } finally {
    submitting.value = false
  }
}

const handleQuickStatus = async (item: FriendLinkItem, nextStatus: 'approved' | 'rejected') => {
  try {
    await adminAPI.patchFriendLinkStatus(item.id, nextStatus, item.review_note || '')
    notifySuccess()
    void fetchFriendLinks()
  } catch (err: any) {
    notifyError(err?.message || t('admin.friendLinks.errors.saveFailed'))
  }
}

const handleDelete = async (item: FriendLinkItem) => {
  const confirmed = await confirmAction({
    description: t('admin.friendLinks.confirmDelete', { name: item.name }),
    confirmText: t('admin.common.delete'),
    variant: 'destructive',
  })
  if (!confirmed) return

  try {
    await adminAPI.deleteFriendLink(item.id)
    notifySuccess()
    void fetchFriendLinks()
  } catch (err: any) {
    notifyError(err?.message || t('admin.friendLinks.errors.deleteFailed'))
  }
}

const changePage = (nextPage: number) => {
  if (nextPage < 1 || nextPage > totalPages.value) return
  page.value = nextPage
  void fetchFriendLinks()
}

onMounted(() => {
  void fetchFriendLinks()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <h1 class="text-2xl font-semibold">{{ t('admin.friendLinks.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('admin.friendLinks.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <label class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-border bg-card px-3 py-2 text-xs font-medium">
          <Switch :model-value="applyEnabled" :disabled="savingConfig" @update:model-value="handleToggleApply" />
          <span>{{ t('admin.friendLinks.applyEnabledLabel') }}</span>
        </label>
        <Button class="w-full sm:w-auto" @click="openCreate">
          <Plus class="mr-1.5 h-4 w-4" />
          {{ t('admin.friendLinks.create') }}
        </Button>
      </div>
    </div>

    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-for="tab in statusTabs"
          :key="tab.key"
          type="button"
          class="inline-flex items-center gap-1.5 rounded-full border px-3.5 py-1.5 text-xs font-medium transition-colors"
          :class="statusFilter === tab.key
            ? 'border-primary bg-primary text-primary-foreground'
            : 'border-border bg-card text-muted-foreground hover:bg-muted hover:text-foreground'"
          @click="selectStatusTab(tab.key)"
        >
          <span>{{ tab.label }}</span>
          <span
            v-if="tab.key === 'pending' && Number(tab.count || 0) > 0"
            class="inline-flex min-w-[18px] items-center justify-center rounded-full bg-amber-500 px-1.5 py-0.5 text-[10px] font-bold text-white"
          >
            {{ tab.count }}
          </span>
        </button>
      </div>

      <div class="relative w-full sm:w-72">
        <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          v-model="searchKeyword"
          class="pl-9"
          :placeholder="t('admin.friendLinks.searchPlaceholder')"
        />
      </div>
    </div>

    <div class="overflow-x-auto rounded-xl border border-border bg-card">
      <Table class="min-w-[880px]">
        <TableHeader class="border-b border-border bg-muted/40 text-xs uppercase text-muted-foreground">
          <TableRow>
            <TableHead class="px-5 py-3">{{ t('admin.friendLinks.table.id') }}</TableHead>
            <TableHead class="px-5 py-3 min-w-[260px]">{{ t('admin.friendLinks.table.site') }}</TableHead>
            <TableHead class="px-5 py-3 min-w-[160px]">{{ t('admin.friendLinks.table.contactSource') }}</TableHead>
            <TableHead class="px-5 py-3">{{ t('admin.friendLinks.table.sort') }}</TableHead>
            <TableHead class="px-5 py-3">{{ t('admin.friendLinks.table.status') }}</TableHead>
            <TableHead class="px-5 py-3 min-w-[140px]">{{ t('admin.friendLinks.table.createdAt') }}</TableHead>
            <TableHead class="px-5 py-3 min-w-[220px] text-right">{{ t('admin.friendLinks.table.action') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody class="divide-y divide-border">
          <TableRow v-if="loading">
            <TableCell :colspan="7" class="p-0">
              <TableSkeleton :columns="7" :rows="5" />
            </TableCell>
          </TableRow>
          <TableRow v-else-if="items.length === 0">
            <TableCell colspan="7" class="px-6 py-10 text-center text-muted-foreground">
              {{ t('admin.friendLinks.empty') }}
            </TableCell>
          </TableRow>
          <TableRow v-for="item in items" :key="item.id" class="hover:bg-muted/30">
            <TableCell class="px-5 py-4">
              <IdCell :value="item.id" />
            </TableCell>
            <TableCell class="px-5 py-4">
              <div class="min-w-0 space-y-0.5">
                <div class="font-medium text-foreground">{{ item.name }}</div>
                <a
                  :href="safeHref(item.url)"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="inline-flex max-w-[300px] items-center gap-1 truncate text-xs text-primary hover:underline"
                >
                  <span class="truncate">{{ item.url }}</span>
                  <ExternalLink class="h-3 w-3 shrink-0" />
                </a>
                <p v-if="item.description" class="line-clamp-2 text-xs text-muted-foreground">
                  {{ item.description }}
                </p>
              </div>
            </TableCell>
            <TableCell class="px-5 py-4">
              <div class="space-y-1">
                <span class="inline-flex rounded-full border px-2 py-0.5 text-[11px]" :class="sourceBadgeClass(item.source)">
                  {{ t(`admin.friendLinks.sources.${item.source}`) }}
                </span>
                <div v-if="item.contact" class="text-xs text-foreground break-all">{{ item.contact }}</div>
                <div v-if="item.applicant_ip" class="font-mono text-[11px] text-muted-foreground">{{ item.applicant_ip }}</div>
              </div>
            </TableCell>
            <TableCell class="px-5 py-4 font-mono text-muted-foreground">
              {{ item.sort_order }}
            </TableCell>
            <TableCell class="px-5 py-4">
              <div class="space-y-1">
                <span class="inline-flex rounded-full border px-2.5 py-0.5 text-xs font-medium" :class="statusBadgeClass(item.status)">
                  {{ t(`admin.friendLinks.statuses.${item.status}`) }}
                </span>
                <div v-if="item.review_note" class="max-w-[160px] truncate text-[11px] text-muted-foreground" :title="item.review_note">
                  {{ item.review_note }}
                </div>
              </div>
            </TableCell>
            <TableCell class="px-5 py-4 text-xs text-muted-foreground">
              {{ formatDate(item.created_at) }}
            </TableCell>
            <TableCell class="px-5 py-4 text-right">
              <div class="flex flex-wrap items-center justify-end gap-1.5">
                <Button
                  v-if="item.status !== 'approved'"
                  size="sm"
                  variant="outline"
                  class="text-emerald-700 hover:bg-emerald-50 dark:text-emerald-300"
                  @click="handleQuickStatus(item, 'approved')"
                >
                  {{ t('admin.friendLinks.actions.approve') }}
                </Button>
                <Button
                  v-if="item.status !== 'rejected'"
                  size="sm"
                  variant="outline"
                  class="text-amber-700 hover:bg-amber-50 dark:text-amber-300"
                  @click="handleQuickStatus(item, 'rejected')"
                >
                  {{ t('admin.friendLinks.actions.reject') }}
                </Button>
                <Button size="sm" variant="outline" @click="openEdit(item)">
                  {{ t('admin.friendLinks.actions.edit') }}
                </Button>
                <Button size="sm" variant="destructive" @click="handleDelete(item)">
                  {{ t('admin.common.delete') }}
                </Button>
              </div>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>

    <div v-if="totalPages > 1" class="flex items-center justify-between text-sm text-muted-foreground">
      <span>{{ t('admin.friendLinks.pagination', { total, page, totalPages }) }}</span>
      <div class="flex items-center gap-2">
        <Button size="sm" variant="outline" :disabled="page <= 1" @click="changePage(page - 1)">
          {{ t('admin.friendLinks.prevPage') }}
        </Button>
        <Button size="sm" variant="outline" :disabled="page >= totalPages" @click="changePage(page + 1)">
          {{ t('admin.friendLinks.nextPage') }}
        </Button>
      </div>
    </div>

    <Dialog v-model:open="showModal" @update:open="(v) => { if (!v) closeModal() }">
      <DialogScrollContent class="w-[calc(100vw-1rem)] max-w-lg p-4 sm:p-6" @interact-outside="(e) => e.preventDefault()">
        <DialogHeader>
          <DialogTitle>{{ isEditing ? t('admin.friendLinks.modal.editTitle') : t('admin.friendLinks.modal.createTitle') }}</DialogTitle>
        </DialogHeader>

        <form class="space-y-4" @submit.prevent="submitForm">
          <div>
            <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
              {{ t('admin.friendLinks.form.name') }} *
            </label>
            <Input v-model="form.name" maxlength="100" :placeholder="t('admin.friendLinks.form.namePlaceholder')" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
              {{ t('admin.friendLinks.form.url') }} *
            </label>
            <Input v-model="form.url" maxlength="500" placeholder="https://example.com" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
              {{ t('admin.friendLinks.form.description') }}
            </label>
            <Textarea v-model="form.description" rows="2" maxlength="300" :placeholder="t('admin.friendLinks.form.descriptionPlaceholder')" />
          </div>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
                {{ t('admin.friendLinks.form.status') }}
              </label>
              <Select :model-value="form.status" @update:model-value="(val) => { form.status = (val as any) || 'approved' }">
                <SelectTrigger class="h-9 w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="approved">{{ t('admin.friendLinks.statuses.approved') }}</SelectItem>
                  <SelectItem value="pending">{{ t('admin.friendLinks.statuses.pending') }}</SelectItem>
                  <SelectItem value="rejected">{{ t('admin.friendLinks.statuses.rejected') }}</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <div>
              <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
                {{ t('admin.friendLinks.form.sortOrder') }}
              </label>
              <Input v-model.number="form.sort_order" type="number" placeholder="0" />
            </div>
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
              {{ t('admin.friendLinks.form.contact') }}
            </label>
            <Input v-model="form.contact" maxlength="120" :placeholder="t('admin.friendLinks.form.contactPlaceholder')" />
          </div>

          <div>
            <label class="mb-1.5 block text-xs font-medium text-muted-foreground">
              {{ t('admin.friendLinks.form.reviewNote') }}
            </label>
            <Input v-model="form.review_note" maxlength="300" :placeholder="t('admin.friendLinks.form.reviewNotePlaceholder')" />
          </div>

          <div v-if="formError" class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
            {{ formError }}
          </div>

          <div class="flex flex-col-reverse gap-3 border-t border-border pt-4 sm:flex-row sm:justify-end">
            <Button type="button" variant="outline" @click="closeModal">{{ t('admin.common.cancel') }}</Button>
            <Button type="submit" :disabled="submitting">
              {{ isEditing ? t('admin.common.save') : t('admin.friendLinks.create') }}
            </Button>
          </div>
        </form>
      </DialogScrollContent>
    </Dialog>
  </div>
</template>
