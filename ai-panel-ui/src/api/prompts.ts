import { get, post, put, del } from './request'

export interface Prompt {
  id: number
  name: string
  body: string
  variables?: string[]
  toolScope?: string
  enabled: boolean
  createdAt?: string
  updatedAt?: string
}

export type PromptPayload = Partial<Omit<Prompt, 'id' | 'createdAt' | 'updatedAt'>>

export const promptsApi = {
  list: () => get<Prompt[]>('/prompts'),
  get: (id: number) => get<Prompt>(`/prompts/${id}`),
  create: (data: PromptPayload) => post<Prompt>('/prompts', data),
  update: (id: number, data: PromptPayload) => put<Prompt>(`/prompts/${id}`, data),
  remove: (id: number) => del(`/prompts/${id}`),
  toggle: (id: number) => post<Prompt>(`/prompts/${id}/toggle`),
}
