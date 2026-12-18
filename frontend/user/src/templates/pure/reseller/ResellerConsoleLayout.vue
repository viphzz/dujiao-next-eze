<template>
  <div class="pure-scope">
    <!-- 顶部悬浮纯白胶囊导航栏 -->
    <div class="pointer-events-none fixed inset-x-0 top-0 z-50 px-3 pt-3 sm:px-6 sm:pt-3.5">
      <header
        class="pointer-events-auto mx-auto flex h-[60px] w-full max-w-[1280px] items-center justify-between gap-2 rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-3 shadow-[var(--pure-shadow-card)] sm:gap-3 sm:px-5"
      >
        <!-- 左：手机端菜单按钮 + 品牌图标 + 当前页标题 -->
        <div class="flex min-w-0 items-center gap-2 sm:gap-3">
          <button
            type="button"
            class="grid h-9 w-9 shrink-0 place-items-center rounded-full border border-[var(--pure-border)] text-[var(--pure-ink-2)] transition-colors hover:bg-[var(--pure-bg-soft)] lg:hidden"
            :aria-label="t('resellerConsole.nav.dashboard')"
            @click="drawerOpen = true"
          >
            <Menu class="h-4 w-4" />
          </button>

          <RouterLink
            to="/"
            class="hidden shrink-0 items-center gap-2 text-[15px] font-bold tracking-[-0.02em] text-[var(--pure-ink)] transition-opacity hover:opacity-80 sm:inline-flex"
            :title="brandSiteName"
          >
            <img
              v-if="brandLogo"
              :src="brandLogo"
              :alt="brandSiteName"
              class="h-6 max-w-[120px] shrink-0 rounded-lg object-contain"
            />
            <span
              v-else
              class="grid h-6 w-6 shrink-0 place-items-center rounded-lg bg-[var(--pure-ink)] text-xs font-extrabold text-[var(--ui-text-on-accent)]"
            >
              {{ brandInitial }}
            </span>
            <span class="max-w-[10rem] truncate">{{ brandSiteName }}</span>
          </RouterLink>

          <span class="hidden h-4 w-px shrink-0 bg-[var(--pure-border)] sm:block"></span>

          <p class="min-w-0 truncate text-xs font-semibold text-[var(--pure-ink-2)] sm:text-sm">
            {{ currentTitle }}
          </p>
        </div>

        <!-- 右：返回个人中心 + 语言切换 + 日夜间切换 + 退出 -->
        <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
          <RouterLink
            to="/me"
            class="inline-flex h-8.5 items-center gap-1.5 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-2.5 text-xs font-medium text-[var(--pure-ink)] transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] sm:h-9 sm:px-3"
          >
            <ArrowLeft class="h-3.5 w-3.5 shrink-0" />
            <span class="whitespace-nowrap">{{ t('pure.backToPersonalCenter') }}</span>
          </RouterLink>

          <!-- 语言切换 -->
          <Popover v-model:open="langOpen">
            <PopoverTrigger as-child>
              <button
                type="button"
                class="inline-flex h-8.5 items-center gap-1 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-2 text-xs font-medium text-[var(--pure-ink)] transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] sm:h-9 sm:gap-1.5 sm:px-3"
                :aria-label="t('navbar.selectLanguage')"
              >
                <Globe class="h-3.5 w-3.5 text-[var(--pure-ink-2)]" />
                <span>{{ currentLocaleLabel }}</span>
                <ChevronDown class="hidden h-3 w-3 text-[var(--pure-ink-3)] sm:block" />
              </button>
            </PopoverTrigger>
            <PopoverContent align="end" class="w-40 rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] p-1.5 shadow-[var(--pure-shadow-float)]">
              <div class="space-y-0.5">
                <button
                  v-for="lang in languages"
                  :key="lang.code"
                  type="button"
                  class="flex w-full items-center justify-between rounded-xl px-2.5 py-2 text-left text-[13px] transition-colors hover:bg-[var(--pure-bg-soft)]"
                  :class="appStore.locale === lang.code ? 'font-semibold text-[var(--pure-ink)]' : 'text-[var(--pure-ink-2)]'"
                  @click="changeLanguage(lang.code)"
                >
                  <span>{{ lang.name }}</span>
                  <span v-if="appStore.locale === lang.code" class="h-1.5 w-1.5 rounded-full bg-[var(--pure-ink)]"></span>
                </button>
              </div>
            </PopoverContent>
          </Popover>

          <!-- 日间 / 夜间模式切换 -->
          <button
            type="button"
            class="grid h-8.5 w-8.5 place-items-center rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] text-[var(--pure-ink-2)] transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)] sm:h-9 sm:w-9"
            :aria-label="t('resellerConsole.common.toggleTheme')"
            :title="t('resellerConsole.common.toggleTheme')"
            @click="togglePureTheme"
          >
            <Sun v-if="isDark" class="h-4 w-4" />
            <Moon v-else class="h-4 w-4" />
          </button>

          <button
            v-if="userAuthStore.isAuthenticated"
            type="button"
            class="hidden h-9 w-9 place-items-center rounded-full border border-[var(--pure-border)] text-[var(--pure-ink-2)] transition-colors hover:border-red-200 hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-950/30 lg:grid"
            :aria-label="t('navbar.logout')"
            :title="t('navbar.logout')"
            @click="userAuthStore.logout()"
          >
            <LogOut class="h-3.5 w-3.5" />
          </button>
        </div>
      </header>
    </div>

    <!-- 主内容区：桌面端左吸顶侧栏 + 右内容卡片 -->
    <div class="mx-auto flex w-full max-w-[1280px] flex-1 items-start gap-6 px-4 pb-12 pt-[92px] sm:px-6">
      <aside class="hidden shrink-0 lg:sticky lg:top-[88px] lg:block lg:w-[264px]">
        <div class="pure-card p-5">
          <nav class="space-y-4">
            <div v-for="group in navGroups" :key="group.key">
              <p class="mb-2 text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
                {{ group.title }}
              </p>
              <div class="flex flex-col gap-2">
                <RouterLink
                  v-for="item in group.items"
                  :key="item.to"
                  :to="item.to"
                  class="flex w-full items-center gap-2.5 rounded-2xl border px-3 py-2.5 text-left text-[13.5px] transition-all"
                  :class="isActive(item.to)
                    ? 'border-[var(--pure-ink)] bg-[var(--pure-ink)] font-semibold text-[var(--ui-text-on-accent)] shadow-2xs'
                    : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] font-medium text-[var(--pure-ink-2)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
                  :aria-current="isActive(item.to) ? 'page' : undefined"
                >
                  <component :is="item.icon" class="h-4 w-4 shrink-0 opacity-85" />
                  <span class="truncate">{{ item.label }}</span>
                </RouterLink>
              </div>
            </div>
          </nav>
        </div>
      </aside>

      <main class="pure-reseller-panels w-full min-w-0 flex-1">
        <ResellerPageState v-if="!profileReady || profileLoading" loading :title="t('resellerConsole.common.loading')" />
        <RouterView v-else-if="canRenderCurrentModule" />
        <div v-else class="pure-card p-6 sm:p-10">
          <div class="mx-auto max-w-xl text-center">
            <span class="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-soft)] text-[var(--pure-ink)]">
              <ClipboardCheck class="h-6 w-6" />
            </span>
            <h2 class="mt-4 text-lg font-bold text-[var(--pure-ink)]">{{ t('resellerConsole.dashboard.inactiveTitle') }}</h2>
            <p class="mt-2 text-sm text-[var(--pure-ink-2)]">{{ t('resellerConsole.dashboard.inactiveDescription') }}</p>
            <Button as-child class="mt-5 rounded-full px-6">
              <RouterLink to="/reseller/apply">{{ t('resellerConsole.nav.apply') }}</RouterLink>
            </Button>
          </div>
        </div>
      </main>
    </div>

    <!-- 手机端左侧圆角滑出导航抽屉 -->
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
          v-if="drawerOpen"
          class="fixed inset-0 z-[60] bg-black/40 backdrop-blur-[2px] lg:hidden"
          @click="drawerOpen = false"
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
        <aside
          v-if="drawerOpen"
          class="fixed inset-y-0 left-0 z-[70] w-[280px] max-w-[82vw] overflow-y-auto rounded-r-3xl border-r border-[var(--pure-border)] bg-[var(--pure-bg-surface)] p-5 shadow-2xl lg:hidden"
        >
          <div class="flex items-start justify-between gap-2 pb-4">
            <div>
              <div class="text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
                RESELLER
              </div>
              <h2 class="mt-0.5 text-[20px] font-bold tracking-[-0.02em] text-[var(--pure-ink)]">
                {{ currentTitle }}
              </h2>
            </div>
            <button
              type="button"
              class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-[var(--pure-bg-soft)] text-[var(--pure-ink)]"
              :aria-label="t('common.cancel')"
              @click="drawerOpen = false"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <div class="space-y-4">
            <div v-for="group in navGroups" :key="`m-${group.key}`">
              <p class="mb-2 text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
                {{ group.title }}
              </p>
              <div class="flex flex-col gap-2">
                <RouterLink
                  v-for="item in group.items"
                  :key="`m-${item.to}`"
                  :to="item.to"
                  class="flex w-full items-center gap-2.5 rounded-2xl border px-3 py-2.5 text-left text-[13.5px] transition-all"
                  :class="isActive(item.to)
                    ? 'border-[var(--pure-ink)] bg-[var(--pure-ink)] font-semibold text-[var(--ui-text-on-accent)] shadow-2xs'
                    : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] font-medium text-[var(--pure-ink-2)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
                  @click="drawerOpen = false"
                >
                  <component :is="item.icon" class="h-4 w-4 shrink-0 opacity-85" />
                  <span class="truncate">{{ item.label }}</span>
                </RouterLink>
              </div>
            </div>
          </div>

          <div class="mt-5 flex flex-col gap-2 border-t border-[var(--pure-border)] pt-4">
            <RouterLink
              to="/me"
              class="flex w-full items-center gap-2.5 rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-3 py-2.5 text-[13.5px] font-medium text-[var(--pure-ink)] hover:bg-[var(--pure-bg-soft)]"
              @click="drawerOpen = false"
            >
              <ArrowLeft class="h-4 w-4 shrink-0 opacity-85" />
              <span>{{ t('pure.backToPersonalCenter') }}</span>
            </RouterLink>
            <button
              v-if="userAuthStore.isAuthenticated"
              type="button"
              class="flex w-full items-center gap-2.5 rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-3 py-2.5 text-left text-[13.5px] font-medium text-red-600 hover:bg-red-50 dark:hover:bg-red-950/30"
              @click="userAuthStore.logout(); drawerOpen = false"
            >
              <LogOut class="h-4 w-4 shrink-0 opacity-85" />
              <span>{{ t('navbar.logout') }}</span>
            </button>
          </div>
        </aside>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import {
  ArrowLeft,
  Banknote,
  ChevronDown,
  ClipboardCheck,
  FileText,
  Globe,
  LayoutGrid,
  LogOut,
  Menu,
  Moon,
  Settings,
  ShoppingBag,
  Sun,
  Tag,
  Upload,
  X,
} from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import ResellerPageState from '../../../components/reseller-console/ResellerPageState.vue'
import { useResellerProfile } from '../../../composables/reseller/useResellerProfile'
import { canRenderResellerConsoleModule } from '../../../utils/resellerConsole'
import { useAppStore } from '../../../stores/app'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useFooterConfig } from '../../../composables/useFooterConfig'
import { usePureTheme } from '../utils/pureTheme'
import '../styles/pure.css'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const userAuthStore = useUserAuthStore()
const { brandSiteName, brandInitial, brandLogo } = useFooterConfig()
const { isDark, syncPureTheme, togglePureTheme } = usePureTheme()
const { loading: profileLoading, state: profileState, load: loadProfile } = useResellerProfile()

