import { get, post } from './request'

/** GET /api/v1/system/version payload (backend/app/system/version.go). */
export interface SystemVersionInfo {
  version: string
  commit: string
  buildDate: string
  goVersion: string
  latestVersion: string
  updateAvailable: boolean
  releaseUrl: string
  releaseNotes: string
  checkedAt: string
  upgradeSupported: boolean
  updateCheckEnabled: boolean
  /** '' | 'running' | 'unchanged' | 'failed' — outcome of the last console-triggered upgrade. */
  upgradeState?: string
  upgradeMessage?: string
}

/** "v0.2.0" → "0.2.0"; empty-safe. */
export function normalizeVersion(v: string | undefined | null): string {
  return (v || '').trim().replace(/^v/i, '')
}

/** Fetch version info. `force` asks the backend for a fresh GitHub lookup (admin only, throttled). */
export async function fetchSystemVersion(timeoutMs = 5000, force = false): Promise<SystemVersionInfo> {
  const res = await get<SystemVersionInfo>('/system/version', {
    params: force ? { refresh: 1 } : undefined,
    timeout: timeoutMs,
    skipErrorToast: true,
  })
  return res.data
}

/** True when the gateway answers /healthz (used while polling through a restart). */
export async function probeHealthz(timeoutMs = 3000): Promise<boolean> {
  try {
    const ctrl = new AbortController()
    const timer = window.setTimeout(() => ctrl.abort(), timeoutMs)
    const res = await fetch('/healthz', { cache: 'no-store', signal: ctrl.signal })
    window.clearTimeout(timer)
    return res.ok
  } catch {
    return false
  }
}

export const systemApi = {
  version: () => fetchSystemVersion(),
  /** One-click upgrade (admin; 501 when not configured, 409 when already running). */
  upgrade: () => post('/admin/system/upgrade', undefined, { skipErrorToast: true }),
}
