<template>
  <div class="pure-scope" :style="pureScopeStyle">
    <component :is="'style'" v-if="pureCustomCss">{{ pureCustomCss }}</component>
    <!-- 顶部悬浮纯白胶囊导航栏 -->
    <div class="pointer-events-none fixed inset-x-0 top-0 z-50 px-3 pt-3 sm:px-6 sm:pt-3.5">
      <header
        class="pointer-events-auto mx-auto flex h-[60px] w-full max-w-[1280px] items-center justify-between gap-2 rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-3 shadow-[var(--pure-shadow-card)] sm:gap-3 sm:px-5"
      >
        <!-- 左：站点标志 + 导航项 -->
        <div class="flex min-w-0 items-center gap-2 lg:gap-5">
          <RouterLink
            to="/"
            class="inline-flex min-w-0 shrink-0 items-center gap-2 text-[15px] font-bold tracking-[-0.02em] text-[var(--pure-ink)] transition-opacity hover:opacity-80 sm:gap-2.5"
            :title="brandSiteName"
          >
            <img
              v-if="brandLogo"
              :src="brandLogo"
              :alt="brandSiteName"
              class="h-6 max-w-[100px] shrink-0 rounded-lg object-contain sm:h-7 sm:max-w-[132px]"
            />
            <span
              v-else
              class="grid h-6 w-6 shrink-0 place-items-center rounded-lg bg-[var(--pure-ink)] text-xs font-extrabold text-[var(--ui-text-on-accent)] sm:h-7 sm:w-7"
            >
              {{ brandInitial }}
            </span>
            <span class="max-w-[110px] truncate sm:max-w-[11rem]">{{ brandSiteName }}</span>
          </RouterLink>

          <nav class="hidden items-center gap-1 lg:flex" :aria-label="t('nav.home')">
            <RouterLink
              to="/"
              class="inline-flex h-8.5 items-center gap-1.5 rounded-full px-3.5 text-[13.5px] font-medium transition-colors"
              :class="isShopActive
                ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]'
                : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
            >
              <ShoppingCart class="h-3.5 w-3.5 opacity-80" />
              <span>{{ t('pure.navShop') }}</span>
            </RouterLink>

            <RouterLink
              :to="ordersRoute"
              class="inline-flex h-8.5 items-center gap-1.5 rounded-full px-3.5 text-[13.5px] font-medium transition-colors"
              :class="isOrdersActive
                ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]'
                : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
            >
              <ClipboardList class="h-3.5 w-3.5 opacity-80" />
              <span>{{ t('pure.navOrders') }}</span>
            </RouterLink>

            <RouterLink
              v-if="blogEnabled"
              to="/blog"
              class="inline-flex h-8.5 items-center gap-1.5 rounded-full px-3.5 text-[13.5px] font-medium transition-colors"
              :class="route.path.startsWith('/blog')
                ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]'
                : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
            >
              <Newspaper class="h-3.5 w-3.5 opacity-80" />
              <span>{{ t('pure.navBlog') }}</span>
            </RouterLink>

            <RouterLink
              v-if="noticeEnabled"
              to="/notice"
              class="inline-flex h-8.5 items-center gap-1.5 rounded-full px-3.5 text-[13.5px] font-medium transition-colors"
              :class="route.path.startsWith('/notice')
                ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]'
                : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
            >
              <Megaphone class="h-3.5 w-3.5 opacity-80" />
              <span>{{ t('pure.navNotice') }}</span>
            </RouterLink>

            <template v-for="item in customNavItems" :key="item.key">
              <RouterLink
                v-if="item.type === 'route'"
                :to="item.path"
                class="inline-flex h-8.5 items-center rounded-full px-3 text-[13.5px] font-medium text-[var(--pure-ink-2)] transition-colors hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]"
                active-class="!bg-[var(--pure-bg-soft)] !font-semibold !text-[var(--pure-ink)]"
              >
                {{ item.label }}
              </RouterLink>
              <a
                v-else
                :href="item.path"
                :target="item.target"
                rel="noopener noreferrer"
                class="inline-flex h-8.5 items-center rounded-full px-3 text-[13.5px] font-medium text-[var(--pure-ink-2)] transition-colors hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]"
              >
                {{ item.label }}
              </a>
            </template>
          </nav>
        </div>

        <!-- 右：购物车 + 语言切换 + 日夜间切换 + 账户/余额胶囊 -->
        <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
          <!-- 购物车 -->
          <RouterLink
            to="/cart"
            class="relative inline-flex h-9 items-center gap-1.5 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-2.5 text-xs font-medium text-[var(--pure-ink)] transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] sm:px-3"
            :aria-label="t('navbar.cart')"
            :title="t('navbar.cart')"
          >
            <ShoppingCart class="h-4 w-4" />
            <span class="hidden sm:inline">{{ t('navbar.cart') }}</span>
            <span
              v-if="cartCount > 0"
              class="inline-grid h-4 min-w-4 place-items-center rounded-full bg-[var(--pure-ink)] px-1 text-[10px] font-bold leading-none text-[var(--ui-text-on-accent)] tabular-nums"
            >
              {{ cartCount > 99 ? '99+' : cartCount }}
            </span>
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
            class="grid h-9 w-9 place-items-center rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] text-[var(--pure-ink-2)] transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]"
            :aria-label="t('resellerConsole.common.toggleTheme')"
            :title="t('resellerConsole.common.toggleTheme')"
            @click="togglePureTheme"
          >
            <Sun v-if="isDark" class="h-4 w-4" />
            <Moon v-else class="h-4 w-4" />
          </button>

          <!-- 已登录：用户与余额胶囊 -->
          <template v-if="userAuthStore.isAuthenticated">
            <RouterLink
              to="/me"
              class="hidden h-9 items-center gap-2 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] pl-1.5 pr-3 text-xs transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] lg:inline-flex"
            >
              <span class="grid h-6 w-6 place-items-center rounded-full bg-[var(--pure-bg-soft)] text-[11px] font-bold text-[var(--pure-ink)]">
                {{ userInitial }}
              </span>
              <span class="flex flex-col leading-tight">
                <span class="max-w-[96px] truncate text-[12px] font-semibold text-[var(--pure-ink)]">{{ userDisplayName }}</span>
                <span class="text-[10.5px] text-[var(--pure-ink-3)] tabular-nums">
                  {{ t('pure.balance') }} {{ formattedBalance }}
                </span>
              </span>
            </RouterLink>
            <button
              type="button"
              class="hidden h-9 w-9 place-items-center rounded-full border border-[var(--pure-border)] text-[var(--pure-ink-2)] transition-colors hover:border-red-200 hover:bg-red-50 hover:text-red-600 lg:grid"
              :aria-label="t('navbar.logout')"
              :title="t('navbar.logout')"
              @click="userAuthStore.logout()"
            >
              <LogOut class="h-3.5 w-3.5" />
            </button>
          </template>

          <!-- 未登录：简洁登录胶囊 -->
          <RouterLink
            v-else
            to="/auth/login"
            class="hidden h-9 items-center justify-center rounded-full bg-[var(--pure-ink)] px-4 text-xs font-medium text-[var(--ui-text-on-accent)] transition-colors hover:bg-[var(--pure-ink-hover)] lg:inline-flex"
          >
            {{ t('navbar.login') }}
          </RouterLink>

          <!-- 移动端下拉菜单（点击弹出下拉框） -->
          <Popover v-model:open="showMobileMenu">
            <PopoverTrigger as-child>
              <button
                type="button"
                class="grid h-9 w-9 place-items-center rounded-full border border-[var(--pure-border)] text-[var(--pure-ink-2)] transition-colors hover:bg-[var(--pure-bg-soft)] lg:hidden"
                :aria-label="t('navbar.more')"
                :aria-expanded="showMobileMenu"
              >
                <X v-if="showMobileMenu" class="h-4 w-4" />
                <Menu v-else class="h-4 w-4" />
              </button>
            </PopoverTrigger>
            <PopoverContent
              align="end"
              :side-offset="10"
              class="w-60 rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] p-2 shadow-[var(--pure-shadow-float)] lg:hidden"
            >
              <div class="space-y-0.5">
                <RouterLink
                  to="/"
                  class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium transition-colors"
                  :class="isShopActive ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]' : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
                  @click="showMobileMenu = false"
                >
                  <ShoppingCart class="h-4 w-4 opacity-75" />
                  <span>{{ t('pure.navShop') }}</span>
                </RouterLink>
                <RouterLink
                  :to="ordersRoute"
                  class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium transition-colors"
                  :class="isOrdersActive ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]' : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
                  @click="showMobileMenu = false"
                >
                  <ClipboardList class="h-4 w-4 opacity-75" />
                  <span>{{ t('pure.navOrders') }}</span>
                </RouterLink>
                <RouterLink
                  v-if="blogEnabled"
                  to="/blog"
                  class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium transition-colors"
                  :class="route.path.startsWith('/blog') ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]' : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
                  @click="showMobileMenu = false"
                >
                  <Newspaper class="h-4 w-4 opacity-75" />
                  <span>{{ t('pure.navBlog') }}</span>
                </RouterLink>
                <RouterLink
                  v-if="noticeEnabled"
                  to="/notice"
                  class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium transition-colors"
                  :class="route.path.startsWith('/notice') ? 'bg-[var(--pure-bg-soft)] font-semibold text-[var(--pure-ink)]' : 'text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
                  @click="showMobileMenu = false"
                >
                  <Megaphone class="h-4 w-4 opacity-75" />
                  <span>{{ t('pure.navNotice') }}</span>
                </RouterLink>
                <template v-for="item in customNavItems" :key="`m-${item.key}`">
                  <RouterLink
                    v-if="item.type === 'route'"
                    :to="item.path"
                    class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]"
                    @click="showMobileMenu = false"
                  >
                    <span>{{ item.label }}</span>
                  </RouterLink>
                  <a
                    v-else
                    :href="item.path"
                    :target="item.target"
                    rel="noopener noreferrer"
                    class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium text-[var(--pure-ink-2)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]"
                    @click="showMobileMenu = false"
                  >
                    <span>{{ item.label }}</span>
                  </a>
                </template>
              </div>

              <div class="my-2 border-t border-[var(--pure-border)]"></div>

              <div class="space-y-0.5">
                <RouterLink
                  v-if="userAuthStore.isAuthenticated"
                  to="/me"
                  class="flex items-center justify-between rounded-xl px-3 py-2 text-[13.5px] font-medium text-[var(--pure-ink)] hover:bg-[var(--pure-bg-soft)]"
                  @click="showMobileMenu = false"
                >
                  <span class="flex items-center gap-2.5">
                    <User class="h-4 w-4 opacity-75" />
                    <span>{{ userDisplayName }}</span>
                  </span>
                  <span class="text-xs text-[var(--pure-ink-3)] tabular-nums">{{ formattedBalance }}</span>
                </RouterLink>
                <RouterLink
                  v-else
                  to="/auth/login"
                  class="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium text-[var(--pure-ink)] hover:bg-[var(--pure-bg-soft)]"
                  @click="showMobileMenu = false"
                >
                  <User class="h-4 w-4 opacity-75" />
                  <span>{{ t('navbar.login') }}</span>
                </RouterLink>
                <button
                  v-if="userAuthStore.isAuthenticated"
                  type="button"
                  class="flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-left text-[13.5px] font-medium text-red-600 hover:bg-red-50 dark:hover:bg-red-950/30"
                  @click="userAuthStore.logout(); showMobileMenu = false"
                >
                  <LogOut class="h-4 w-4 opacity-75" />
                  <span>{{ t('navbar.logout') }}</span>
                </button>
              </div>
            </PopoverContent>
          </Popover>
        </div>
      </header>
    </div>

    <!-- 主内容区 -->
    <main class="relative z-10 flex-1 pb-8">
      <slot />
    </main>

    <BackToTop />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ChevronDown,
  ClipboardList,
  Globe,
  LogOut,
  Megaphone,
  Menu,
  Moon,
  Newspaper,
  ShoppingCart,
  Sun,
  User,
  X,
} from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import BackToTop from '../../../components/BackToTop.vue'
import { walletAPI } from '../../../api'
import { useAppStore } from '../../../stores/app'
import { useCartStore } from '../../../stores/cart'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useNavConfig } from '../../../composables/useNavConfig'
import { useFooterConfig } from '../../../composables/useFooterConfig'
import { usePureTheme } from '../utils/pureTheme'
import '../styles/pure.css'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const cartStore = useCartStore()
const userAuthStore = useUserAuthStore()
const { blogEnabled, noticeEnabled, customNavItems } = useNavConfig()

