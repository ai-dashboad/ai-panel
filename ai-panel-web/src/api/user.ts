import type { AxiosRequestConfig } from 'axios'
import { get, post, put } from './request'
import type { LoginRequest, RegisterRequest, UserInfo, LoginResponse } from '@/types/user'

export const userApi = {
  login: (data: LoginRequest) => post<LoginResponse>('/auth/login', data),

  register: (data: RegisterRequest) => post<UserInfo>('/auth/register', data),

  logout: () => post('/auth/logout'),

  getUserInfo: () => get<UserInfo>('/users/me'),

  updateUserInfo: (data: Partial<UserInfo>, config?: AxiosRequestConfig) =>
    put<UserInfo>('/users/me', data, config),

  changePassword: (data: { oldPassword: string; newPassword: string }) =>
    post<{ ok?: boolean; token?: string; expiresAt?: string; user?: UserInfo }>('/users/me/password', data),

  getPlan: () => get<{ planType: string; quota: number; used: number }>('/users/me/plan'),
}
