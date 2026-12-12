export interface CallbackFragment {
  token?: string
  expiresAt?: string
  redirect?: string
  mfaToken?: string
}

export function parseCallbackFragment(hash: string): CallbackFragment {
  const p = new URLSearchParams(hash.startsWith('#') ? hash.slice(1) : hash)
  const pick = (k: string) => p.get(k) || undefined
  return { token: pick('token'), expiresAt: pick('expiresAt'), redirect: pick('redirect'), mfaToken: pick('mfaToken') }
}
