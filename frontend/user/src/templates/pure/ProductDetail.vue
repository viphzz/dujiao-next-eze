<template>
  <div class="pb-16 pt-[92px]">
    <div class="mx-auto w-full max-w-[1280px] px-4 sm:px-6">
      <!-- 骨架屏 -->
      <div v-if="loading" class="space-y-5" aria-hidden="true">
        <div class="h-5 w-48 rounded-lg bg-[var(--pure-bg-surface)]"></div>
        <div class="pure-card h-80 animate-pulse p-6"></div>
        <div class="pure-card h-64 animate-pulse p-6"></div>
      </div>

      <div v-else-if="product" class="space-y-6">
        <!-- 面包屑 -->
        <BreadcrumbNav
          :items="[
            { label: t('nav.home'), to: '/' },
            { label: categoryName || t('nav.products'), to: backToListTo },
            { label: getLocalizedText(product.title) },
          ]"
        />

        <!-- 上方主选购白卡：左图 + 右规格/价格/操作 -->
        <section class="pure-card p-5 sm:p-8">
          <div class="grid grid-cols-1 gap-8 lg:grid-cols-[260px_minmax(0,1fr)]">
            <!-- 商品主图区 -->
            <div class="space-y-2.5">
              <div class="pure-icon-stage grid aspect-square w-full place-items-center overflow-hidden rounded-2xl border border-[var(--pure-border)] p-6">
                <img
                  v-if="currentImage"
                  :src="currentImage"
                  :alt="getLocalizedText(product.title)"
                  class="max-h-full max-w-full rounded-xl object-contain"
                />
                <span v-else class="text-5xl font-extrabold text-[var(--pure-ink-3)]">
                  {{ Array.from(getLocalizedText(product.title).trim())[0] || 'P' }}
                </span>
              </div>

              <div v-if="images.length > 1" class="flex gap-2 overflow-x-auto pb-1">
                <button
                  v-for="(img, idx) in images"
                  :key="idx"
                  type="button"
                  class="h-12 w-12 shrink-0 overflow-hidden rounded-xl border transition-all"
                  :class="currentImage === img ? 'border-[var(--pure-ink)] ring-1 ring-[var(--pure-ink)]' : 'border-[var(--pure-border)] opacity-70 hover:opacity-100'"
                  @click="currentImage = img"
                >
                  <img :src="img" alt="" class="h-full w-full object-cover" />
                </button>
              </div>
            </div>

            <!-- 右侧配置区 -->
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <span
                  v-if="categoryName"
                  class="inline-flex items-center rounded-full bg-[var(--pure-bg-soft)] px-2.5 py-0.5 text-xs font-medium text-[var(--pure-ink-2)]"
                >
                  {{ categoryName }}
                </span>
                <span
                  class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium"
                  :style="product.fulfillment_type === 'auto'
                    ? { backgroundColor: 'var(--pure-auto-bg)', color: 'var(--pure-auto-ink)' }
                    : { backgroundColor: 'var(--pure-manual-bg)', color: 'var(--pure-manual-ink)' }"
                >
                  {{ getFulfillmentTypeLabel(product.fulfillment_type) }}
                </span>
                <span class="inline-flex items-center gap-1 rounded-full bg-[var(--pure-bg-soft)] px-2.5 py-0.5 text-xs font-medium text-[var(--pure-ink-2)]">
                  <UserPlus v-if="product.purchase_type === 'guest'" class="h-3 w-3" />
                  <Lock v-else class="h-3 w-3" />
                  {{ getPurchaseTypeLabel(product.purchase_type) }}
                </span>
                <span class="inline-flex items-center rounded-full bg-[var(--pure-bg-soft)] px-2.5 py-0.5 text-xs font-medium text-[var(--pure-ink-2)]">
                  {{ getStockStatusLabel(product) }}
                </span>
              </div>

              <h1 class="mt-3 text-2xl font-bold tracking-[-0.025em] text-[var(--pure-ink)] sm:text-[26px]">
                {{ getLocalizedText(product.title) }}
              </h1>

              <p v-if="getLocalizedText(product.description)" class="mt-2 whitespace-pre-line text-sm leading-relaxed text-[var(--pure-ink-2)]">
                {{ getLocalizedText(product.description) }}
              </p>

              <!-- 实时单价与小计展示 -->
              <div class="mt-5 flex flex-wrap items-baseline gap-3 rounded-2xl bg-[var(--pure-bg-soft)] px-4 py-3.5 tabular-nums">
                <span class="text-2xl font-extrabold tracking-tight text-[var(--pure-ink)]">
                  {{ formatPrice(subtotalAmount, siteCurrency) }}
                </span>
                <span v-if="originalSubtotalDisplay" class="text-xs text-[var(--pure-ink-3)] line-through">
                  {{ originalSubtotalDisplay }}
                </span>
                <span v-if="price.note" class="rounded-full bg-[var(--pure-bg-surface)] px-2.5 py-0.5 text-xs font-semibold text-amber-600">
                  {{ price.label }} · {{ price.note }}
                </span>
              </div>

              <!-- 批发价 / 促销规则提示 -->
              <div v-if="selectedSkuWholesaleRules.length" class="mt-3 flex flex-wrap items-center gap-1.5 text-xs text-emerald-700">
                <span class="font-semibold">{{ t('products.wholesaleRulesTitle') }}：</span>
                <span
                  v-for="tier in selectedSkuWholesaleRules"
                  :key="`${tier.sku_id || tier.sku_code || 'all'}-${tier.min_quantity}`"
                  class="rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 font-medium"
                >
                  {{ formatWholesaleTier(tier) }}
                </span>
              </div>

              <div v-if="hasPromotionRules(product)" class="mt-3 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-800">
                <div class="font-semibold">{{ t('products.promotionRulesTitle') }}</div>
                <ul class="mt-1 space-y-0.5">
                  <li v-for="rule in getPromotionRules(product)" :key="rule.id">• {{ formatPromotionRule(rule) }}</li>
                </ul>
              </div>

              <!-- 规格 SKU 胶囊选择 -->
              <div v-if="activeSkus.length" class="mt-6">
                <div class="mb-2.5 text-xs font-semibold tracking-wide text-[var(--pure-ink-3)] uppercase">
                  {{ t('pure.stepSku') }}
                </div>
                <div class="flex flex-wrap gap-2.5">
                  <button
                    v-for="sku in activeSkus"
                    :key="sku.id"
                    type="button"
                    class="inline-flex min-h-[42px] items-center gap-2 rounded-full border px-4 py-2 text-xs font-medium transition-all"
                    :class="[
                      normalizeSkuId(sku.id) === selectedSkuId
                        ? 'border-[var(--pure-ink)] bg-[var(--pure-ink)] text-[var(--ui-text-on-accent)] shadow-xs'
                        : 'border-[var(--pure-border)] bg-[var(--pure-bg-surface)] text-[var(--pure-ink)] hover:border-[var(--pure-ink)]',
                      !isSkuPurchasable(sku) && 'cursor-not-allowed opacity-45',
                    ]"
                    :disabled="!isSkuPurchasable(sku)"
                    @click="selectedSkuId = normalizeSkuId(sku.id)"
                  >
                    <span>{{ skuDisplayText(sku) }}</span>
                    <span v-if="sku.price_amount != null" class="font-bold tabular-nums opacity-90">
                      {{ formatPrice(sku.price_amount, siteCurrency) }}
                    </span>
                    <span class="text-[11px] opacity-70">({{ skuStockText(sku) }})</span>
                  </button>
                </div>
                <p v-if="requiresSKUSelection" class="mt-2 text-xs font-medium text-amber-600">{{ t('productDetail.skuRequired') }}</p>
              </div>

              <!-- 数量与下单操作 -->
              <div class="mt-6 flex flex-wrap items-center gap-4">
                <div class="inline-flex items-center gap-1 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-soft)] p-1">
                  <button
                    type="button"
                    class="grid h-8 w-8 place-items-center rounded-full bg-[var(--pure-bg-surface)] text-[var(--pure-ink)] shadow-2xs transition-colors hover:bg-[var(--pure-bg-hover)] disabled:opacity-35"
                    :disabled="quantity <= quantityEffectiveMin"
                    @click="quantity = Math.max(quantityEffectiveMin, quantity - 1)"
                  >
                    <Minus class="h-3.5 w-3.5" />
                  </button>
                  <input
                    type="text"
                    inputmode="numeric"
                    class="h-8 w-11 bg-transparent text-center text-sm font-bold tabular-nums text-[var(--pure-ink)] outline-none"
                    :aria-label="t('productDetail.quantity')"
                    :value="quantity"
                    @change="handleQuantityInput($event)"
                    @keydown.enter.prevent="($event.target as HTMLInputElement)?.blur()"
                  />
                  <button
                    type="button"
                    class="grid h-8 w-8 place-items-center rounded-full bg-[var(--pure-bg-surface)] text-[var(--pure-ink)] shadow-2xs transition-colors hover:bg-[var(--pure-bg-hover)] disabled:opacity-35"
                    :disabled="quantityEffectiveLimit !== null && quantity >= quantityEffectiveLimit"
                    @click="quantity = quantity + 1"
                  >
                    <Plus class="h-3.5 w-3.5" />
                  </button>
                </div>

                <div ref="purchaseActionsRef" class="flex flex-1 flex-wrap items-center gap-2.5">
                  <Button
                    v-if="requiresLogin"
                    class="h-10.5 rounded-full px-6 text-sm font-medium"
                    @click="goLogin"
                  >
                    {{ t('productDetail.loginToBuy') }}
                  </Button>
                  <template v-else>
                    <Button
                      class="h-10.5 rounded-full px-6 text-sm font-medium"
                      :disabled="!canPurchase"
                      @click="buyNow"
                    >
                      <span>{{ t('productDetail.buyNow') }}</span>
                      <ArrowRight class="h-4 w-4" />
                    </Button>
                    <Button
                      variant="secondary"
                      class="h-10.5 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-5 text-sm font-medium text-[var(--pure-ink)] hover:bg-[var(--pure-bg-soft)]"
                      :disabled="!canPurchase"
                      @click="addToCart"
                    >
                      <ShoppingCart class="h-4 w-4" />
                      <span>{{ t('productDetail.addToCart') }}</span>
                    </Button>
                  </template>

                  <Button
                    v-if="canShareAffiliateLink"
                    variant="ghost"
                    class="h-10 rounded-full px-4 text-xs font-medium"
                    @click="copyAffiliateLink"
                  >
                    <Link2 class="h-3.5 w-3.5" />
                    <span>{{ t('productDetail.copyAffiliateLink') }}</span>
                  </Button>
                </div>
              </div>

              <div v-if="cannotPurchaseReason || purchaseWarning || affiliateRateHint" class="mt-3 space-y-2">
                <Alert v-if="cannotPurchaseReason" variant="destructive">
                  <AlertDescription class="font-semibold">{{ cannotPurchaseReason }}</AlertDescription>
                </Alert>
                <Alert v-if="purchaseWarning" class="border-amber-300 text-amber-700">
                  <AlertDescription class="font-semibold">{{ purchaseWarning }}</AlertDescription>
                </Alert>
                <p v-if="affiliateRateHint" class="text-xs text-[var(--pure-ink-3)]">{{ affiliateRateHint }}</p>
              </div>
            </div>
          </div>
        </section>

        <!-- 下方纯白卡片：商品详情与兑换须知 -->
        <section v-if="product.content" class="pure-card p-6 sm:p-8">
          <h2 class="mb-4 border-b border-[var(--pure-border)] pb-3 text-base font-bold text-[var(--pure-ink)]">
            {{ t('pure.stepDetail') }}
          </h2>
          <div
            v-html="processHtmlForDisplay(getLocalizedText(product.content))"
            class="prose prose-gray max-w-none theme-prose dark:prose-invert"
          ></div>
        </section>

        <!-- 关联文章 -->
        <section v-if="relatedPosts.length" class="space-y-3">
          <h2 class="text-base font-bold text-[var(--pure-ink)]">{{ t('productDetail.relatedPosts') }}</h2>
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <RouterLink
              v-for="rp in relatedPosts"
              :key="rp.id"
              :to="`/blog/${rp.slug}`"
              class="pure-card flex flex-col p-4 transition-opacity hover:opacity-85"
            >
              <h3 class="line-clamp-2 text-sm font-semibold text-[var(--pure-ink)]">{{ getLocalizedText(rp.title) }}</h3>
              <p v-if="rp.summary" class="mt-1.5 line-clamp-2 text-xs text-[var(--pure-ink-2)]">{{ getLocalizedText(rp.summary) }}</p>
              <time class="mt-3 text-[11px] text-[var(--pure-ink-3)]">{{ formatRelatedPostDate(rp.published_at) }}</time>
            </RouterLink>
          </div>
        </section>

        <div>
          <RouterLink
            :to="backToListTo"
            class="inline-flex h-9 items-center gap-1.5 rounded-full border border-[var(--pure-border)] bg-[var(--pure-bg-surface)] px-4 text-xs font-medium text-[var(--pure-ink)] hover:bg-[var(--pure-bg-soft)]"
          >
            <ArrowLeft class="h-3.5 w-3.5" />
            <span>{{ t('productDetail.backToProducts') }}</span>
          </RouterLink>
        </div>

        <ProductMobileBar
          :visible="showMobileBar && !!product && !loading"
          :requires-login="requiresLogin"
          :can-purchase="canPurchase"
          :show-member-price="mobileBarShowMemberPrice"
          :member-price-display="mobileBarMemberPriceDisplay"
          :show-sku-promotion-price="mobileBarShowSkuPromotionPrice"
          :sku-promotion-price-display="mobileBarSkuPromotionPriceDisplay"
          :show-sku-price="mobileBarShowSkuPrice"
          :sku-price-display="mobileBarSkuPriceDisplay"
          :show-product-promotion-price="mobileBarShowProductPromotionPrice"
          :product-promotion-price-display="mobileBarProductPromotionPriceDisplay"
          :product-price-display="mobileBarProductPriceDisplay"
          @add-to-cart="addToCart"
          @buy-now="buyNow"
          @go-login="goLogin"
        />
      </div>

      <!-- 错误空态 -->
      <EmptyState
        v-else
        size="lg"
        icon="alert"
        :title="t('productDetail.notFound')"
      >
        <template #action>
          <Button class="h-10 rounded-full" @click="loadProduct">
            <RotateCw class="h-4 w-4" />
            {{ t('errorBoundary.retry') }}
          </Button>
          <Button variant="secondary" as-child class="h-10 rounded-full">
            <RouterLink :to="backToListTo">{{ t('productDetail.backToProducts') }}</RouterLink>
          </Button>
        </template>
      </EmptyState>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowLeft,
  ArrowRight,
  Link2,
  Lock,
  Minus,
  Plus,
  RotateCw,
  ShoppingCart,
  UserPlus,
} from 'lucide-vue-next'
import { processHtmlForDisplay } from '../../utils/content'
import { resolveDetailPrice } from '../../utils/detailPrice'
import { useProductDetail } from '../../composables/useProductDetail'
import ProductMobileBar from '../../components/product/ProductMobileBar.vue'
import BreadcrumbNav from '../../components/BreadcrumbNav.vue'
import EmptyState from '../../components/EmptyState.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

