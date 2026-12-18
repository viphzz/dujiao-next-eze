<template>
  <section aria-labelledby="friend-links-heading" class="rounded-2xl border border-border/70 bg-card p-5 md:p-6">
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border/60 pb-4">
      <div class="min-w-0">
        <div class="flex items-center gap-2">
          <Link2 class="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
          <h2 id="friend-links-heading" class="text-base font-bold tracking-tight text-foreground md:text-lg">
            {{ t('blog.friendLinks.title') }}
          </h2>
        </div>
        <p class="mt-0.5 text-xs text-muted-foreground">
          {{ t('blog.friendLinks.subtitle') }}
        </p>
      </div>

      <Button
        v-if="applyEnabled"
        type="button"
        variant="outline"
        size="sm"
        class="rounded-full"
        @click="openModal"
      >
        <Plus class="mr-1 h-3.5 w-3.5" aria-hidden="true" />
        {{ t('blog.friendLinks.applyButton') }}
      </Button>
    </div>

    <div v-if="loading" class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2 md:grid-cols-3">
      <div v-for="i in 3" :key="i" class="theme-skeleton h-[68px] rounded-xl"></div>
    </div>

    <div v-else-if="links.length > 0" class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2 md:grid-cols-3">
      <a
        v-for="item in links"
        :key="item.id"
        :href="safeHref(item.url)"
        target="_blank"
        rel="noopener noreferrer"
        class="group flex items-center justify-between gap-3 rounded-xl border border-border/70 bg-background/60 px-4 py-3 transition-colors hover:border-border hover:bg-secondary/50 focus-visible:outline-2 focus-visible:outline-primary"
      >
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-1.5">
            <span class="truncate text-sm font-semibold text-foreground transition-colors group-hover:text-primary">
              {{ item.name }}
            </span>
          </div>
          <p v-if="item.description" class="mt-0.5 truncate text-xs text-muted-foreground">
            {{ item.description }}
          </p>
          <p v-else class="mt-0.5 truncate text-xs text-muted-foreground">
            {{ formatHost(item.url) }}
          </p>
        </div>

        <ExternalLink class="h-3.5 w-3.5 shrink-0 text-muted-foreground opacity-70 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
      </a>
    </div>

    <div v-else class="mt-4 rounded-xl border border-dashed border-border/70 px-4 py-6 text-center text-xs text-muted-foreground">
      {{ applyEnabled ? t('blog.friendLinks.empty') : t('blog.friendLinks.emptyClosed') }}
    </div>

    <Teleport to="body">
      <div
        v-if="modalOpen"
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs"
        role="dialog"
        aria-modal="true"
        aria-labelledby="friend-link-modal-title"
        @click.self="closeModal"
      >
        <div class="w-full max-w-md rounded-2xl border border-border bg-card p-5 text-card-foreground shadow-xl md:p-6">
          <div class="flex items-center justify-between gap-3 border-b border-border/60 pb-3">
            <h3 id="friend-link-modal-title" class="text-base font-bold">
              {{ t('blog.friendLinks.modalTitle') }}
            </h3>
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              :aria-label="t('blog.searchClear')"
              @click="closeModal"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <p class="mt-3 text-xs leading-relaxed text-muted-foreground">
            {{ t('blog.friendLinks.modalNotice') }}
          </p>

          <form class="mt-4 space-y-3.5" @submit.prevent="submitApplication">
            <!-- Honeypot field for bots -->
            <input
              v-model="form.website_hp"
              type="text"
              tabindex="-1"
              autocomplete="off"
              aria-hidden="true"
              class="sr-only"
            />

            <div class="space-y-1.5">
              <Label for="fl-name" class="text-xs font-medium">
                {{ t('blog.friendLinks.nameLabel') }} <span class="text-destructive">*</span>
              </Label>
              <Input
                id="fl-name"
                v-model="form.name"
                type="text"
                maxlength="100"
                :placeholder="t('blog.friendLinks.namePlaceholder')"
                required
              />
            </div>

            <div class="space-y-1.5">
              <Label for="fl-url" class="text-xs font-medium">
                {{ t('blog.friendLinks.urlLabel') }} <span class="text-destructive">*</span>
              </Label>
              <Input
                id="fl-url"
                v-model="form.url"
                type="url"
                maxlength="500"
                :placeholder="t('blog.friendLinks.urlPlaceholder')"
                required
              />
            </div>

            <div class="space-y-1.5">
              <Label for="fl-desc" class="text-xs font-medium">
                {{ t('blog.friendLinks.descLabel') }}
              </Label>
              <Textarea
                id="fl-desc"
                v-model="form.description"
                rows="2"
                maxlength="300"
                :placeholder="t('blog.friendLinks.descPlaceholder')"
              />
            </div>

            <div class="space-y-1.5">
              <Label for="fl-contact" class="text-xs font-medium">
                {{ t('blog.friendLinks.contactLabel') }}
              </Label>
              <Input
                id="fl-contact"
                v-model="form.contact"
                type="text"
                maxlength="120"
                :placeholder="t('blog.friendLinks.contactPlaceholder')"
              />
              <p class="text-[11px] text-muted-foreground">
                {{ t('blog.friendLinks.contactPrivacy') }}
              </p>
            </div>

            <div v-if="errorMsg" class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {{ errorMsg }}
            </div>

            <div v-if="successMsg" class="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-600 dark:text-emerald-400">
              {{ successMsg }}
            </div>

            <div class="flex items-center justify-end gap-2 pt-2">
              <Button type="button" variant="outline" size="sm" @click="closeModal">
                {{ t('blog.friendLinks.cancel') }}
              </Button>
              <Button type="submit" size="sm" :disabled="submitting">
                {{ submitting ? t('blog.friendLinks.submitting') : t('blog.friendLinks.submit') }}
              </Button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>
  </section>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ExternalLink, Link2, Plus, X } from 'lucide-vue-next'
