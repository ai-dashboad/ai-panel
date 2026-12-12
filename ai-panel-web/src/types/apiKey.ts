/** Limits that actually apply to a key (override or gateway default). 0 = unlimited. */
export interface EffectiveLimits {
  rpm: number
  tpm: number
  maxConcurrency: number
  rpmIsDefault: boolean
  tpmIsDefault: boolean
  concIsDefault: boolean
}

/** Live consumption on the gateway process serving the request (rolling 60 s). */
export interface KeyUsage {
  rpmUsed: number
  tpmUsed: number
  inFlight: number
}

export interface ApiKey {
  id: string
  keyPrefix: string
  name: string
  description?: string
  status: number
  allowedModels?: string[]
  rateLimitPerMinute?: number | null
  tokenLimitPerMinute?: number | null
  maxConcurrency?: number | null
  effectiveLimits?: EffectiveLimits
  usage?: KeyUsage
  expiresAt?: string
  lastUsedAt?: string
  createdAt: string
}

export interface CreateApiKeyRequest {
  name: string
  description?: string
  allowedModels?: string[]
  /** Overrides; null/omitted = gateway default. */
  rateLimitPerMinute?: number | null
  tokenLimitPerMinute?: number | null
  maxConcurrency?: number | null
  expiresAt?: string
}

export interface CreateApiKeyResponse {
  id: string
  keyPrefix: string
  fullKey: string  // Full key, only shown once
  name: string
  description?: string
  status: number
  allowedModels?: string[]
  rateLimitPerMinute?: number
  expiresAt?: string
  lastUsedAt?: string
  createdAt: string
}
