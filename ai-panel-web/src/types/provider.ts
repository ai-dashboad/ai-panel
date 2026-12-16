export interface Provider {
  id: number
  name: string
  type: string
  baseUrl: string
  enabled: boolean
  priority: number
  timeoutSeconds: number
  retryCount: number
  description: string
  createdAt: string
  updatedAt: string
  keyCount: number
  activeKeyCount: number
  models: string[]
  /** up | down | unknown — set by the circuit breaker and the active health probe */
  healthStatus?: ProviderHealth
  healthCheckedAt?: string | null
  /** error class only (never a secret), e.g. network | timeout | server_error */
  healthError?: string
  /** opt-in active probing (GET /models) */
  healthProbe?: boolean
  /** set while the provider circuit breaker is open */
  circuitOpenUntil?: string | null
}

export type ProviderHealth = 'up' | 'down' | 'unknown'

/** Live pool state of a key (server computed). */
export type KeyState = 'ready' | 'cooldown' | 'invalid' | 'quota_exhausted' | 'rate_limited' | 'disabled'

export interface ProviderApiKey {
  id: number
  providerId: number
  providerName: string
  providerType: string
  keyName: string
  keyPrefix: string
  /** Optional per-key endpoint; empty uses the provider Base URL */
  baseUrl?: string
  enabled: boolean
  weight: number
  rateLimitPerMinute: number | null
  dailyQuota: number | null
  usedQuotaToday: number
  totalRequests: number
  totalTokens: number
  lastUsedAt: string | null
  lastErrorAt: string | null
  /** error class of the last failure: rate_limited | server_error | timeout | network | auth */
  lastErrorClass: string
  consecutiveFailures: number
  /** active | invalid */
  status: string
  priority: number
  state: KeyState
  cooldownUntil: string | null
  /** 0..1 over the last `recentSamples` outcomes, null without data */
  successRate: number | null
  recentSamples: number
  rpmUsed: number
  lastCheckedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface KeyTestResult {
  ok: boolean
  inconclusive: boolean
  httpStatus: number
  errorClass: string
  latencyMs: number
  key: ProviderApiKey
}

export interface CreateProviderRequest {
  name: string
  type: string
  baseUrl?: string
  apiKey?: string
  protocol?: string
  enabled?: boolean
  priority?: number
  timeoutSeconds?: number
  retryCount?: number
  description?: string
  healthProbe?: boolean
}

export interface CreateProviderApiKeyRequest {
  providerId: number
  keyName: string
  apiKey: string
  baseUrl?: string
  enabled?: boolean
  weight?: number
  priority?: number
  rateLimitPerMinute?: number
  dailyQuota?: number
}

export interface ProviderStatus {
  [providerType: string]: {
    keys: Array<{
      id: number
      name: string
      weight: number
      status: string
      dailyQuota: number | null
      usedQuotaToday: number
      consecutiveFailures: number
    }>
    totalKeys: number
    activeKeys: number
  }
}
