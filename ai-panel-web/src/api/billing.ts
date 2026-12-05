import { get } from './request'

export interface BillingMe {
  balance: number
  totalGranted: number
  totalSpent: number
  currency: string
  billingRate?: number
  summary: {
    totalRequests: number
    totalInputTokens: number
    totalOutputTokens: number
    totalTokens: number
    totalCost: number
  }
  pool?: {
    totalBudget: number
    allocated: number
    consumed: number
    remaining: number
  }
}

export interface BillingRecord {
  id: number
  userId: number
  apiKeyId?: string
  modelId: string
  providerCode?: string
  inputTokens: number
  outputTokens: number
  cost: number
  costBasis?: number
  billingRate?: number
  requestId?: string
  createdAt: string
}

export const billingApi = {
  me: (params?: { startDate?: string; endDate?: string }) =>
    get<BillingMe>('/billing/me', { params }),
  balance: () => get<{ balance: number; totalGranted: number; totalSpent: number; currency: string }>('/billing/balance'),
  records: (params?: { page?: number; size?: number; userId?: number }) =>
    get<{ pageNum: number; pageSize: number; total: number; list: BillingRecord[] }>('/billing/records', { params }),
  summary: (params?: { startDate?: string; endDate?: string; userId?: number }) =>
    get('/billing/usage/summary', { params }),
}