const pureConfig = computed(() => (appStore.config?.pure_template_config || {}) as Record<string, unknown>)
const pureCustomCss = computed(() => {
  const raw = String(pureConfig.value?.custom_css || '').trim()
  return raw
})
const pureScopeStyle = computed<Record<string, string> | undefined>(() => {
  const accent = String(pureConfig.value?.accent_color || '').trim()
  if (!/^#[0-9a-fA-F]{6}$/.test(accent)) return undefined
  return {
    '--pure-ink': accent,
    '--pure-ink-hover': accent,
  }
})
const {
  brandSiteName,
  brandInitial,
  brandLogo,
} = useFooterConfig({ includeNotice: true })

const showMobileMenu = ref(false)
const langOpen = ref(false)
const walletBalance = ref<string>('0')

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

const cartCount = computed(() => cartStore.totalItems)

const ordersRoute = computed(() => (userAuthStore.isAuthenticated ? '/me/orders' : '/guest/orders'))

const isShopActive = computed(() =>
  ['home', 'products', 'category-products', 'product-detail'].includes(String(route.name || ''))
)

const isOrdersActive = computed(() =>
  route.path.startsWith('/guest/orders') || route.path.startsWith('/me/orders')
)

const userDisplayName = computed((): string => {
  const u = userAuthStore.user
  const raw = String(u?.nickname || u?.email || u?.username || '').trim()
  if (!raw) return t('navbar.personalCenter')
  return (raw.includes('@') ? raw.split('@')[0] : raw) || t('navbar.personalCenter')
})

const userInitial = computed(() => Array.from(userDisplayName.value || 'U')[0]?.toUpperCase() || 'U')

const currencySymbol = computed(() => {
  const cur = String(appStore.config?.currency || 'CNY').trim().toUpperCase()
  if (cur === 'CNY') return '¥'
  if (cur === 'USD') return '$'
  if (cur === 'EUR') return '€'
  return `${cur} `
})

const formattedBalance = computed(() => {
  const num = Number(walletBalance.value)
  if (!Number.isFinite(num)) return `${currencySymbol.value}0`
  const clean = Number.isInteger(num) ? String(num) : num.toFixed(2).replace(/\.?0+$/, '')
  return `${currencySymbol.value}${clean}`
})

const loadWalletBalance = async () => {
  if (!userAuthStore.isAuthenticated) {
    walletBalance.value = '0'
    return
  }
  try {
    const res = await walletAPI.account()
    walletBalance.value = String(res.data?.data?.balance ?? '0')
  } catch {
    walletBalance.value = '0'
  }
}

watch(() => userAuthStore.isAuthenticated, (authed) => {
  if (authed) void loadWalletBalance()
  else walletBalance.value = '0'
}, { immediate: true })

watch(() => route.fullPath, () => {
  showMobileMenu.value = false
})

const { isDark, syncPureTheme, togglePureTheme } = usePureTheme()

onMounted(() => {
  syncPureTheme()
})

onUnmounted(() => {
  document.body.classList.remove('pure-tokens')
})
</script>
