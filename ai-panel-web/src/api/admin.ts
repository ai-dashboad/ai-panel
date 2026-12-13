import { get, post, put } from './request'

export interface AdminUser {
  id: number
  username: string
  email: string
  displayName?: string
  role: string
  status: number
  balance: number
  totalGranted: number
  totalSpent: number
  /** Employee charge multiplier; displayed costs include this rate. */
  billingRate?: number
  createdAt?: string
}

export interface PoolInfo {
  totalBudget: number
  allocated: number
  consumed: number
  remaining: number
  unspentOnEmployees: number
  currency: string
  updatedAt?: string
}

export interface ProviderPoolRow {
  id: number
  providerCode: string
  providerName: string
  enabled: boolean
  healthStatus: number
  keyCount: number
  activeKeys: number
  dailyQuota: number
  usedQuotaToday: number
  remainingQuotaToday: number
}

export interface AlertConfig {
  id?: number
  enabled: boolean
  webhookUrl: string
  providerThreshold: number
  poolThreshold: number
  employeeThreshold: number
  notifyAdminsOnly: boolean
  lastCheckedAt?: string
  lastAlertAt?: string
}

export const adminApi = {
  listUsers: () => get<AdminUser[]>('/admin/users'),
  createUser: (data: {
    username: string
    email: string
    password: string
    displayName?: string
    role?: string
    initialQuota?: number
    billingRate?: number
  }) => post('/admin/users', data),
  setRole: (id: number, role: string) => put(`/admin/users/${id}/role`, { role }),
  /** One-time temporary password (shown once); optionally also turns 2FA off. */
  resetPassword: (id: number, data: { resetMfa?: boolean }) =>
    post<{ password: string; mustChange: boolean; mfaReset: boolean; username: string }>(
      `/admin/users/${id}/reset-password`,
      data,
    ),
  setStatus: (id: number, status: number) => put(`/admin/users/${id}/status`, { status }),
  setBillingRate: (id: number, billingRate: number) =>
    put(`/admin/users/${id}/billing-rate`, { billingRate }),
  allocate: (data: { userId: number; amount: number; note?: string }) =>
    post('/admin/quota/allocate', data),
  ledger: (limit = 50) => get('/admin/quota/ledger', { params: { limit } }),
  pool: () => get<PoolInfo>('/admin/pool'),
  poolTopup: (amount: number, note?: string) => post<PoolInfo>('/admin/pool/topup', { amount, note }),
  poolProviders: () => get<ProviderPoolRow[]>('/admin/pool/providers'),
  billingRecords: (params?: { userId?: number; page?: number; size?: number }) =>
    get('/admin/billing/records', { params }),
  billingSummary: (userId?: number) => get('/admin/billing/summary', { params: { userId } }),
  getAlerts: () => get<AlertConfig>('/admin/alerts'),
  putAlerts: (data: Partial<AlertConfig>) => put<AlertConfig>('/admin/alerts', data),
  checkAlerts: () => post('/admin/alerts/check'),
  alertEvents: () => get('/admin/alerts/events'),
}
