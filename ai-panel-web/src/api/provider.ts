import { get, post, put, del } from './request'
import type {
  Provider,
  ProviderApiKey,
  KeyTestResult,
  CreateProviderRequest,
  CreateProviderApiKeyRequest,
  ProviderStatus
} from '@/types/provider'

export interface ProviderPreset {
  code: string
  name: string
  baseUrl: string
  protocol: string
  defaultModels: string[]
  getKeyUrl?: string
  docsUrl?: string
}

export const providerApi = {
  // Provider configuration
  listProviders: () => get<Provider[]>('/providers'),

  listPresets: () => get<ProviderPreset[]>('/providers/presets'),

  discoverModels: (code: string, apiKey?: string) =>
    post<{ provider: string; source: string; models: string[]; count?: number }>(
      `/providers/${encodeURIComponent(code)}/discover-models`,
      apiKey ? { apiKey } : {},
    ),

  getProvider: (id: number) => get<Provider>(`/providers/${id}`),

  createProvider: (data: CreateProviderRequest) => post<Provider>('/providers', data),

  updateProvider: (id: number, data: CreateProviderRequest) => put<Provider>(`/providers/${id}`, data),

  deleteProvider: (id: number) => del(`/providers/${id}`),

  // API Keys
  listApiKeys: (providerId?: number) => {
    const params = providerId ? { providerId } : {}
    return get<ProviderApiKey[]>('/providers/keys', { params })
  },

  getApiKey: (id: number) => get<ProviderApiKey>(`/providers/keys/${id}`),

  createApiKey: (data: CreateProviderApiKeyRequest) => post<ProviderApiKey>('/providers/keys', data),

  updateApiKey: (id: number, data: Partial<CreateProviderApiKeyRequest>) =>
    put<ProviderApiKey>(`/providers/keys/${id}`, data),

  deleteApiKey: (id: number) => del(`/providers/keys/${id}`),

  resetApiKeyStatus: (id: number) => post(`/providers/keys/${id}/reset`),

  /** Cheap non-billing probe (GET /models) with the stored key; applies the result to the pool state. */
  testApiKey: (providerId: number, keyId: number) =>
    post<KeyTestResult>(`/admin/providers/${providerId}/keys/${keyId}/test`),

  // Status and operations
  getProvidersStatus: () => get<ProviderStatus>('/providers/status'),

  reloadKeyPool: () => post('/providers/reload'),

  // Validate provider API key
  validateKey: (data: { type: string; apiKey: string }) =>
    post<{ valid: boolean; balance?: string; message?: string }>('/providers/validate-key', data),

  // Quick setup - configure provider with just API key
  quickSetup: (data: { type: string; apiKey: string }) =>
    post<Provider>('/providers/quick-setup', data),

  // Batch setup multiple providers
  batchSetup: (providers: Array<{ type: string; apiKey: string }>) =>
    post<Provider[]>('/providers/batch-setup', { providers }),
}
