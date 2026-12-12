import { expect, test } from '@playwright/test'
import {
  base64urlToBuffer,
  bufferToBase64url,
  parseCreationOptions,
  parseRequestOptions,
  serializeAssertion,
  serializeAttestation,
} from '../src/lib/webauthn'
import { safeRedirectPath } from '../src/lib/safeRedirect'
import { parseCallbackFragment } from '../src/lib/oauthFragment'

/** Pure-function unit tests (run by Playwright in Node: no browser, no server needed). */

const bytes = (b: ArrayBuffer) => Array.from(new Uint8Array(b))
const buf = (...n: number[]) => new Uint8Array(n).buffer

test.describe('webauthn base64url', () => {
  test('known vectors, no padding, URL-safe alphabet', () => {
    expect(bufferToBase64url(buf())).toBe('')
    expect(bufferToBase64url(buf(0xfb, 0xff))).toBe('-_8') // '+/8=' in standard base64
    expect(bufferToBase64url(buf(0xff, 0xe0))).toBe('_-A')
    expect(bufferToBase64url(new TextEncoder().encode('hello').buffer)).toBe('aGVsbG8')
    expect(bytes(base64urlToBuffer('-_8'))).toEqual([0xfb, 0xff])
    expect(bytes(base64urlToBuffer('aGVsbG8'))).toEqual(Array.from(new TextEncoder().encode('hello')))
  })

  test('round-trips every length 0..64 with random bytes', () => {
    for (let len = 0; len <= 64; len++) {
      const src = new Uint8Array(len).map((_, i) => (i * 37 + len * 11) & 0xff)
      const enc = bufferToBase64url(src.buffer)
      expect(enc).not.toMatch(/[+/=]/)
      expect(Array.from(new Uint8Array(base64urlToBuffer(enc)))).toEqual(Array.from(src))
    }
  })

  test('accepts padded or standard-alphabet input and typed-array views', () => {
    expect(bytes(base64urlToBuffer('+/8='))).toEqual([0xfb, 0xff])
    const view = new Uint8Array([9, 1, 2, 3, 9]).subarray(1, 4)
    expect(bufferToBase64url(view)).toBe('AQID')
  })
})

test.describe('webauthn options', () => {
  test('request options: challenge + allowCredentials become ArrayBuffers, the rest is kept', () => {
    const json = {
      publicKey: {
        challenge: 'AQID',
        timeout: 60000,
        rpId: 'ai.example.com',
        userVerification: 'preferred',
        allowCredentials: [{ id: '_-A', type: 'public-key', transports: ['internal'] }, { id: 'AQ' }],
      },
    }
    const o = parseRequestOptions(json)
    expect(bytes(o.challenge as ArrayBuffer)).toEqual([1, 2, 3])
    expect(o.rpId).toBe('ai.example.com')
    expect(o.timeout).toBe(60000)
    expect(o.userVerification).toBe('preferred')
    expect(o.allowCredentials).toHaveLength(2)
    expect(bytes(o.allowCredentials![0].id as ArrayBuffer)).toEqual([0xff, 0xe0])
    expect(o.allowCredentials![0].transports).toEqual(['internal'])
    expect(o.allowCredentials![1].type).toBe('public-key') // defaulted
  })

  test('accepts unwrapped options and absent allowCredentials (discoverable login)', () => {
    const o = parseRequestOptions({ challenge: 'AQID', rpId: 'x' })
    expect(bytes(o.challenge as ArrayBuffer)).toEqual([1, 2, 3])
    expect(o.allowCredentials).toBeUndefined()
  })

  test('creation options: challenge, user.id and excludeCredentials', () => {
    const o = parseCreationOptions({
      publicKey: {
        rp: { name: 'AI Panel', id: 'ai.example.com' },
        user: { id: 'BAU', name: 'alice', displayName: 'Alice' },
        challenge: 'AQID',
        pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
        excludeCredentials: [{ id: 'AQID', type: 'public-key' }],
        authenticatorSelection: { residentKey: 'preferred' },
      },
    })
    expect(bytes(o.challenge as ArrayBuffer)).toEqual([1, 2, 3])
    expect(bytes(o.user.id as ArrayBuffer)).toEqual([4, 5])
    expect(o.user.name).toBe('alice')
    expect(bytes(o.excludeCredentials![0].id as ArrayBuffer)).toEqual([1, 2, 3])
    expect(o.pubKeyCredParams).toEqual([{ type: 'public-key', alg: -7 }])
    expect(o.authenticatorSelection).toEqual({ residentKey: 'preferred' })
  })

  test('server policy (userVerification, attestation, selection, extensions) is passed through unchanged', () => {
    const req = parseRequestOptions({ publicKey: { challenge: 'AQID', userVerification: 'required', extensions: { x: 1 } } })
    expect(req.userVerification).toBe('required')
    expect(req.extensions).toEqual({ x: 1 })
    const cre = parseCreationOptions({
      publicKey: {
        rp: { name: 'x' },
        user: { id: 'BAU', name: 'a', displayName: 'A' },
        challenge: 'AQID',
        pubKeyCredParams: [],
        authenticatorSelection: { userVerification: 'required', residentKey: 'required', requireResidentKey: true },
        attestation: 'direct',
        timeout: 1234,
      },
    })
    expect(cre.authenticatorSelection).toEqual({ userVerification: 'required', residentKey: 'required', requireResidentKey: true })
    expect(cre.attestation).toBe('direct')
    expect(cre.timeout).toBe(1234)
  })

  test('rejects garbage', () => {
    expect(() => parseRequestOptions(null)).toThrow()
    expect(() => parseRequestOptions('x')).toThrow()
  })
})

