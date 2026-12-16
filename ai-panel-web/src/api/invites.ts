import { get, post, del } from './request'

export interface InviteCode {
  id: number
  code: string
  note: string
  maxUses: number
  usedCount: number
  expiresAt: string | null
  createdBy: number
  createdAt: string
}

export const invitesApi = {
  list: () => get<InviteCode[]>('/admin/invites'),
  create: (data: { code?: string; note?: string; maxUses?: number; expiresInHours?: number }) =>
    post<InviteCode>('/admin/invites', data),
  remove: (id: number) => del(`/admin/invites/${id}`),
}
