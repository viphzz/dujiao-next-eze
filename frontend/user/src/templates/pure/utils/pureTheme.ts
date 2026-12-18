import { ref } from 'vue'

const PURE_THEME_KEY = 'dj-pure-theme'

const readSavedTheme = (): boolean => {
  if (typeof window === 'undefined') return false
  try {
    return localStorage.getItem(PURE_THEME_KEY) === 'dark'
  } catch {
    return false
  }
}

const isDark = ref<boolean>(readSavedTheme())

export const usePureTheme = () => {
  const apply = (dark: boolean) => {
    isDark.value = dark
    if (typeof document !== 'undefined') {
      document.documentElement.classList.toggle('dark', dark)
    }
  }

  const syncPureTheme = () => {
    apply(readSavedTheme())
    if (typeof document !== 'undefined') {
      document.body.classList.add('pure-tokens')
    }
  }

  const togglePureTheme = () => {
    const next = !isDark.value
    apply(next)
    try {
      localStorage.setItem(PURE_THEME_KEY, next ? 'dark' : 'light')
    } catch {
      /* ignore */
    }
  }

  return {
    isDark,
    syncPureTheme,
    togglePureTheme,
  }
}
