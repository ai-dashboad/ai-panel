import { useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useUserStore } from '@/stores/user'
import { changeAppLanguage, ensureNamespaces, type I18nNamespace } from './config'
import {
  LANGUAGE_LABELS,
  SUPPORTED_LANGUAGES,
  normalizeLanguage,
  type AppLanguage,
} from './languages'
import { userApi } from '@/api/user'

type Vars = Record<string, string | number | boolean | null | undefined>

/**
 * Compatibility wrapper: keep t('keys.title') while i18next uses namespaces.
 * First segment → namespace; rest → key (supports plurals via options.count).
 */
export function useI18n(ns?: I18nNamespace | I18nNamespace[]) {
  const language = useUserStore((s) => s.language)
  const languageExplicit = useUserStore((s) => s.languageExplicit)
  const setLanguageLocal = useUserStore((s) => s.setLanguage)
  const token = useUserStore((s) => s.token)

  const namespaces = useMemo(() => {
    if (!ns) return ['common', 'nav', 'layout', 'settings'] as string[]
    return Array.isArray(ns) ? ns : [ns]
  }, [ns])

  const { t: i18nT, i18n, ready } = useTranslation(namespaces)

  const lang = useMemo(() => normalizeLanguage(i18n.language || language), [i18n.language, language])

  const t = useCallback(
    (key: string, vars?: Vars) => {
      const dot = key.indexOf('.')
      if (dot === -1) {
        return i18nT(key, vars as object)
      }
      const namespace = key.slice(0, dot)
      const rest = key.slice(dot + 1)
      const options: Record<string, unknown> = { ns: namespace, ...(vars || {}) }
      // plurals: prefer count over n
      if (vars && 'n' in vars && vars.count === undefined) {
        options.count = Number(vars.n)
      }
      // i18next interpolation uses {{name}}; we also accept legacy {name} via already-converted JSON
      return i18nT(rest, options)
    },
    [i18nT],
  )

  const setLanguage = useCallback(
    async (raw: string, opts?: { persistRemote?: boolean }) => {
      const next = await changeAppLanguage(raw)
      setLanguageLocal(next, true)
      if (opts?.persistRemote !== false && token) {
        try {
          await userApi.updateUserInfo({ language: next })
        } catch {
          // local preference still applied
        }
      }
      return next
    },
    [setLanguageLocal, token],
  )

  return {
    lang,
    t,
    i18n,
    ready,
    setLanguage,
    languageExplicit,
    supported: SUPPORTED_LANGUAGES,
    labels: LANGUAGE_LABELS,
    isZh: lang === 'zh-CN',
    ensureNamespaces,
  }
}

export type { AppLanguage }
