<template>
  <div class="min-h-screen bg-background pb-16 pt-24 text-foreground">
    <div class="container mx-auto max-w-5xl px-4">
      <div class="mb-6 flex flex-wrap items-end justify-between gap-x-8 gap-y-4">
        <div>
          <h1 class="text-[28px] font-bold tracking-tight">{{ t('nav.blog') }}</h1>
          <p class="mt-1 text-sm text-muted-foreground">{{ t('blog.subtitle') }}</p>
        </div>
        <label class="flex h-11 w-full items-center gap-2 rounded-full bg-card px-4 theme-float focus-within:outline-2 focus-within:outline-primary sm:w-80">
          <Search class="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <input
            v-model="searchKeyword"
            type="text"
            :placeholder="t('blog.searchPlaceholder')"
            :aria-label="t('blog.searchPlaceholder')"
            class="min-w-0 flex-1 border-none bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
          />
          <button
            v-if="searchKeyword"
            type="button"
            class="-mr-2 flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
            :aria-label="t('blog.searchClear')"
            @click="searchKeyword = ''"
          >
            <X class="h-4 w-4" />
          </button>
        </label>
      </div>

      <div v-if="categories.length > 0" class="mb-5 flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="rounded-full px-3.5 py-1.5 text-xs font-medium transition-colors"
          :class="selectedCategoryId === null
            ? 'bg-foreground text-background'
            : 'border border-border/70 bg-card text-muted-foreground hover:bg-secondary hover:text-foreground'"
          @click="selectCategory(null)"
        >
          {{ t('blog.allCategories') }}
        </button>
        <button
          v-for="cat in categories"
          :key="cat.id"
          type="button"
          class="rounded-full px-3.5 py-1.5 text-xs font-medium transition-colors"
          :class="Number(selectedCategoryId) === Number(cat.id)
            ? 'bg-foreground text-background'
            : 'border border-border/70 bg-card text-muted-foreground hover:bg-secondary hover:text-foreground'"
          @click="selectCategory(Number(cat.id))"
        >
          {{ getLocalizedText(cat.name) }}
        </button>
      </div>

      <div v-if="loading" class="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div v-for="i in 6" :key="i" class="theme-skeleton h-[112px] rounded-2xl"></div>
      </div>

      <div v-else-if="posts.length > 0">
        <!-- 桌面端双栏紧凑列表，手机端自适应单栏列表，不展示封面 -->
        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <article
            v-for="post in posts"
            :key="post.id"
            class="post-card group flex cursor-pointer flex-col justify-between rounded-2xl border border-border/70 bg-card p-4 transition-colors hover:border-border hover:bg-secondary/40"
            @click="goToPost(post.slug)"
          >
            <div>
              <div class="flex items-center justify-between gap-2">
                <div class="flex flex-wrap items-center gap-2">
                  <span
                    v-if="post.is_pinned"
                    class="inline-flex shrink-0 items-center rounded-md border border-indigo-500/30 bg-indigo-500/10 px-1.5 py-0.5 text-[11px] font-medium text-indigo-600 dark:text-indigo-300"
                  >
                    {{ t('notice.pinned') }}
                  </span>
                  <span
                    v-if="getCategoryName(post.category_id)"
                    class="inline-flex shrink-0 items-center rounded-md border border-border/70 bg-secondary/70 px-1.5 py-0.5 text-[11px] font-medium text-foreground"
                  >
                    {{ getCategoryName(post.category_id) }}
                  </span>
                  <time class="text-xs tabular-nums text-muted-foreground">{{ formatDate(post.published_at) }}</time>
                </div>
                <ChevronRight class="h-4 w-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-foreground" aria-hidden="true" />
              </div>

              <h2 class="mt-2 line-clamp-2 text-[15px] font-semibold leading-snug tracking-tight transition-colors group-hover:text-primary md:text-base">
                <router-link :to="`/blog/${post.slug}`" class="focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary" @click.stop>
                  {{ getLocalizedText(post.title) }}
                </router-link>
              </h2>

              <p v-if="getLocalizedText(post.summary)" class="mt-1.5 line-clamp-2 text-[13px] leading-relaxed text-muted-foreground">
                {{ getLocalizedText(post.summary) }}
              </p>
            </div>
          </article>
        </div>

        <PaginationNav
          :current-page="currentPage"
          :total-pages="totalPages"
          @change-page="changePage"
        />
      </div>

      <EmptyState v-else size="lg" :title="searchKeyword.trim() ? t('blog.noResults') : t('blog.empty')">
        <template #icon>
          <BookOpen class="h-16 w-16 text-muted-foreground opacity-70" :stroke-width="1.5" />
        </template>
      </EmptyState>

      <FriendLinksSection class="mt-10" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { BookOpen, ChevronRight, Search, X } from 'lucide-vue-next'
import EmptyState from '../components/EmptyState.vue'
import FriendLinksSection from '../components/FriendLinksSection.vue'
import PaginationNav from '../components/PaginationNav.vue'
import { usePostList } from '../composables/usePostList'

const { t } = useI18n()

const {
  loading, posts, categories, selectedCategoryId, currentPage, totalPages, searchKeyword,
  getLocalizedText, getCategoryName, selectCategory, formatDate, goToPost, changePage,
} = usePostList('blog', { title: () => t('nav.blog'), canonicalPath: '/blog' })
</script>

<style scoped>
.post-card {
  transition: transform 200ms var(--ui-ease-out), box-shadow 200ms var(--ui-ease-out);
}
.post-card:hover {
  transform: translateY(-2px);
}
@media (prefers-reduced-motion: reduce) {
  .post-card { transition: none; }
  .post-card:hover { transform: none; }
}
</style>