const profileReady = ref(false)
const drawerOpen = ref(false)
const langOpen = ref(false)

const languages = [
  { code: 'zh-CN', name: '简体中文' },
  { code: 'zh-TW', name: '繁體中文' },
  { code: 'en-US', name: 'English' },
]

const currentLocaleLabel = computed(() => {
  if (appStore.locale === 'en-US') return 'EN'
  return appStore.locale === 'zh-TW' ? '繁' : '简'
})

const changeLanguage = (code: string) => {
  appStore.setLocale(code)
  langOpen.value = false
}

type NavDef = { to: string; label: string; icon: Component }

const groupDefs: Array<{ key: string; titleKey: string; items: NavDef[] }> = [
  {
    key: 'operations',
    titleKey: 'resellerConsole.navGroups.operations',
    items: [
      { to: '/reseller', label: 'resellerConsole.nav.dashboard', icon: LayoutGrid },
      { to: '/reseller/orders', label: 'resellerConsole.nav.orders', icon: ShoppingBag },
      { to: '/reseller/finance', label: 'resellerConsole.nav.finance', icon: Banknote },
      { to: '/reseller/ledger', label: 'resellerConsole.nav.ledger', icon: FileText },
      { to: '/reseller/withdraws', label: 'resellerConsole.nav.withdraws', icon: Upload },
    ],
  },
  {
    key: 'config',
    titleKey: 'resellerConsole.navGroups.config',
    items: [
      { to: '/reseller/domains', label: 'resellerConsole.nav.domains', icon: Globe },
      { to: '/reseller/site', label: 'resellerConsole.nav.site', icon: Settings },
      { to: '/reseller/products', label: 'resellerConsole.nav.products', icon: Tag },
    ],
  },
  {
    key: 'account',
    titleKey: 'resellerConsole.navGroups.account',
    items: [{ to: '/reseller/apply', label: 'resellerConsole.nav.apply', icon: ClipboardCheck }],
  },
]

