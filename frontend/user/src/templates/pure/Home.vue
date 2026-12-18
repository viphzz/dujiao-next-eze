<template>
  <div class="pb-16 pt-[92px]">
    <div class="mx-auto mb-4 w-full max-w-[1280px] px-4 sm:px-6">
      <NoticeBannerBar />
    </div>
    <PureCatalogBoard @category-name="seoCategoryName = $event" />

    <AnnouncementModal
      v-if="activeAnnouncement"
      :announcement="activeAnnouncement"
      :visible="announcementVisible"
      @update:visible="announcementVisible = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '../../stores/app'
import { usePageSeo } from '../../composables/usePageSeo'
import { useAnnouncement, type HomeAnnouncement } from '../../composables/useAnnouncement'
import PureCatalogBoard from './components/PureCatalogBoard.vue'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
import NoticeBannerBar from '../../components/NoticeBannerBar.vue'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const { shouldShow } = useAnnouncement()

const seoCategoryName = ref('')
const activeAnnouncement = ref<HomeAnnouncement | null>(null)
const announcementVisible = ref(false)

usePageSeo({
  canonicalPath: () => route.path,
  title: () => {
    if (route.name === 'category-products') return seoCategoryName.value || t('nav.products')
    if (route.name === 'products') return t('nav.products')
    return undefined
  },
})

onMounted(async () => {
  await appStore.loadConfig()
  const announcement = appStore.config?.announcement as HomeAnnouncement | undefined
  if (announcement && shouldShow(announcement)) {
    activeAnnouncement.value = announcement
    announcementVisible.value = true
  }
})
</script>
