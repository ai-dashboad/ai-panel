import { del, get, post, put } from './request'

export type SupportChannel = 'discord' | 'telegram' | 'email'

export interface SupportSettings {
  enabled: boolean
  chatwoot: {
    baseUrl: string
    accountId: string
    apiToken: string
    websiteToken: string
    identityKey: string
    dashboardKey: string
    inboxId?: string
    webhookSecret?: string
  }
  telegram: { enabled: boolean; botToken: string; botUsername: string; webhookSecret: string }
  discord: {
    enabled: boolean
    botToken: string
    publicKey: string
    applicationId: string
    guildId: string
    supportChannelId: string
    opsWebhookUrl: string
    relayEnabled: boolean
    gatewayEnabled: boolean
  }
  email: { enabled: boolean }
  webhook: { enabled: boolean; url: string; secret: string }
  channels: SupportChannel[]
  publicBaseUrl: string
}

export interface SupportSettingsView {
  settings: SupportSettings
  maskedValue: string
  baseUrl: string
  webhookUrl: string
  discordInteractionsUrl?: string
  chatwootWebhookUrl?: string
  smtp: boolean
  dashboardAppUrl?: string
  systemSettingsPath?: string
}

export interface NotificationLogRow {
  id: number
  userId: number
  username: string
  event: string
  channel: string
  status: 'sent' | 'failed' | 'skipped'
  error: string
  createdAt: string
}

export interface TestAttempt {
  channel: string
  status: 'sent' | 'failed' | 'skipped'
  error?: string
}

export interface WidgetConfig {
  enabled: boolean
  baseUrl?: string
  websiteToken?: string
  locale?: string
  /** Present only when an identity key is configured (signed identity). */
  identifier?: string
  identifierHash?: string
  name?: string
  email?: string
}

export interface ChannelState {
  available: boolean
  bound: boolean
  optIn: boolean
  handle?: string
  bot?: string
}

export interface Preferences {
  enabled: boolean
  channels: { discord: ChannelState; telegram: ChannelState; email: ChannelState }
  discordOAuthReady?: boolean
  events: { event: string; enabled: boolean }[]
}

export interface BindStart {
  code: string
  expiresAt: string
  bot: string
  deepLink: string
}

export interface CustomerContext {
  found: boolean
  verified?: boolean
  user?: { id: number; username: string; email: string; role: string; status: number; language: string; createdAt: string }
  balance?: number
  balanceTier?: string
  totalGranted?: number
  totalSpent?: number
  activeKeys?: number
  requests7d?: number
  spend7d?: number
  telegram?: boolean
  discord?: boolean
  orders?: {
    orderNo: string
    purpose: string
    provider: string
    status: string
    amountUsd: number
    creditUsd: number
    paidAt?: string
    createdAt: string
  }[]
}

export const supportApi = {
  getSettings: () => get<SupportSettingsView>('/admin/support/settings'),
  putSettings: (s: Partial<SupportSettings>) => put<SupportSettingsView>('/admin/support/settings', s),
  registerTelegram: () => post<{ username: string; webhookUrl: string }>('/admin/support/telegram/register'),
  sendTest: () => post<{ attempts: TestAttempt[] }>('/admin/support/test'),
  notifications: (params: { pageNum?: number; pageSize?: number }) =>
    get<{ list: NotificationLogRow[]; total: number }>('/admin/support/notifications', { params }),

  widget: () => get<WidgetConfig>('/support/widget', { skipErrorToast: true }),
  preferences: () => get<Preferences>('/support/preferences'),
  savePreferences: (events: Record<string, boolean>) => put<Preferences>('/support/preferences', { events }),
  bindStart: (channel: 'telegram' | 'discord') => post<BindStart>('/support/bind/start', { channel }),
  bindDiscordOAuth: () => post<Preferences>('/support/bind/discord-oauth'),
  unbind: (channel: 'telegram' | 'discord') => del<Preferences>(`/support/bindings/${channel}`),

  /** Public, key-gated (Chatwoot Dashboard App). Never toasts. */
  context: (params: { key: string; identifier?: string; email?: string }) =>
    get<CustomerContext>('/support/context', { params, skipErrorToast: true }),
}