const navGroups = computed(() =>
  groupDefs.map((group) => ({
    key: group.key,
    title: t(group.titleKey),
    items: group.items.map((item) => ({ ...item, label: t(item.label) })),
  })),
)

const isActive = (path: string) => {
  if (path === '/reseller') return route.path === path
  return route.path === path || route.path.startsWith(`${path}/`)
}

const currentTitle = computed(() => {
  for (const group of navGroups.value) {
    const hit = group.items.find((item) => isActive(item.to))
    if (hit) return hit.label
  }
  return t('resellerConsole.title')
})

const canRenderCurrentModule = computed(() => canRenderResellerConsoleModule(route.path, profileState.value))

watch(
  () => route.path,
  () => {
    drawerOpen.value = false
  },
)

onMounted(async () => {
  syncPureTheme()
  await loadProfile()
  profileReady.value = true
})

onUnmounted(() => {
  document.body.classList.remove('pure-tokens')
})
</script>

<style scoped>
.pure-reseller-panels :deep(.rounded-xl.border.bg-card:not(.border-dashed)),
.pure-reseller-panels :deep(.rounded-2xl.border.bg-card:not(.border-dashed)) {
  background-color: var(--pure-bg-surface);
  border: 1px solid var(--pure-border);
  border-radius: 20px;
  box-shadow: var(--pure-shadow-card);
}

.pure-reseller-panels :deep(.rounded-xl.border.bg-card .rounded-xl.border.bg-card:not(.border-dashed)) {
  background-color: var(--pure-bg-soft);
  border: 1px solid var(--pure-border);
  border-radius: 16px;
  box-shadow: none;
}

.pure-reseller-panels :deep([data-slot='button']) {
  border-radius: 9999px;
}
</style>
