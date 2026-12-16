import { get, post, put } from './request'

export const MASKED_SECRET = '********'

export interface SystemSMTP {
  host: string
  port: number
  user: string
  password: string
  from: string
  tls: 'starttls' | 'tls' | 'none' | string
}

export interface SystemTurnstile {
  siteKey: string
  secret: string
}

export interface SystemOAuthProvider {
  clientId: string
  clientSecret: string
}

export interface SystemLoginThrottle {
  maxFails: number
  lockSeconds: number
  captchaAfter: number
  ipMaxFails: number
  ipRpm: number
}

export interface SystemLimits {
  defaultRpm: number
  defaultTpm: number
  defaultConcurrency: number
  userRpm: number
  userTpm: number
  userConcurrency: number
  defaultMaxTokens: number
}

export interface SystemRuntime {
  trustedProxyHops: number
  holdMaxAgeSec: number
  holdJanitorIntervalSec: number
  healthIntervalSec: number
  healthDisabled: boolean
}

export interface SystemAuthFeatures {
  registration: 'open' | 'invite' | 'closed' | string
  qrDisabled: boolean
}

export interface SystemSettings {
  publicBaseUrl: string
  smtp: SystemSMTP
  turnstile: SystemTurnstile
  oauth: Record<string, SystemOAuthProvider>
  login: SystemLoginThrottle
  auth: SystemAuthFeatures
  limits: SystemLimits
  runtime: SystemRuntime
}

export interface SystemSettingsEffective {
  publicBaseUrl: string
  smtpConfigured: boolean
  turnstileConfigured: boolean
  oauth: string[]
  loginDefaults: SystemLoginThrottle
  limitsDefaults?: SystemLimits
  limits?: SystemLimits
  runtimeDefaults?: Record<string, number | boolean>
  runtime?: {
    trustedProxyHops: number
    holdMaxAgeSec: number
    holdJanitorIntervalSec: number
    healthIntervalSec: number
    healthEnabled: boolean
  }
  source: {
    publicBaseUrl: string
    smtp: string
  }
}

export interface SystemSettingsView {
  settings?: SystemSettings
  effective?: SystemSettingsEffective
  masked?: boolean
}

const emptySettings = (): SystemSettings => ({
  publicBaseUrl: '',
  smtp: { host: '', port: 587, user: '', password: '', from: '', tls: 'starttls' },
  turnstile: { siteKey: '', secret: '' },
  oauth: {
    github: { clientId: '', clientSecret: '' },
    google: { clientId: '', clientSecret: '' },
    discord: { clientId: '', clientSecret: '' },
  },
  login: { maxFails: 0, lockSeconds: 0, captchaAfter: 0, ipMaxFails: 0, ipRpm: 0 },
  auth: { registration: 'open', qrDisabled: false },
  limits: {
    defaultRpm: 0,
    defaultTpm: 0,
    defaultConcurrency: 0,
    userRpm: 0,
    userTpm: 0,
    userConcurrency: 0,
    defaultMaxTokens: 0,
  },
  runtime: {
    trustedProxyHops: 0,
    holdMaxAgeSec: 0,
    holdJanitorIntervalSec: 0,
    healthIntervalSec: 0,
    healthDisabled: false,
  },
})

export function normalizeSystemSettings(raw?: Partial<SystemSettings> | null): SystemSettings {
  const base = emptySettings()
  if (!raw) return base
  return {
    publicBaseUrl: raw.publicBaseUrl ?? '',
    smtp: { ...base.smtp, ...raw.smtp },
    turnstile: { ...base.turnstile, ...raw.turnstile },
    oauth: {
      github: { ...base.oauth.github, ...raw.oauth?.github },
      google: { ...base.oauth.google, ...raw.oauth?.google },
      discord: { ...base.oauth.discord, ...raw.oauth?.discord },
    },
    login: { ...base.login, ...raw.login },
    auth: { ...base.auth, ...raw.auth },
    limits: { ...base.limits, ...raw.limits },
    runtime: { ...base.runtime, ...raw.runtime },
  }
}

export const systemSettingsApi = {
  get: () => get<SystemSettingsView>('/admin/system/settings'),
  put: (settings: SystemSettings) => put<{ settings: SystemSettings }>('/admin/system/settings', { settings }),
  testSMTP: (to?: string) => post<{ ok: boolean; to: string }>('/admin/system/settings/smtp/test', { to: to || undefined }),
}