test.describe('webauthn serialization', () => {
  test('assertion -> JSON', () => {
    const cred = {
      id: 'abc',
      rawId: buf(1, 2, 3),
      type: 'public-key',
      authenticatorAttachment: 'platform',
      getClientExtensionResults: () => ({ appid: true }),
      response: { authenticatorData: buf(0xfb, 0xff), clientDataJSON: buf(123, 125), signature: buf(0xfa), userHandle: buf(7) },
    }
    expect(serializeAssertion(cred as never)).toEqual({
      id: 'abc',
      rawId: 'AQID',
      type: 'public-key',
      authenticatorAttachment: 'platform',
      clientExtensionResults: { appid: true },
      response: { authenticatorData: '-_8', clientDataJSON: 'e30', signature: '-g', userHandle: 'Bw' },
    })
  })

  test('assertion without userHandle / attachment omits those keys', () => {
    const cred = {
      id: 'abc',
      rawId: buf(1),
      type: 'public-key',
      authenticatorAttachment: null,
      response: { authenticatorData: buf(1), clientDataJSON: buf(2), signature: buf(3), userHandle: null },
    }
    const out = serializeAssertion(cred as never)
    expect('userHandle' in out.response).toBe(false)
    expect('authenticatorAttachment' in out).toBe(false)
    expect(out.clientExtensionResults).toEqual({})
  })

  test('attestation -> JSON with transports', () => {
    const cred = {
      id: 'new',
      rawId: buf(9, 9),
      type: 'public-key',
      getClientExtensionResults: () => ({}),
      response: { attestationObject: buf(1, 2, 3), clientDataJSON: buf(123), getTransports: () => ['internal', 'hybrid'] },
    }
    expect(serializeAttestation(cred as never)).toEqual({
      id: 'new',
      rawId: 'CQk',
      type: 'public-key',
      clientExtensionResults: {},
      response: { attestationObject: 'AQID', clientDataJSON: 'ew', transports: ['internal', 'hybrid'] },
    })
  })
})

test.describe('safeRedirectPath', () => {
  test('only same-site absolute paths pass', () => {
    expect(safeRedirectPath('/usage')).toBe('/usage')
    expect(safeRedirectPath('/qr-login?code=abc')).toBe('/qr-login?code=abc')
    for (const bad of ['https://evil.example', '//evil.example', '/\\evil.example', 'javascript:alert(1)', 'usage', '', null, undefined, 42, '/a\nb']) {
      expect(safeRedirectPath(bad)).toBe('/dashboard')
    }
    expect(safeRedirectPath('nope', '/x')).toBe('/x')
  })
})

test.describe('parseCallbackFragment', () => {
  test('token fragment', () => {
    expect(parseCallbackFragment('#token=a.b.c&expiresAt=2030-01-01T00%3A00%3A00Z&redirect=%2Fusage')).toEqual({
      token: 'a.b.c',
      expiresAt: '2030-01-01T00:00:00Z',
      redirect: '/usage',
      mfaToken: undefined,
    })
  })
  test('mfa fragment, empty and malformed input', () => {
    expect(parseCallbackFragment('#mfaToken=m1&redirect=%2Fx')).toMatchObject({ mfaToken: 'm1', redirect: '/x', token: undefined })
    expect(parseCallbackFragment('')).toEqual({ token: undefined, expiresAt: undefined, redirect: undefined, mfaToken: undefined })
    expect(parseCallbackFragment('#')).toMatchObject({ token: undefined })
  })
})
