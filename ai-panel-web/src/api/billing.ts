import { get } from './request'

export interface BillingMe {
  balance: number
  /** Funds reserved by in-flight requests (prepaid holds). */
  held?: number
  /** balance - held: what a new request can actually use. */
  availableBalance?: number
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

export interface UsageDaily {
  days: number
  scope: 'all' | 'me'
  /** One label per rolling 24h window (YYYY-MM-DD of the window end). */
  labels: string[]
  requests: number[]
  errors: number[]
  tokens: number[]
  cost: number[]
  modelDistribution: Array<{ name: string; value: number }>
  totals: {
    requests: number
    errors: number
    tokens: number
    /** What customers were charged (after group multiplier × billing rate). */
    cost: number
    /** Raw upstream / model-catalog cost before markup. */
    costBasis?: number
    /** cost − costBasis (organisation scope). */
    margin?: number
    successRate: number
    /** Non-admin users (organisation scope). */
    customers?: number
    /** Distinct payers with billing rows in the window (organisation scope). */
    activeUsers?: number
  }
}

export const billingApi = {
  /** Dashboard series. Admins may pass scope='all' for the whole organisation. */
  daily: (params?: { days?: number; scope?: 'all' | 'me' }) =>
    get<UsageDaily>('/billing/usage/daily', { params }),
  me: (params?: { startDate?: string; endDate?: string }) =>
    get<BillingMe>('/billing/me', { params }),
  balance: () =>
    get<{ balance: number; held?: number; availableBalance?: number; totalGranted: number; totalSpent: number; currency: string }>('/billing/balance'),
  records: (params?: { page?: number; size?: number; userId?: number }) =>
    get<{ pageNum: number; pageSize: number; total: number; list: BillingRecord[] }>('/billing/records', { params }),
  summary: (params?: { startDate?: string; endDate?: string; userId?: number }) =>
    get('/billing/usage/summary', { params }),
}
