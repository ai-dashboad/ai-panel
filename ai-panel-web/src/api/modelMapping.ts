import { get, post, put, del } from './request'
import type { ModelMapping, ModelMappingInput } from '@/types/modelMapping'

export const modelMappingApi = {
  list: () => get<ModelMapping[]>('/admin/model-mappings'),
  create: (data: ModelMappingInput) => post<ModelMapping>('/admin/model-mappings', data),
  update: (id: number, data: Partial<ModelMappingInput>) => put<ModelMapping>(`/admin/model-mappings/${id}`, data),
  remove: (id: number) => del(`/admin/model-mappings/${id}`),
}
