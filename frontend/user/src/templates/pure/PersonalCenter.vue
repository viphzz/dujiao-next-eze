<template>
  <div class="pb-12 pt-[92px]">
    <div class="mx-auto w-full max-w-[1280px] px-4 sm:px-6">
      <div class="flex flex-col items-start gap-6 lg:flex-row">
        <!-- 桌面端左侧吸顶：账户信息 + 功能导航框 -->
        <aside class="hidden shrink-0 lg:sticky lg:top-[88px] lg:block lg:w-[264px]">
          <div class="pure-card p-5">
            <!-- 紧凑账户摘要 -->
            <div class="flex items-center gap-3 pb-4">
              <div class="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-[var(--pure-ink)] text-sm font-bold text-[var(--ui-text-on-accent)]">
                {{ displayInitial }}
              </div>
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-1.5">
                  <span class="truncate text-sm font-bold text-[var(--pure-ink)]">{{ userProfileStore.displayName }}</span>
                </div>
                <div class="mt-0.5 truncate text-xs text-[var(--pure-ink-3)]">
                  {{ userProfileStore.profile?.email || '-' }}
                </div>
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-1.5 border-b border-[var(--pure-border)] pb-4">
              <Badge :variant="emailVerifiedVariant" size="sm">{{ emailVerifiedLabel }}</Badge>
              <span
                v-if="userProfileStore.currentLevel"
                class="inline-flex h-5.5 items-center gap-1 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-soft)] px-2 text-[11px] font-medium text-[var(--pure-ink-2)]"
              >
                <Crown class="h-3 w-3" />
                {{ levelName(userProfileStore.currentLevel) }}
              </span>
            </div>

            <div class="mt-4 text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
              ACCOUNT
            </div>

            <nav class="mt-3 flex flex-col gap-2" :aria-label="t('personalCenter.title')">
              <button
                v-for="item in visibleSectionItems"
                :key="item.key"
                type="button"
                class="flex w-full items-center gap-2.5 rounded-2xl border px-3 py-2.5 text-left text-[13.5px] transition-all"
                :class="currentSection === item.key
                  ? 'border-[var(--pure-ink)] bg-[var(--pure-ink)] font-semibold text-[var(--ui-text-on-accent)] shadow-2xs'
                  : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] font-medium text-[var(--pure-ink-2)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
                :aria-current="currentSection === item.key ? 'page' : undefined"
                @click="selectSection(item.key)"
              >
                <component :is="item.icon" class="h-4 w-4 shrink-0 opacity-85" />
                <span class="truncate">{{ t(item.label) }}</span>
              </button>
            </nav>
          </div>
        </aside>

        <!-- 手机端顶部：紧凑账户卡 + 左侧导航抽屉触发器 -->
        <div class="pure-card w-full p-4 lg:hidden">
          <div class="flex items-center justify-between gap-3">
            <div class="flex min-w-0 items-center gap-3">
              <div class="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-[var(--pure-ink)] text-sm font-bold text-[var(--ui-text-on-accent)]">
                {{ displayInitial }}
              </div>
              <div class="min-w-0">
                <div class="truncate text-sm font-bold text-[var(--pure-ink)]">{{ userProfileStore.displayName }}</div>
                <div class="truncate text-xs text-[var(--pure-ink-3)]">{{ userProfileStore.profile?.email || '-' }}</div>
              </div>
            </div>
            <Badge :variant="emailVerifiedVariant" size="sm" class="shrink-0">{{ emailVerifiedLabel }}</Badge>
          </div>

          <button
            type="button"
            class="mt-3.5 flex w-full items-center justify-between gap-3 rounded-2xl border border-[var(--pure-border-strong)] bg-[var(--pure-bg-surface)] p-2 pl-2.5 text-left shadow-[0_2px_8px_rgba(15,23,42,0.05)] transition-all hover:border-[var(--pure-ink)] active:scale-[0.99]"
            @click="mobileMenuDrawerOpen = true"
          >
            <span class="flex min-w-0 items-center gap-2.5">
              <span class="grid h-8 w-8 shrink-0 place-items-center rounded-xl bg-[var(--pure-ink)] text-[var(--ui-text-on-accent)]">
                <component
                  v-if="activeSectionItem"
                  :is="activeSectionItem.icon"
                  class="h-4 w-4"
                />
              </span>
              <span class="truncate text-sm font-bold text-[var(--pure-ink)]">
                {{ activeSectionLabel }}
              </span>
            </span>
            <span class="inline-flex shrink-0 items-center gap-1 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-soft)] px-2.5 py-1 text-xs font-semibold text-[var(--pure-ink)]">
              <span>{{ t('pure.switchSection') }}</span>
              <ChevronsUpDown class="h-3.5 w-3.5 text-[var(--pure-ink-2)]" />
            </span>
          </button>
        </div>

        <!-- 右侧主内容区 -->
        <section class="pure-pc-panels w-full min-w-0 flex-1 space-y-5">
          <Alert
            v-if="globalAlert"
            :variant="pageAlertVariant(globalAlert.level)"
            :class="pageAlertToneClass(globalAlert.level)"
          >
            <AlertDescription>{{ globalAlert.message }}</AlertDescription>
          </Alert>

          <template v-if="currentSection === 'overview'">
            <!-- 概览主卡 + 四宫格单色指标 -->
            <div class="pure-card p-5 sm:p-6">
              <div class="text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
                OVERVIEW
              </div>
              <h1 class="mt-0.5 text-[22px] font-bold tracking-[-0.02em] text-[var(--pure-ink)]">
                {{ t('personalCenter.tabs.overview') }}
              </h1>

              <div class="mt-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
                <div class="rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-soft)]/70 p-4">
                  <div class="flex items-center justify-between text-xs text-[var(--pure-ink-3)]">
                    <span>{{ t('personalCenter.tabs.orders') }}</span>
                    <ShoppingBag class="h-4 w-4 opacity-70" />
                  </div>
                  <div class="mt-2 text-xl font-bold text-[var(--pure-ink)] tabular-nums">
                    {{ userProfileStore.loadingOrders ? '—' : userProfileStore.ordersTotal }}
                  </div>
                </div>

                <div class="rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-soft)]/70 p-4">
                  <div class="flex items-center justify-between text-xs text-[var(--pure-ink-3)]">
                    <span>{{ t('personalCenter.memberLevel.currentLevel') }}</span>
                    <Crown class="h-4 w-4 opacity-70" />
                  </div>
                  <div class="mt-2 flex items-center gap-1.5 text-base font-bold text-[var(--pure-ink)]">
                    <img
                      v-if="isImagePath(userProfileStore.currentLevel?.icon)"
                      :src="getImageUrl(userProfileStore.currentLevel!.icon)"
                      class="h-4 w-4 shrink-0 object-contain"
                      alt=""
                    />
                    <span class="truncate">{{ levelName(userProfileStore.currentLevel) }}</span>
                  </div>
                </div>

                <div class="rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-soft)]/70 p-4">
                  <div class="flex items-center justify-between text-xs text-[var(--pure-ink-3)]">
                    <span>{{ t('personalCenter.memberLevel.discountRate') }}</span>
                    <Percent class="h-4 w-4 opacity-70" />
                  </div>
                  <div class="mt-2 truncate text-base font-bold text-[var(--pure-ink)]">
                    {{ discountText }}
                  </div>
                </div>

                <div class="rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-soft)]/70 p-4">
                  <div class="flex items-center justify-between text-xs text-[var(--pure-ink-3)]">
                    <span>{{ t('personalCenter.overview.accountLabel') }}</span>
                    <ShieldCheck class="h-4 w-4 opacity-70" />
                  </div>
                  <div class="mt-2">
                    <Badge :variant="emailVerifiedVariant" size="sm">{{ emailVerifiedLabel }}</Badge>
                  </div>
                </div>
              </div>
            </div>

            <!-- 会员升级进度（若有等级体系） -->
            <div v-if="userProfileStore.memberLevels.length > 0" class="pure-card p-5 sm:p-6">
              <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                <div>
                  <p class="text-xs font-medium text-[var(--pure-ink-3)]">{{ t('personalCenter.memberLevel.currentLevel') }}</p>
                  <p class="mt-0.5 text-base font-bold text-[var(--pure-ink)]">{{ levelName(userProfileStore.currentLevel) }}</p>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                  <span class="rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-soft)] px-3 py-1 text-xs font-medium text-[var(--pure-ink)]">
                    {{ t('personalCenter.memberLevel.discountRate') }}
                    {{ userProfileStore.currentLevel && userProfileStore.currentLevel.discount_rate < 100
                      ? t('personalCenter.memberLevel.discountOff', { n: userProfileStore.currentLevel.discount_rate / 10 })
                      : t('personalCenter.memberLevel.noDiscount') }}
                  </span>
                  <Badge v-if="!userProfileStore.nextLevel && userProfileStore.currentLevel" variant="success" class="rounded-full px-3 py-1">
                    {{ t('personalCenter.memberLevel.highestLevel') }}
                  </Badge>
                </div>
              </div>

              <div v-if="userProfileStore.nextLevel && userProfileStore.upgradeProgress" class="mt-4 space-y-3 rounded-2xl border border-[var(--pure-border)] bg-[var(--pure-bg-soft)]/60 p-4">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-[var(--pure-ink-3)]">{{ t('personalCenter.memberLevel.nextLevel') }}</span>
                  <span class="font-semibold text-[var(--pure-ink)]">{{ levelName(userProfileStore.nextLevel) }}</span>
                </div>
                <div v-if="userProfileStore.upgradeProgress.rechargePercent !== null">
                  <div class="mb-1 flex justify-between text-xs text-[var(--pure-ink-2)] tabular-nums">
                    <span>{{ t('personalCenter.memberLevel.rechargeProgress') }}</span>
                    <span>{{ userProfileStore.upgradeProgress.recharged.toFixed(2) }} / {{ userProfileStore.upgradeProgress.rechargeThreshold.toFixed(2) }}</span>
                  </div>
                  <div class="h-1.5 w-full overflow-hidden rounded-full bg-[var(--pure-border)]">
                    <div class="h-full rounded-full bg-[var(--pure-ink)]" :style="{ width: userProfileStore.upgradeProgress.rechargePercent + '%' }"></div>
                  </div>
                </div>
                <div v-if="userProfileStore.upgradeProgress.spendPercent !== null">
                  <div class="mb-1 flex justify-between text-xs text-[var(--pure-ink-2)] tabular-nums">
                    <span>{{ t('personalCenter.memberLevel.spendProgress') }}</span>
                    <span>{{ userProfileStore.upgradeProgress.spent.toFixed(2) }} / {{ userProfileStore.upgradeProgress.spendThreshold.toFixed(2) }}</span>
                  </div>
                  <div class="h-1.5 w-full overflow-hidden rounded-full bg-[var(--pure-border)]">
                    <div class="h-full rounded-full bg-[var(--pure-ink)]" :style="{ width: userProfileStore.upgradeProgress.spendPercent + '%' }"></div>
                  </div>
                </div>
              </div>
            </div>

            <!-- 我的专属价 -->
            <div v-if="exclusivePriceItems.length > 0" class="pure-card p-5 sm:p-6">
              <div class="mb-1 flex items-center gap-2">
                <BadgePercent class="h-4 w-4 text-[var(--pure-ink-2)]" />
                <h3 class="text-base font-bold text-[var(--pure-ink)]">{{ t('personalCenter.exclusivePrice.title') }}</h3>
              </div>
              <p class="mb-4 text-xs text-[var(--pure-ink-3)]">{{ t('personalCenter.exclusivePrice.hint') }}</p>
              <div class="divide-y divide-[var(--pure-border)] rounded-2xl border border-[var(--pure-border)]">
                <div
                  v-for="item in visibleExclusivePriceItems"
                  :key="item.key"
                  class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div class="min-w-0">
                    <RouterLink v-if="item.to" :to="item.to" class="block truncate text-sm font-semibold text-[var(--pure-ink)] hover:underline">
                      {{ item.title }}
                    </RouterLink>
                    <span v-else class="block truncate text-sm font-semibold text-[var(--pure-ink-3)]">{{ item.title }}</span>
                    <div v-if="item.skuText" class="mt-0.5 truncate text-xs text-[var(--pure-ink-3)]">{{ item.skuText }}</div>
                  </div>
                  <div class="shrink-0 text-sm font-bold text-[var(--pure-ink)] tabular-nums">{{ item.priceText }}</div>
                </div>
              </div>
              <div v-if="hasMoreExclusivePrices" class="mt-3 text-center">
                <Button variant="ghost" size="sm" class="rounded-full" @click="toggleExclusivePrices">
                  {{ exclusivePriceExpanded
                    ? t('personalCenter.exclusivePrice.collapse')
                    : t('personalCenter.exclusivePrice.showAll', { n: exclusivePriceItems.length }) }}
                </Button>
              </div>
            </div>

            <!-- 近期订单（清单式极简行） -->
            <div class="pure-card p-5 sm:p-6">
              <div class="flex items-center justify-between gap-3 pb-4">
                <div>
                  <div class="text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
                    RECENT ORDERS
                  </div>
                  <h2 class="mt-0.5 text-lg font-bold text-[var(--pure-ink)]">
                    {{ t('personalCenter.overview.recentOrdersTitle') }}
                  </h2>
                </div>
                <RouterLink
                  to="/me/orders"
                  class="inline-flex h-8.5 items-center gap-1 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-3.5 text-xs font-medium text-[var(--pure-ink)] transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)]"
                >
                  <span>{{ t('personalCenter.overview.viewAllOrders') }}</span>
                  <ChevronRight class="h-3.5 w-3.5" />
                </RouterLink>
              </div>

              <div v-if="userProfileStore.loadingOrders" class="space-y-2.5">
                <div v-for="idx in 3" :key="idx" class="h-14 rounded-2xl bg-[var(--pure-bg-soft)] animate-pulse"></div>
              </div>

              <div v-else-if="userProfileStore.recentOrders.length === 0" class="rounded-2xl border border-dashed border-[var(--pure-border)] px-4 py-8 text-center text-sm text-[var(--pure-ink-3)]">
                {{ t('personalCenter.overview.emptyOrders') }}
              </div>

              <div v-else class="divide-y divide-[var(--pure-border)] border-t border-[var(--pure-border)]">
                <div
                  v-for="order in userProfileStore.recentOrders"
                  :key="order.order_no"
                  class="flex flex-col justify-between gap-3 py-4 transition-colors sm:flex-row sm:items-center"
                >
                  <div class="min-w-0">
                    <div class="font-mono text-xs font-medium text-[var(--pure-ink-2)]">
                      {{ t('orders.orderNo') }}：{{ order.order_no }}
                    </div>
                    <div class="mt-1 flex flex-wrap items-center gap-2.5 text-xs text-[var(--pure-ink-3)]">
                      <span class="text-sm font-bold text-[var(--pure-ink)] tabular-nums">
                        {{ formatMoney(order.total_amount, order.currency) }}
                      </span>
                      <span>·</span>
                      <span class="tabular-nums">{{ formatDate(order.created_at) }}</span>
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-2">
                    <Badge :variant="statusVariant(order.status)" size="sm">{{ statusLabel(order.status) }}</Badge>
                    <RouterLink
                      :to="`/orders/${order.order_no}`"
                      class="inline-flex h-8 items-center gap-1 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-3 text-xs font-medium text-[var(--pure-ink)] transition-colors hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)]"
                    >
                      <span>{{ t('orders.viewDetails') }}</span>
                      <ChevronRight class="h-3.5 w-3.5" />
                    </RouterLink>
                    <RouterLink
                      v-if="order.status === 'pending_payment'"
                      :to="`/pay?order_no=${order.order_no}`"
                      class="inline-flex h-8 items-center rounded-full bg-[var(--pure-ink)] px-3.5 text-xs font-medium text-[var(--ui-text-on-accent)] transition-colors hover:bg-[var(--pure-ink-hover)]"
                    >
                      {{ t('orders.payNow') }}
                    </RouterLink>
                  </div>
                </div>
              </div>
            </div>
          </template>

          <ProfilePanel v-else-if="currentSection === 'profile'" />
          <SecurityPanel v-else-if="currentSection === 'security'" />
          <OrdersPanel v-else-if="currentSection === 'orders'" />
          <WalletPanel v-else-if="currentSection === 'wallet'" />
          <AffiliatePanel v-else-if="currentSection === 'affiliate'" />
          <div v-else-if="currentSection === 'reseller' && canAccessResellerConsole" class="pure-card p-6">
            <h2 class="text-lg font-bold text-[var(--pure-ink)]">{{ t('resellerConsole.title') }}</h2>
            <p class="mt-2 text-sm text-[var(--pure-ink-2)]">{{ t('resellerConsole.dashboard.description') }}</p>
            <Button as-child class="mt-5 rounded-full">
              <RouterLink to="/reseller">{{ t('resellerConsole.nav.dashboard') }}</RouterLink>
            </Button>
          </div>
          <GiftCardPanel v-else-if="currentSection === 'giftCard'" />
          <ApiPanel v-else-if="currentSection === 'api'" />
          <OrdersPanel v-else />
        </section>
      </div>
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
          v-if="mobileMenuDrawerOpen"
          class="fixed inset-0 z-[60] bg-black/40 backdrop-blur-[2px] lg:hidden"
          @click="mobileMenuDrawerOpen = false"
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
          v-if="mobileMenuDrawerOpen"
          class="fixed inset-y-0 left-0 z-[70] w-[280px] max-w-[82vw] overflow-y-auto rounded-r-3xl border-r border-[var(--pure-border)] bg-[var(--pure-bg-surface)] p-5 shadow-2xl lg:hidden"
        >
          <div class="flex items-start justify-between gap-2 pb-4">
            <div>
              <div class="text-[11px] font-semibold tracking-[0.12em] text-[var(--pure-ink-3)] uppercase">
                ACCOUNT
              </div>
              <h2 class="mt-0.5 text-[20px] font-bold tracking-[-0.02em] text-[var(--pure-ink)]">
                {{ t('personalCenter.title') }}
              </h2>
            </div>
            <button
              type="button"
              class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-[var(--pure-bg-soft)] text-[var(--pure-ink)]"
              :aria-label="t('common.cancel')"
              @click="mobileMenuDrawerOpen = false"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <nav class="flex flex-col gap-2" :aria-label="t('personalCenter.title')">
            <button
              v-for="item in visibleSectionItems"
              :key="`m-${item.key}`"
              type="button"
              class="flex w-full items-center gap-2.5 rounded-2xl border px-3 py-2.5 text-left text-[13.5px] transition-all"
              :class="currentSection === item.key
                ? 'border-[var(--pure-ink)] bg-[var(--pure-ink)] font-semibold text-[var(--ui-text-on-accent)] shadow-2xs'
                : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] font-medium text-[var(--pure-ink-2)] hover:border-[var(--pure-border-strong)] hover:bg-[var(--pure-bg-soft)] hover:text-[var(--pure-ink)]'"
              @click="selectSection(item.key)"
            >
              <component :is="item.icon" class="h-4 w-4 shrink-0 opacity-85" />
              <span class="truncate">{{ t(item.label) }}</span>
            </button>
          </nav>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  BadgePercent,
  ChevronRight,
  ChevronsUpDown,
  Crown,
  Percent,
  ShieldCheck,
  ShoppingBag,
  X,
} from 'lucide-vue-next'
import { getImageUrl } from '../../utils/image'
import { pageAlertVariant, pageAlertToneClass } from '../../utils/alerts'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import ProfilePanel from '../../views/personal/ProfilePanel.vue'
import SecurityPanel from '../../views/personal/SecurityPanel.vue'
import OrdersPanel from '../../views/personal/OrdersPanel.vue'
import WalletPanel from '../../views/personal/WalletPanel.vue'
import GiftCardPanel from '../../views/personal/GiftCardPanel.vue'
import AffiliatePanel from '../../views/personal/AffiliatePanel.vue'
import ApiPanel from '../../views/personal/ApiPanel.vue'
import { usePersonalCenter, type PersonalSection } from '../../composables/usePersonalCenter'

