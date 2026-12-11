/**
 * @deprecated Legacy shim — translations live in public/locales/{{lng}}/{{ns}}.json (i18next).
 * Prefer useI18n() / changeAppLanguage().
 */
export type Lang = 'en' | 'zh-cn' | 'zh-CN' | 'ja'

export type { AppLanguage as MsgLang } from './languages'
export { normalizeLanguage as normalizeLang } from './languages'

/** @deprecated no longer used for typing keys */
export type MsgKey = string

export function translate(lang: string | null | undefined, key: string): string {
  void lang
  return key
}
