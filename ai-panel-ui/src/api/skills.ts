import { get, post, put, del } from './request'

export interface Skill {
  id: number
  name: string
  content: string
  tags?: string[]
  enabled: boolean
  createdAt?: string
  updatedAt?: string
}

export type SkillPayload = Partial<Omit<Skill, 'id' | 'createdAt' | 'updatedAt'>>

export const skillsApi = {
  list: () => get<Skill[]>('/skills'),
  get: (id: number) => get<Skill>(`/skills/${id}`),
  create: (data: SkillPayload) => post<Skill>('/skills', data),
  update: (id: number, data: SkillPayload) => put<Skill>(`/skills/${id}`, data),
  remove: (id: number) => del(`/skills/${id}`),
  toggle: (id: number) => post<Skill>(`/skills/${id}/toggle`),
}
