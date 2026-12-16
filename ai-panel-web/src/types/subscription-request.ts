export type SubscriptionService = 'claude' | 'chatgpt' | 'other' | 'any'
export type SubscriptionRequestStatus = 'pending' | 'approved' | 'rejected' | 'cancelled'

export interface SubscriptionPlan {
  id: number
  code: string
  name: string
  service: string
  creditUsd: number
  description: string
  enabled: boolean
  createdAt: string
  updatedAt: string
}

export interface SubscriptionRequest {
  id: number
  userId: number
  username: string | null
  email: string
  service: SubscriptionService
  planCode: string
  note: string | null
  status: SubscriptionRequestStatus
  adminNote: string | null
  reviewedBy: number | null
  reviewedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface CreateSubscriptionRequest {
  email: string
  service: SubscriptionService
  planCode: string
  note?: string
}

export interface ReviewSubscriptionRequest {
  status: 'approved' | 'rejected'
  adminNote?: string
}

export interface WhoAmI {
  userId: number
  username: string | null
  isAdmin: boolean
}

export interface CreateSubscriptionPlan {
  code: string
  name: string
  service?: string
  creditUsd: number
  description?: string
  enabled?: boolean
}

export type UpdateSubscriptionPlan = Partial<Omit<CreateSubscriptionPlan, 'code'>> & {
  creditUsd?: number
}
