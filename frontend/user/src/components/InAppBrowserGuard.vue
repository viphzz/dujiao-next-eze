<template>
  <div class="guard-root fixed inset-0 z-[9999] overflow-hidden select-none">
    <DynamicArenaBackground v-if="gameEnabled" provider="openai" />

    <!-- 右上角引导箭头：指向微信/QQ 右上角菜单 -->
    <div class="guard-pill pointer-events-none fixed top-3 right-4 z-20 flex items-center gap-2 rounded-full px-3.5 py-1.5 text-xs font-medium shadow-sm">
      <span>{{ t('inAppGuard.topRightHint') }}</span>
      <span class="inline-block animate-bounce text-base leading-none">↗</span>
    </div>

    <!-- 居中防屏蔽引导卡片 -->
    <div
      class="pointer-events-none relative z-10 flex min-h-screen w-full justify-center px-4"
      :class="gameEnabled ? 'items-start pt-[112px] pb-[196px] sm:pt-[120px] sm:pb-[210px]' : 'items-center py-12'"
    >
      <div class="guard-card pointer-events-auto w-full max-w-md rounded-2xl p-5 shadow-xl sm:p-6">
        <div class="guard-icon mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-2xl shadow-sm">
          <svg class="h-6 w-6" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="10" />
            <line x1="2" y1="12" x2="22" y2="12" />
            <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z" />
          </svg>
        </div>

        <h1 class="guard-title text-center text-xl font-semibold tracking-tight">
          {{ t('inAppGuard.title') }}
        </h1>
        <p class="guard-desc mt-2.5 text-center text-sm leading-relaxed">
          {{ t('inAppGuard.desc') }}
        </p>

        <div class="guard-steps mt-4 rounded-xl px-3.5 py-2.5 text-xs leading-relaxed">
          {{ t('inAppGuard.stepsHint') }}
        </div>

        <div class="mt-5 flex flex-col gap-2.5 sm:flex-row">
          <button
            type="button"
            class="guard-btn-primary inline-flex h-10 flex-1 items-center justify-center rounded-xl px-4 text-sm font-medium transition active:scale-[0.99]"
            @click="tryOpenExternalBrowser"
          >
            {{ t('inAppGuard.openBrowser') }}
          </button>
          <button
            type="button"
            class="guard-btn-secondary inline-flex h-10 items-center justify-center rounded-xl px-4 text-sm font-medium transition active:scale-[0.99]"
            @click="copyCurrentUrl"
          >
            {{ copied ? t('inAppGuard.copied') : t('inAppGuard.copyLink') }}
          </button>
        </div>

        <p v-if="jumpTip" class="guard-tip mt-3 text-center text-xs font-medium">
          {{ jumpTip }}
        </p>

        <div v-if="gameEnabled" class="guard-arena-hint mt-4 flex items-center justify-center gap-1.5 pt-3 text-[11px]">
          <span class="inline-block h-1.5 w-1.5 rounded-full bg-emerald-500"></span>
          <span>{{ t('inAppGuard.arenaHint') }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DynamicArenaBackground from './DynamicArenaBackground.vue'

withDefaults(defineProps<{
  gameEnabled?: boolean
}>(), {
  gameEnabled: true,
})

const { t } = useI18n()
const copied = ref(false)
const jumpTip = ref('')

const getCleanUrl = () => {
  if (typeof window === 'undefined') return ''
  try {
    const url = new URL(window.location.href)
    url.searchParams.delete('preview_antiblock')
    return url.toString()
  } catch {
    return window.location.href
  }
}

const copyTextToClipboard = async (text: string): Promise<boolean> => {
  if (!text) return false
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {}
  try {
    const input = document.createElement('textarea')
    input.value = text
    input.setAttribute('readonly', '')
    input.style.position = 'fixed'
    input.style.opacity = '0'
    document.body.appendChild(input)
    input.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(input)
    return ok
  } catch {
    return false
  }
}

const copyCurrentUrl = async () => {
  const url = getCleanUrl()
  const ok = await copyTextToClipboard(url)
  if (ok) {
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2200)
  }
}

const tryOpenExternalBrowser = async () => {
  const targetUrl = getCleanUrl()
  if (!targetUrl) return

  await copyCurrentUrl()

  const ua = navigator.userAgent || ''
  const isAndroid = /Android/i.test(ua)

  if (isAndroid) {
    try {
      const parsed = new URL(targetUrl)
      const scheme = parsed.protocol.replace(':', '')
      const intentUrl = `intent://${parsed.host}${parsed.pathname}${parsed.search}${parsed.hash}#Intent;scheme=${scheme};action=android.intent.action.VIEW;category=android.intent.category.BROWSABLE;end`
      window.location.href = intentUrl
    } catch {}
  } else {
    try {
      window.open(targetUrl, '_blank', 'noopener,noreferrer')
    } catch {}
  }

  jumpTip.value = t('inAppGuard.manualFallbackHint')
}
</script>

<style scoped>
.guard-root {
  background: #f8fafc;
  color: #0f172a;
}

.guard-pill {
  background: rgba(255, 255, 255, 0.94);
  border: 1px solid #e2e8f0;
  color: #1e293b;
  backdrop-filter: blur(8px);
}

.guard-card {
  background: rgba(255, 255, 255, 0.94);
  border: 1px solid rgba(226, 232, 240, 0.95);
  backdrop-filter: blur(12px);
}

.guard-icon {
  background: #0f172a;
  color: #ffffff;
}

.guard-title {
  color: #0f172a;
}

.guard-desc {
  color: #475569;
}

.guard-steps {
  background: #f1f5f9;
  border: 1px solid #e2e8f0;
  color: #475569;
}

.guard-btn-primary {
  background: #0f172a;
  color: #ffffff;
  cursor: pointer;
}

.guard-btn-primary:hover {
  background: #1e293b;
}

.guard-btn-secondary {
  background: #ffffff;
  border: 1px solid #cbd5e1;
  color: #1e293b;
  cursor: pointer;
}

.guard-btn-secondary:hover {
  background: #f8fafc;
}

.guard-tip {
  color: #b45309;
}

.guard-arena-hint {
  border-top: 1px solid #e2e8f0;
  color: #64748b;
}
</style>
