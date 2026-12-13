import { useEffect, useState, Suspense, type ReactNode } from 'react'
import { App as AntApp, ConfigProvider } from 'antd'
import { RouterProvider } from 'react-router-dom'
import { I18nextProvider } from 'react-i18next'
import dayjs from 'dayjs'
import { router } from './router'
import { useUserStore } from './stores/user'
import { getDiscordTheme } from './theme/discordTheme'
import { useResolvedTheme } from './theme/useResolvedTheme'
import { changeAppLanguage, i18n, initI18n } from './i18n/config'
import {
  detectBrowserLanguage,
  loadAntdLocale,
  loadDayjsLocale,
  normalizeLanguage,
  type AppLanguage,
} from './i18n/languages'
import EmptyState from './components/EmptyState'
import './theme/tokens.css'
import './styles/discord-overlays.scss'

type AntdLocale = Awaited<ReturnType<typeof loadAntdLocale>>

function resolvePreferredLanguage(): AppLanguage {
  const state = useUserStore.getState()
  if (state.userInfo?.language) return normalizeLanguage(state.userInfo.language)
  if (state.languageExplicit && state.language) return normalizeLanguage(state.language)
  return detectBrowserLanguage()
}

function AppShell({ children }: { children: ReactNode }) {
  const mode = useResolvedTheme()
  const language = useUserStore((s) => s.language)
  const languageExplicit = useUserStore((s) => s.languageExplicit)
  const userLang = useUserStore((s) => s.userInfo?.language)
  const [antdLocale, setAntdLocale] = useState<AntdLocale>()

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      const preferred = resolvePreferredLanguage()
      await changeAppLanguage(preferred)
      const st = useUserStore.getState()
      if (st.language !== preferred) {
        useUserStore.setState({ language: preferred })
      }
      const dayjsLng = await loadDayjsLocale(preferred)
      dayjs.locale(dayjsLng)
      const ant = await loadAntdLocale(preferred)
      if (!cancelled) setAntdLocale(ant)
    })()
    return () => {
      cancelled = true
    }
  }, [language, languageExplicit, userLang])

  if (!antdLocale) {
    return (
      <div style={{ padding: 48, textAlign: 'center', color: 'var(--dc-text-muted)' }}>…</div>
    )
  }

  return (
    <ConfigProvider locale={antdLocale} theme={getDiscordTheme(mode)} renderEmpty={() => <EmptyState compact />}>
      <AntApp>{children}</AntApp>
    </ConfigProvider>
  )
}

export default function App() {
  const [ready, setReady] = useState(i18n.isInitialized)

  useEffect(() => {
    const lng = resolvePreferredLanguage()
    void initI18n(lng).then(async () => {
      await changeAppLanguage(lng)
      setReady(true)
    })
  }, [])

  if (!ready) {
    return (
      <div style={{ padding: 48, textAlign: 'center', color: 'var(--dc-text-muted)' }}>…</div>
    )
  }

  return (
    <I18nextProvider i18n={i18n}>
      <Suspense
        fallback={
          <div style={{ padding: 48, textAlign: 'center', color: 'var(--dc-text-muted)' }}>…</div>
        }
      >
        <AppShell>
          <RouterProvider router={router} />
        </AppShell>
      </Suspense>
    </I18nextProvider>
  )
}
