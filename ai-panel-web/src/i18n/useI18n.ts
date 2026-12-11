import { useCallback, useMemo } from 'react'
import { useUserStore } from '@/stores/user'
import { normalizeLang, translate, type MsgKey } from './messages'

export function useI18n() {
  const language = useUserStore((s) => s.language)
  const setLanguage = useUserStore((s) => s.setLanguage)
  const lang = useMemo(() => normalizeLang(language), [language])

  const t = useCallback(
    (key: MsgKey, vars?: Record<string, string | number>) => translate(lang, key, vars),
    [lang],
  )

  return { lang, t, setLanguage, isZh: lang === 'zh-cn' }
}
