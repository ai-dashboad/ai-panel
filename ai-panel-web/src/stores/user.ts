import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { LoginRequest, RegisterRequest, UserInfo } from '@/types/user'
import { userApi } from '@/api/user'
import { authApi } from '@/api/auth'
import type { LoginOutcome, LoginResult, MfaChallenge, MfaVerifyRequest } from '@/types/auth'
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
  /**
   * Password login. Resolves `{ mfaRequired: true, mfaToken }` (no session yet) when the account has 2FA,
   * otherwise stores the session and resolves `{ mfaRequired: false, result }`. Callers that only await it
   * (e.g. the demo button) keep working; they just need to handle `mfaRequired`.
   */
  login: (data: LoginRequest & { captchaToken?: string }) => Promise<LoginOutcome>
  /** Second step after `login` returned `mfaRequired`. */
  verifyMfa: (data: MfaVerifyRequest) => Promise<LoginResult>
  /** Persist a successful login (password, MFA, passkey, QR). */
  completeLogin: (result: LoginResult) => LoginResult
  /** OAuth callback: only a token is known; the profile is fetched afterwards. */
  setSessionToken: (token: string) => Promise<void>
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
        const res = await authApi.login(data)
        const body = res.data as LoginResult | MfaChallenge
        if ('mfaRequired' in body && body.mfaRequired) {
          return {
            mfaRequired: true,
            mfaToken: body.mfaToken,
            methods: body.methods?.length ? body.methods : ['totp', 'recovery'],
          }
        }
        return { mfaRequired: false, result: get().completeLogin(body as LoginResult) }
      },
      verifyMfa: async (data) => {
        const res = await authApi.mfaVerify(data)
        return get().completeLogin(res.data)
      },
      completeLogin: (result) => {
        const user = result.user
        const langPatch = applyUserLanguage(user, get().languageExplicit)
        set({
          token: result.token || result.accessToken || '',
          userInfo: user ?? null,
          ...langPatch,
        })
        return result
      },
      setSessionToken: async (token) => {
        set({ token })
        try {
          const res = await userApi.getUserInfo()
          set({ userInfo: res.data, ...applyUserLanguage(res.data, get().languageExplicit) })
        } catch (e) {
          set({ token: '', userInfo: null })
          throw e
        }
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