const { t } = useI18n()

const purchaseActionsRef = ref<HTMLElement | null>(null)
const showMobileBar = ref(false)
let observer: IntersectionObserver | null = null

const setupMobileBarObserver = () => {
  if (observer) observer.disconnect()
  if (!purchaseActionsRef.value) return
  observer = new IntersectionObserver(
    (entries) => {
      const entry = entries[0]
      if (entry) showMobileBar.value = !entry.isIntersecting
    },
    { threshold: 0.1 }
  )
  observer.observe(purchaseActionsRef.value)
}

const {
  getLocalizedText, siteCurrency, formatPrice,
  getPurchaseTypeLabel, getFulfillmentTypeLabel, getStockStatusLabel,
  hasPromotionPrice, getPromotionPriceAmount, getPromotionSaveAmount,
  hasSkuPromotionPrice, getSkuPromotionSaveAmount,
  hasPromotionRules, getPromotionRules,
  formatPromotionRule, formatWholesaleTier, formatRelatedPostDate, normalizeSkuId,
  loading, product, relatedPosts, currentImage, selectedSkuId, quantity, purchaseWarning,
  activeSkus, selectedSku,
  selectedSkuMemberPrice, hasMemberPrice,
  hasSelectedSkuWholesalePrice, selectedSkuWholesaleFinalIsMember, selectedSkuWholesaleFinalPrice,
  selectedSkuWholesaleRules,
  selectedSkuPromotionPrice, selectedSkuPromotionFinalIsMember, selectedSkuPromotionFinalPrice,
  isSkuPurchasable, skuDisplayText, skuStockText,
  quantityEffectiveLimit, quantityEffectiveMin, handleQuantityInput,
  requiresLogin, requiresSKUSelection, canPurchase, cannotPurchaseReason,
  categoryName, images,
  backToListTo,
  addToCart, buyNow, goLogin, loadProduct,
  canShareAffiliateLink, copyAffiliateLink, affiliateRateHint,
  mobileBarShowMemberPrice, mobileBarMemberPriceDisplay,
  mobileBarShowSkuPromotionPrice, mobileBarSkuPromotionPriceDisplay,
  mobileBarShowSkuPrice, mobileBarSkuPriceDisplay,
  mobileBarShowProductPromotionPrice, mobileBarProductPromotionPriceDisplay, mobileBarProductPriceDisplay,
} = useProductDetail({ onLoaded: () => setupMobileBarObserver() })

