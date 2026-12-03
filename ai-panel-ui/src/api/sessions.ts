import { get, post, del } from './request'

export interface SessionSummary {
  id: number
  title: string
  source: string
  modelId?: string
  turnCount: number
  createdAt?: string
  updatedAt?: string
}

export interface SessionTurn {
  id: number
  role: string
  content: string
  tools?: unknown
  seq: number
  createdAt?: string
}

export interface SessionDetail extends SessionSummary {
  meta?: unknown
  turns: SessionTurn[]
}

export const sessionsApi = {
  list: () => get<SessionSummary[]>('/sessions'),
  get: (id: number) => get<SessionDetail>(`/sessions/${id}`),
  create: (data: { title: string; modelId?: string; source?: string; turns?: Partial<SessionTurn>[] }) =>
    post<SessionDetail>('/sessions', data),
  importJSON: (payload: unknown) => post<SessionDetail>('/sessions/import', payload),
  fromLogs: (limit = 20) => post<SessionDetail>('/sessions/from-logs', { limit }),
  remove: (id: number) => del(`/sessions/${id}`),
}
