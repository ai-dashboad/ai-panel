/** Canonical app language codes (BCP-47-ish, match folder names under public/locales). */
export const SUPPORTED_LANGUAGES = ['en', 'zh-CN', 'ja'] as const

export type AppLanguage = (typeof SUPPORTED_LANGUAGES)[number]

export const LANGUAGE_LABELS: Record<AppLanguage, string> = {
  en: 'English',
  'zh-CN': '中文',
  ja: '日本語',
}

export const DEFAULT_LANGUAGE: AppLanguage = 'en'

/** Map browser / API / legacy store values → supported AppLanguage */
export function normalizeLanguage(raw?: string | null): AppLanguage {
  if (!raw) return DEFAULT_LANGUAGE
  const v = raw.trim().replace(/_/g, '-')
  const lower = v.toLowerCase()
  if (lower === 'zh' || lower === 'zh-cn' || lower === 'zh-hans' || lower.startsWith('zh')) {
    return 'zh-CN'
  }
  if (lower === 'ja' || lower === 'ja-jp' || lower.startsWith('ja')) return 'ja'
  if (lower === 'en' || lower.startsWith('en')) return 'en'
  const hit = SUPPORTED_LANGUAGES.find((l) => l.toLowerCase() === lower)
  return hit || DEFAULT_LANGUAGE
}

export function detectBrowserLanguage(): AppLanguage {
  if (typeof navigator === 'undefined') return DEFAULT_LANGUAGE
  const candidates = [...(navigator.languages || []), navigator.language].filter(Boolean)
  for (const c of candidates) {
    const n = normalizeLanguage(c)
    // Only accept if it actually matched the family (zh/ja/en), not silent default
    const lower = String(c).toLowerCase()
    if (lower.startsWith('zh') || lower.startsWith('ja') || lower.startsWith('en')) return n
  }
  return DEFAULT_LANGUAGE
}

/** Ant Design locale loader */
export async function loadAntdLocale(lng: AppLanguage) {
  switch (lng) {
    case 'zh-CN':
      return (await import('antd/locale/zh_CN')).default
    case 'ja':
      return (await import('antd/locale/ja_JP')).default
    default:
      return (await import('antd/locale/en_US')).default
  }
}

/** dayjs locale side-effect import */
export async function loadDayjsLocale(lng: AppLanguage) {
  switch (lng) {
    case 'zh-CN':
      await import('dayjs/locale/zh-cn')
      return 'zh-cn'
    case 'ja':
      await import('dayjs/locale/ja')
      return 'ja'
    default:
      await import('dayjs/locale/en')
      return 'en'
  }
}