const price = computed(() => {
  const sku = selectedSku.value
  const item = product.value
  const resolved = resolveDetailPrice({
    skuPrice: sku?.price_amount,
    wholesale: sku && hasSelectedSkuWholesalePrice.value
      ? { final: selectedSkuWholesaleFinalPrice.value, isMember: selectedSkuWholesaleFinalIsMember.value }
      : undefined,
    skuPromotion: sku && hasSkuPromotionPrice(sku)
      ? {
          price: selectedSkuPromotionPrice.value,
          save: getSkuPromotionSaveAmount(sku),
          memberFinal: selectedSkuPromotionFinalIsMember.value ? selectedSkuPromotionFinalPrice.value : undefined,
        }
      : undefined,
    memberPrice: hasMemberPrice.value ? selectedSkuMemberPrice.value : undefined,
    productPrice: item?.price_amount,
    productPromotion: hasPromotionPrice(item)
      ? { price: getPromotionPriceAmount(item), save: getPromotionSaveAmount(item) }
      : undefined,
  })
  const saved = `${t('products.saveAmount')} ${formatPrice(resolved.saved, siteCurrency.value)}`
  const kindLabel = resolved.kind
    ? {
        member: t('products.memberPriceTag'),
        wholesale: t('products.wholesaleTag'),
        promotion: t('products.promotionTag'),
      }[resolved.kind]
    : ''
  return {
    final: resolved.final,
    original: resolved.original,
    label: kindLabel,
    note: resolved.kind ? saved : '',
  }
})

const subtotalAmount = computed(() => {
  const unit = Number(price.value.final)
  const qty = Number(quantity.value) || 1
  if (!Number.isFinite(unit)) return price.value.final
  return (unit * qty).toFixed(2)
})

const originalSubtotalDisplay = computed(() => {
  if (!price.value.original) return ''
  const orig = Number(price.value.original)
  const qty = Number(quantity.value) || 1
  if (!Number.isFinite(orig)) return formatPrice(price.value.original, siteCurrency.value)
  return formatPrice((orig * qty).toFixed(2), siteCurrency.value)
})

onUnmounted(() => {
  if (observer) {
    observer.disconnect()
    observer = null
  }
})
</script>
