import { get, post, put, del } from './request'
import type { CatalogModel, ModelGroup, ModelMetrics } from '@/types/model'

export const modelApi = {
  list: (params?: { provider?: string; type?: string; keyword?: string; group?: string }) =>
    get<CatalogModel[]>('/models', { params }),

  getById: (modelId: string) => get<CatalogModel>(`/models/${encodeURIComponent(modelId)}`),

  create: (data: Partial<CatalogModel> & { id: string; displayName: string; provider: string }) =>
    post<CatalogModel>('/models', data),

  update: (modelId: string, data: Partial<CatalogModel>) =>
    put<CatalogModel>(`/models/${encodeURIComponent(modelId)}`, data),

  remove: (modelId: string) => del(`/models/${encodeURIComponent(modelId)}`),

  applyUpstreamCap: (modelId: string, data: { providerCode?: string; upstreamModel: string }) =>
    post<{
      modelId: string
      previousMaxOutputTokens: number
      maxOutputTokens: number
      upstreamMaxOut: number
      providerCode: string
      upstreamModel: string
    }>(`/models/${encodeURIComponent(modelId)}/apply-upstream-cap`, data),

  listGroups: (enabledOnly = true) =>
    get<ModelGroup[]>('/model-groups', { params: { enabledOnly } }),

  getGroup: (code: string) => get<ModelGroup>(`/model-groups/${encodeURIComponent(code)}`),

  saveGroup: (data: Partial<ModelGroup> & { code: string; name: string }) =>
    post<ModelGroup>('/model-groups', data),

  updateGroup: (code: string, data: Partial<ModelGroup>) =>
    put<ModelGroup>(`/model-groups/${encodeURIComponent(code)}`, data),

  deleteGroup: (code: string) => del(`/model-groups/${encodeURIComponent(code)}`),

  healthMetrics: (hours = 24, sparkline = 24) =>
    get<Record<string, ModelMetrics>>('/stats/models/health', {
      params: { hours, sparkline },
      skipErrorToast: true,
    }),

  refreshCache: () => post<string>('/models/cache/refresh'),
}
