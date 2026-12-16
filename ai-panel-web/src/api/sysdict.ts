import { get, post, put, del } from './request'

export interface DictType {
  id: number
  typeCode: string
  name: string
  remark?: string
  enabled: boolean
}

export interface DictItem {
  id: number
  typeCode: string
  itemCode: string
  label: string
  value?: string
  sort: number
  enabled: boolean
  remark?: string
}

export interface UpstreamCap {
  id: number
  providerCode: string
  modelId: string
  maxInputTokens: number
  maxOutputTokens: number
  mode?: string
  features?: string[]
  allowedParams?: string[]
  source: string
  enabled: boolean
}

export const sysdictApi = {
  listTypes: () => get<DictType[]>('/admin/dict/types'),
  createType: (data: Partial<DictType>) => post('/admin/dict/types', data),
  updateType: (id: number, data: Partial<DictType>) => put(`/admin/dict/types/${id}`, data),
  deleteType: (id: number) => del(`/admin/dict/types/${id}`),

  listItems: (typeCode?: string) =>
    get<DictItem[]>('/admin/dict/items', { params: typeCode ? { typeCode } : undefined }),
  createItem: (data: Partial<DictItem>) => post('/admin/dict/items', data),
  updateItem: (id: number, data: Partial<DictItem>) => put(`/admin/dict/items/${id}`, data),
  deleteItem: (id: number) => del(`/admin/dict/items/${id}`),

  listCaps: (params: { provider?: string; model?: string; source?: string; page?: number; pageSize?: number }) =>
    get<{ total: number; page: number; pageSize: number; items: UpstreamCap[] }>('/admin/upstream-caps', { params }),
  lookupCap: (provider: string, model: string) =>
    get<{
      found: boolean
      providerCode: string
      modelId: string
      maxInputTokens: number
      maxOutputTokens: number
      features: string[]
      allowedParams: string[]
      recommendedClientMaxOut: number
    }>('/admin/upstream-caps/lookup', { params: { provider, model } }),
  updateCap: (id: number, data: Partial<UpstreamCap> & { features?: string[]; allowedParams?: string[] }) =>
    put(`/admin/upstream-caps/${id}`, data),
  deleteCap: (id: number) => del(`/admin/upstream-caps/${id}`),
  resyncCaps: () => post<{ count: number; sourceRef: string }>('/admin/upstream-caps/resync'),
}
