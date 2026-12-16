import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import HttpBackend from 'i18next-http-backend'
import {
  DEFAULT_LANGUAGE,
  SUPPORTED_LANGUAGES,
  detectBrowserLanguage,
  normalizeLanguage,
  type AppLanguage,
} from './languages'

/** Namespaces = Crowdin files under public/locales/{{lng}}/{{ns}}.json */
export const I18N_NAMESPACES = [
  'common',
  'nav',
  'layout',
  'settings',
  'auth',
  'security',
  'dashboard',
  'users',
  'keys',
  'providers',
  'models',
  'usage',
  'recharge',
  'payment',
  'pool',
  'alerts',
  'orders',
  'mcp',
  'skills',
  'prompts',
  'sessions',
  'subscription',
  'skus',
  'platforms',
  'setup',
  'error',
  'pricing',
  'docs',
  'demo',
  'system',
  'connect',
  'support',
  'dict',
] as const

export type I18nNamespace = (typeof I18N_NAMESPACES)[number]

/** Shell namespaces — preload to avoid nav/settings flash */
export const PRELOAD_NAMESPACES: I18nNamespace[] = ['common', 'nav', 'layout', 'settings']

/**
 * Crowdin OTA / CDN hot-update:
 * VITE_I18N_LOAD_PATH=https://distributions.crowdin.net/<hash>/{{lng}}/{{ns}}.json
 * Default: same-origin /locales (Vite public/ + Coolify static).
 */
const httpLoadPath =
  (import.meta.env.VITE_I18N_LOAD_PATH as string | undefined) ||
  '/locales/{{lng}}/{{ns}}.json'

let initPromise: Promise<typeof i18n> | null = null

export function initI18n(initialLng?: AppLanguage) {
  if (initPromise) return initPromise

  const lng = initialLng || detectBrowserLanguage()

  initPromise = i18n
    .use(HttpBackend)
    .use(initReactI18next)
    .init({
      lng,
      fallbackLng: DEFAULT_LANGUAGE,
      supportedLngs: [...SUPPORTED_LANGUAGES],
      load: 'currentOnly',
      defaultNS: 'common',
      ns: [...PRELOAD_NAMESPACES],
      backend: {
        loadPath: httpLoadPath,
        queryStringParams: import.meta.env.VITE_I18N_VERSION
          ? { v: String(import.meta.env.VITE_I18N_VERSION) }
          : undefined,
      },
      interpolation: {
        escapeValue: false,
      },
      react: {
        useSuspense: true,
      },
      returnNull: false,
    })
    .then(() => i18n)

  return initPromise
}

export async function changeAppLanguage(raw: string) {
  const lng = normalizeLanguage(raw)
  if (!i18n.isInitialized) await initI18n(lng)
  if (i18n.language !== lng) {
    await i18n.changeLanguage(lng)
  }
  if (typeof document !== 'undefined') {
    document.documentElement.lang = lng === 'zh-CN' ? 'zh-CN' : lng
  }
  return lng
}

/** Route-level lazy load: page mounts → ensureNamespaces('orders') */
export async function ensureNamespaces(ns: string | string[]) {
  const list = Array.isArray(ns) ? ns : [ns]
  if (!i18n.isInitialized) await initI18n()
  await i18n.loadNamespaces(list)
}

export { i18n, normalizeLanguage }
export default i18n
