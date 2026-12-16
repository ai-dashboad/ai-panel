import { get } from './request'

export type ConnectFamilyName = 'claude' | 'openai' | 'gemini' | 'other'

export interface ConnectModel {
  id: string
  displayName: string
  provider: string
  protocols: string[]
  anthropicCompatible: boolean
  groupCode?: string
  contextWindow?: number
  maxOutputTokens?: number
}

export interface ConnectFamily {
  family: ConnectFamilyName
  recommended: string
  models: ConnectModel[]
}

/** GET /api/v1/connect/meta (backend/app/connect). Contains NO key material. */
export interface ConnectMeta {
  baseUrl: string
  baseUrlSource: 'env' | 'forwarded' | 'request'
  openaiBase: string
  anthropicBase: string
  endpoints: { chatCompletions: string; responses: string; messages: string; models: string }
  keyId?: string
  keyRestricted: boolean
  families: ConnectFamily[]
  claudeTiers: { opus: string; sonnet: string; haiku: string }
  /** false ⇒ gateway has no Gemini-native (/v1beta) routes; Gemini CLI cannot use it directly. */
  geminiNative: boolean
}

export const connectApi = {
  /** Only the non-secret keyId is ever sent (to respect that key's allowed models). */
  meta: (keyId?: string) =>
    get<ConnectMeta>('/connect/meta', { params: keyId ? { keyId } : undefined, skipErrorToast: true }),
}
