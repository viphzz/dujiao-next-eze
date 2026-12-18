<template>
  <Transition
    enter-active-class="transition duration-300 ease-out"
    enter-from-class="opacity-0 scale-90"
    enter-to-class="opacity-100 scale-100"
    leave-active-class="transition duration-200 ease-in"
    leave-from-class="opacity-100 scale-100"
    leave-to-class="opacity-0 scale-90"
  >
    <Button
      v-if="visible"
      variant="secondary"
      size="icon"
      @click="scrollToTop"
      class="back-to-top fixed right-5 z-30 lg:z-40 h-11 w-11 rounded-full border shadow-lg transition-all hover:shadow-xl hover:-translate-y-0.5 [&_svg]:size-5"
      :class="mobileLiftHigh ? 'bottom-40 lg:bottom-20' : 'bottom-20'"
      :aria-label="t('common.backToTop')"
    >
      <ChevronUp />
    </Button>
  </Transition>
</template>

<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChevronUp } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { getActiveTemplate } from '@/templates/registry'

const { t } = useI18n()
const route = useRoute()
const visible = ref(false)

// 与 OnlineSupportWidget 保持垂直错位：客服在 bottom-24 时，回到顶部上移至 bottom-40；其余场景在 bottom-20
const mobileLiftHigh = computed(() => {
  const path = String(route.path || '')
  return /^\/products\/[^/]+/.test(path) || getActiveTemplate() === 'classic'
})

const onScroll = () => {
  visible.value = window.scrollY > 400
}

const scrollToTop = () => {
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

onMounted(() => window.addEventListener('scroll', onScroll, { passive: true }))
onUnmounted(() => window.removeEventListener('scroll', onScroll))
</script>
