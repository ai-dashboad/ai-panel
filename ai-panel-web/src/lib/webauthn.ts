/**
 * WebAuthn helpers: the server speaks JSON (base64url strings), the browser API wants ArrayBuffers.
 * Pure functions (no DOM access except where noted) so they can be unit tested in Node.
 */

// ---- base64url <-> ArrayBuffer -------------------------------------------------------------

export function base64urlToBuffer(value: string): ArrayBuffer {
  const b64 = value.replace(/-/g, '+').replace(/_/g, '/')
  const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4)
  const bin = atob(padded)
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
  return bytes.buffer
}

export function bufferToBase64url(buf: ArrayBuffer | ArrayBufferView): string {
  const bytes =
    buf instanceof ArrayBuffer
      ? new Uint8Array(buf)
      : new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength)
  let bin = ''
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

// ---- server JSON -> browser options --------------------------------------------------------

interface CredentialDescriptorJSON {
  id: string
  type?: string
  transports?: string[]
}

interface CreationOptionsJSON {
  rp: unknown
  user: { id: string; name: string; displayName: string }
  challenge: string
  pubKeyCredParams: unknown[]
  timeout?: number
  excludeCredentials?: CredentialDescriptorJSON[]
  authenticatorSelection?: unknown
  attestation?: string
  extensions?: unknown
}

interface RequestOptionsJSON {
  challenge: string
  timeout?: number
  rpId?: string
  allowCredentials?: CredentialDescriptorJSON[]
  userVerification?: string
  extensions?: unknown
}

/** go-webauthn returns `{publicKey: {...}}`; the contract just says "options JSON". Accept both. */
function unwrapPublicKey<T>(options: unknown): T {
  if (!options || typeof options !== 'object') throw new Error('Invalid WebAuthn options')
  const o = options as { publicKey?: unknown }
  return (o.publicKey && typeof o.publicKey === 'object' ? o.publicKey : options) as T
}

function descriptors(list: CredentialDescriptorJSON[] | undefined) {
  return list?.map((c) => ({ ...c, type: c.type || 'public-key', id: base64urlToBuffer(c.id) }))
}

export function parseRequestOptions(options: unknown): PublicKeyCredentialRequestOptions {
  const pk = unwrapPublicKey<RequestOptionsJSON>(options)
  return {
    ...pk,
    challenge: base64urlToBuffer(pk.challenge),
    allowCredentials: descriptors(pk.allowCredentials),
  } as PublicKeyCredentialRequestOptions
}

export function parseCreationOptions(options: unknown): PublicKeyCredentialCreationOptions {
  const pk = unwrapPublicKey<CreationOptionsJSON>(options)
  return {
    ...pk,
    challenge: base64urlToBuffer(pk.challenge),
    user: { ...pk.user, id: base64urlToBuffer(pk.user.id) },
    excludeCredentials: descriptors(pk.excludeCredentials),
  } as PublicKeyCredentialCreationOptions
}

// ---- browser credential -> server JSON -----------------------------------------------------

export interface AssertionJSON {
  id: string
  rawId: string
  type: string
  authenticatorAttachment?: string
  clientExtensionResults: unknown
  response: {
    authenticatorData: string
    clientDataJSON: string
    signature: string
    userHandle?: string
  }
}

export interface AttestationJSON {
  id: string
  rawId: string
  type: string
  authenticatorAttachment?: string
  clientExtensionResults: unknown
  response: {
    attestationObject: string
    clientDataJSON: string
    transports?: string[]
  }
}

interface LikeCredential {
  id: string
  rawId: ArrayBuffer
  type: string
  authenticatorAttachment?: string | null
  getClientExtensionResults?: () => unknown
  response: unknown
}

export function serializeAssertion(cred: PublicKeyCredential | LikeCredential): AssertionJSON {
  const c = cred as LikeCredential
  const r = c.response as {
    authenticatorData: ArrayBuffer
    clientDataJSON: ArrayBuffer
    signature: ArrayBuffer
    userHandle?: ArrayBuffer | null
  }
  return {
    id: c.id,
    rawId: bufferToBase64url(c.rawId),
    type: c.type,
    ...(c.authenticatorAttachment ? { authenticatorAttachment: c.authenticatorAttachment } : {}),
    clientExtensionResults: c.getClientExtensionResults?.() ?? {},
    response: {
      authenticatorData: bufferToBase64url(r.authenticatorData),
      clientDataJSON: bufferToBase64url(r.clientDataJSON),
      signature: bufferToBase64url(r.signature),
      ...(r.userHandle ? { userHandle: bufferToBase64url(r.userHandle) } : {}),
    },
  }
}

export function serializeAttestation(cred: PublicKeyCredential | LikeCredential): AttestationJSON {
  const c = cred as LikeCredential
  const r = c.response as {
    attestationObject: ArrayBuffer
    clientDataJSON: ArrayBuffer
    getTransports?: () => string[]
  }
  const transports = r.getTransports?.()
  return {
    id: c.id,
    rawId: bufferToBase64url(c.rawId),
    type: c.type,
    ...(c.authenticatorAttachment ? { authenticatorAttachment: c.authenticatorAttachment } : {}),
    clientExtensionResults: c.getClientExtensionResults?.() ?? {},
    response: {
      attestationObject: bufferToBase64url(r.attestationObject),
      clientDataJSON: bufferToBase64url(r.clientDataJSON),
      ...(transports?.length ? { transports } : {}),
    },
  }
}

// ---- browser API wrappers (DOM) ------------------------------------------------------------

export function isWebAuthnSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential !== 'undefined' &&
    typeof navigator !== 'undefined' &&
    !!navigator.credentials &&
    typeof navigator.credentials.get === 'function'
  )
}

/** True when the user dismissed / timed out the browser prompt (not a real failure). */
export function isWebAuthnCancelled(e: unknown): boolean {
  const name = (e as { name?: string } | null)?.name
  return name === 'NotAllowedError' || name === 'AbortError'
}

export async function getAssertion(options: unknown): Promise<AssertionJSON> {
  const cred = (await navigator.credentials.get({ publicKey: parseRequestOptions(options) })) as PublicKeyCredential | null
  if (!cred) throw new DOMException('No credential returned', 'NotAllowedError')
  return serializeAssertion(cred)
}

export async function createAttestation(options: unknown): Promise<AttestationJSON> {
  const cred = (await navigator.credentials.create({ publicKey: parseCreationOptions(options) })) as PublicKeyCredential | null
  if (!cred) throw new DOMException('No credential returned', 'NotAllowedError')
  return serializeAttestation(cred)
}
