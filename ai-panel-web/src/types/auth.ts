import type { LoginResponse } from './user'

/** Contract: docs/AUTH_API.md */

export interface AuthOAuthProvider {
  id: string
  name: string
}

export interface AuthConfig {
  registration?: boolean
  /** open | invite | closed */
  registrationMode?: string
  inviteRequired?: boolean
  passwordReset?: boolean
  passkey?: boolean
  qr?: boolean
  totp?: boolean
  oauth?: AuthOAuthProvider[]
  captcha?: { provider: string; siteKey: string } | null
}

export type LoginResult = LoginResponse

export type MfaMethod = 'totp' | 'recovery' | string

export interface MfaChallenge {
  mfaRequired: true
  mfaToken: string
  methods?: MfaMethod[]
}

export type LoginData = LoginResult | MfaChallenge

export interface PasswordLoginRequest {
  usernameOrEmail: string
  password: string
  captchaToken?: string
}

export interface MfaVerifyRequest {
  mfaToken: string
  code?: string
  recoveryCode?: string
}

/** What `userStore.login` resolves to. */
export type LoginOutcome =
  | { mfaRequired: false; result: LoginResult }
  | { mfaRequired: true; mfaToken: string; methods: MfaMethod[] }

export interface PasskeyBeginResponse {
  sessionId: string
  /** WebAuthn options JSON (server format; may be wrapped as `{publicKey}`). */
  options: unknown
}

export type QrState = 'pending' | 'scanned' | 'approved' | 'denied' | 'expired'

export interface QrDevice {
  browser?: string
  os?: string
  ip?: string
  createdAt?: string
}

export interface QrCreateResponse {
  code: string
  pollToken: string
  qrUrl: string
  expiresAt: string
}

export type QrStatusResponse =
  | { state: 'pending' | 'scanned' | 'denied' | 'expired'; device?: QrDevice }
  | ({ state: 'approved'; device?: QrDevice } & Partial<LoginResult>)

export interface SecurityPasskey {
  id: string | number
  name: string
  createdAt?: string
  lastUsedAt?: string | null
}

export interface SecurityOAuthLink {
  provider: string
  displayName?: string
  linkedAt?: string
}

export interface SecurityOverview {
  hasPassword: boolean
  totpEnabled: boolean
  recoveryCodesRemaining: number
  passkeys: SecurityPasskey[]
  oauth: SecurityOAuthLink[]
}

export interface SecurityEvent {
  at: string
  method: string
  ip?: string
  userAgent?: string
  newDevice?: boolean
  success?: boolean
}

export interface TotpSetupResponse {
  secret: string
  otpauthUrl: string
}

export interface RecoveryCodesResponse {
  recoveryCodes: string[]
}
