import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { LoginRequest, RegisterRequest, UserInfo } from '@/types/user'
import { userApi } from '@/api/user'

export type UiTheme = 'dark' | 'light' | 'system'

interface UserState {
  token: string
  userInfo: UserInfo | null
  language: string
  theme: UiTheme
  isLoggedIn: () => boolean
  isAdmin: () => boolean
  login: (data: LoginRequest) => Promise<unknown>
  register: (data: RegisterRequest) => Promise<unknown>
  logout: () => void
  fetchUserInfo: () => Promise<void>
  setLanguage: (lang: string) => void
  setTheme: (theme: UiTheme) => void
}

export const useUserStore = create<UserState>()(
  persist(
    (set, get) => ({
      token: '',
      userInfo: null,
      language: 'en',
      theme: 'dark',
      isLoggedIn: () => !!get().token,
      isAdmin: () => get().userInfo?.role === 'admin',
      login: async (data) => {
        const res = await userApi.login(data)
        set({
          token: res.data.token || res.data.accessToken || '',
          userInfo: res.data.user,
        })
        return res
      },
      register: async (data) => userApi.register(data),
      logout: () => set({ token: '', userInfo: null }),
      fetchUserInfo: async () => {
        if (!get().token) return
        const res = await userApi.getUserInfo()
        set({ userInfo: res.data })
      },
      setLanguage: (lang) => set({ language: lang }),
      setTheme: (theme) => set({ theme }),
    }),
    {
      name: 'ai-panel-user',
      partialize: (s) => ({
        token: s.token,
        language: s.language,
        theme: s.theme,
        userInfo: s.userInfo,
      }),
    },
  ),
)
