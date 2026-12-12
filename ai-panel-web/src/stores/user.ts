import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { LoginRequest, RegisterRequest, UserInfo } from '@/types/user'
import { userApi } from '@/api/user'
import { changeAppLanguage } from '@/i18n/config'
import { detectBrowserLanguage, normalizeLanguage } from '@/i18n/languages'

export type UiTheme = 'dark' | 'light' | 'system'

interface UserState {
  token: string
  userInfo: UserInfo | null
  /** Active UI language (normalized). */
  language: string
  /** True once user picked a language in Settings (or synced from profile). */
  languageExplicit: boolean
  theme: UiTheme
  isLoggedIn: () => boolean
  isAdmin: () => boolean
  login: (data: LoginRequest) => Promise<unknown>
  register: (data: RegisterRequest) => Promise<unknown>
  logout: () => void
  fetchUserInfo: () => Promise<void>
  setLanguage: (lang: string, explicit?: boolean) => void
  setTheme: (theme: UiTheme) => void
}

function applyUserLanguage(user: UserInfo | null | undefined, explicitFallback: boolean) {
  if (user?.language) {
    const lng = normalizeLanguage(user.language)
    void changeAppLanguage(lng)
    return { language: lng, languageExplicit: true as const }
  }
  if (explicitFallback) return {}
  const lng = detectBrowserLanguage()
  void changeAppLanguage(lng)
  return { language: lng, languageExplicit: false as const }
}

export const useUserStore = create<UserState>()(
  persist(
    (set, get) => ({
      token: '',
      userInfo: null,
      language: detectBrowserLanguage(),
      languageExplicit: false,
      theme: 'dark',
      isLoggedIn: () => !!get().token,
      isAdmin: () => get().userInfo?.role === 'admin',
      login: async (data) => {
        const res = await userApi.login(data)
        const user = res.data.user
        const langPatch = applyUserLanguage(user, get().languageExplicit)
        set({
          token: res.data.token || res.data.accessToken || '',
          userInfo: user,
          ...langPatch,
        })
        return res
      },
      register: async (data) => userApi.register(data),
      logout: () => set({ token: '', userInfo: null }),
      fetchUserInfo: async () => {
        if (!get().token) return
        const res = await userApi.getUserInfo()
        const user = res.data
        const langPatch = applyUserLanguage(user, get().languageExplicit)
        set({ userInfo: user, ...langPatch })
      },
      setLanguage: (lang, explicit = true) => {
        const next = normalizeLanguage(lang)
        void changeAppLanguage(next)
        set((s) => ({
          language: next,
          languageExplicit: explicit,
          // Keep profile in sync so AppShell does not revert to a stale server value.
          userInfo: explicit && s.userInfo ? { ...s.userInfo, language: next } : s.userInfo,
        }))
      },
      setTheme: (theme) => set({ theme }),
    }),
    {
      name: 'ai-panel-user',
      partialize: (s) => ({
        token: s.token,
        language: s.language,
        languageExplicit: s.languageExplicit,
        theme: s.theme,
        userInfo: s.userInfo,
      }),
    },
  ),
)
