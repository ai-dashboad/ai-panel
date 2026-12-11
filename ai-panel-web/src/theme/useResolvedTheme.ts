import { useEffect, useState } from 'react'
import { useUserStore, type UiTheme } from '@/stores/user'
import type { ThemeMode } from './discordTheme'

function systemPrefersDark() {
  return typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches
}

export function resolveThemeMode(theme: UiTheme): ThemeMode {
  if (theme === 'system') return systemPrefersDark() ? 'dark' : 'light'
  return theme
}

/** Apply html[data-theme] + return resolved dark|light for Ant ConfigProvider */
export function useResolvedTheme(): ThemeMode {
  const theme = useUserStore((s) => s.theme)
  const [mode, setMode] = useState<ThemeMode>(() => resolveThemeMode(theme))

  useEffect(() => {
    const apply = () => {
      const next = resolveThemeMode(theme)
      setMode(next)
      document.documentElement.setAttribute('data-theme', next)
    }
    apply()
    if (theme !== 'system') return
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = () => apply()
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [theme])

  return mode
}