const { t } = useI18n()

const props = withDefaults(defineProps<{ section?: PersonalSection }>(), {
  section: 'overview',
})

const mobileMenuDrawerOpen = ref(false)

const {
  userProfileStore, canAccessResellerConsole, visibleSectionItems, currentSection, globalAlert,
  displayInitial, switchSection, statusLabel, statusVariant, formatMoney, formatDate,
  emailVerifiedLabel, emailVerifiedVariant, discountText, isImagePath, levelName, exclusivePriceItems,
  visibleExclusivePriceItems, hasMoreExclusivePrices, exclusivePriceExpanded, toggleExclusivePrices,
} = usePersonalCenter(() => props.section)

const activeSectionItem = computed(() => {
  return visibleSectionItems.value.find((i) => i.key === currentSection.value) ?? visibleSectionItems.value[0]
})

const activeSectionLabel = computed(() => {
  return activeSectionItem.value ? t(activeSectionItem.value.label) : t('personalCenter.tabs.overview')
})

const selectSection = (section: PersonalSection) => {
  switchSection(section)
  mobileMenuDrawerOpen.value = false
}
</script>

<style scoped>
.pure-pc-panels :deep(.rounded-2xl.border.bg-card),
.pure-pc-panels :deep(.rounded-xl.border.bg-card),
.pure-pc-panels :deep(.rounded-\[22px\].bg-card) {
  background-color: var(--pure-bg-surface);
  border: 1px solid var(--pure-border);
  border-radius: 20px;
  box-shadow: var(--pure-shadow-card);
}
</style>