import { friendLinkAPI } from '../api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'

interface PublicFriendLink {
  id: number
  name: string
  url: string
  description?: string
  sort_order?: number
}

const { t } = useI18n()

const loading = ref(true)
const applyEnabled = ref(true)
const links = ref<PublicFriendLink[]>([])

const modalOpen = ref(false)
const submitting = ref(false)
const errorMsg = ref('')
const successMsg = ref('')

const form = reactive({
  name: '',
  url: '',
  description: '',
  contact: '',
  website_hp: '',
})

const safeHref = (rawUrl: string): string => {
  try {
    const parsed = new URL(rawUrl)
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
      return parsed.toString()
    }
  } catch {
    // fallback blocked
  }
  return '#'
}

const formatHost = (rawUrl: string): string => {
  try {
    return new URL(rawUrl).host
  } catch {
    return rawUrl
  }
}

const isValidHttpUrl = (rawUrl: string): boolean => {
  try {
    const parsed = new URL(rawUrl.trim())
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

const loadLinks = async () => {
  loading.value = true
  try {
    const res = await friendLinkAPI.list()
    const payload = res.data?.data
    if (Array.isArray(payload)) {
      links.value = payload
      applyEnabled.value = true
    } else if (payload && typeof payload === 'object') {
      links.value = Array.isArray(payload.items) ? payload.items : []
      applyEnabled.value = payload.apply_enabled !== false
    } else {
      links.value = []
      applyEnabled.value = true
    }
  } catch {
    links.value = []
  } finally {
    loading.value = false
  }
}

const resetForm = () => {
  form.name = ''
  form.url = ''
  form.description = ''
  form.contact = ''
  form.website_hp = ''
  errorMsg.value = ''
  successMsg.value = ''
}

const openModal = () => {
  resetForm()
  modalOpen.value = true
}

const closeModal = () => {
  modalOpen.value = false
}

const onKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape' && modalOpen.value) {
    closeModal()
  }
}

const submitApplication = async () => {
  errorMsg.value = ''
  successMsg.value = ''

  const name = form.name.trim()
  const url = form.url.trim()
  if (!name) {
    errorMsg.value = t('blog.friendLinks.nameRequired')
    return
  }
  if (!isValidHttpUrl(url)) {
    errorMsg.value = t('blog.friendLinks.urlInvalid')
    return
  }

  submitting.value = true
  try {
    await friendLinkAPI.apply({
      name,
      url,
      description: form.description.trim() || undefined,
      contact: form.contact.trim() || undefined,
      website_hp: form.website_hp || undefined,
    })
    successMsg.value = t('blog.friendLinks.applySuccess')
    form.name = ''
    form.url = ''
    form.description = ''
    form.contact = ''
  } catch (err: any) {
    errorMsg.value = err?.message || err?.response?.data?.msg || t('blog.friendLinks.applyFailed')
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  void loadLinks()
  window.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
})
</script>
