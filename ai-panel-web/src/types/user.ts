export interface UserInfo {
  id: number
  username: string
  email: string
  displayName?: string
  role?: 'admin' | 'employee' | string
  avatarUrl?: string
  timezone?: string
  language?: string
  status: number
  balance?: number
  totalGranted?: number
  totalSpent?: number
  planType?: string
  planExpiresAt?: string
  createdAt: string
  lastLoginAt?: string
  /** An administrator issued a temporary password; the console asks for a new one. */
  mustChangePassword?: boolean
}

export interface LoginRequest {
  usernameOrEmail: string
  password: string
}

export interface RegisterRequest {
  username: string
  email: string
  password: string
  inviteCode?: string
}

export interface LoginResponse {
  token?: string
  accessToken?: string
  refreshToken?: string
  tokenType?: string
  expiresIn?: number
  expiresAt?: string
  user: UserInfo
}

export interface UserPlan {
  planType: 'FREE' | 'BASIC' | 'PRO' | 'ENTERPRISE'
  monthlyQuota: number
  usedQuota: number
  rateLimitPerMinute: number
  rateLimitPerDay: number
  maxApiKeys: number
  startDate: string
  endDate: string
}
