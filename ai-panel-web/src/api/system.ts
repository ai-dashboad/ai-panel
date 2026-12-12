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
  /**
   * '' (idle) | in flight: 'checking' | 'pulling' | 'backing_up' | 'switching' | 'verifying' | 'running' (legacy)
   * | result: 'upgraded' | 'unchanged' | 'rolled_back' | 'failed'.
   */
  upgradeState?: string
  /** Reason for rolled_back / failed (one line). */
  upgradeMessage?: string
  /** 'updater' (health-gated, auto-rollback) | 'watchtower' (legacy install) */
  upgradeBackend?: string
  upgradeStartedAt?: string
  upgradeFinishedAt?: string
  upgradeFrom?: string
  upgradeTo?: string
}

/** Updater states (backend/internal/updater). */
export type UpgradeStateName =
  | 'idle'
  | 'checking'
  | 'pulling'
  | 'backing_up'
  | 'switching'
  | 'verifying'
  | 'upgraded'
  | 'unchanged'
  | 'rolled_back'
  | 'failed'
  | 'running' // legacy Watchtower backend

export interface UpgradeImageInfo {
  version?: string
  imageId?: string
  digest?: string
  ref?: string
}

/** GET /api/v1/admin/system/upgrade/status (admin) — proxied from the updater. */
export interface UpgradeStatus {
  backend?: 'updater' | 'watchtower'
  state: UpgradeStateName
  trigger?: 'manual' | 'auto'
  from?: UpgradeImageInfo
  to?: UpgradeImageInfo
  startedAt?: string
  finishedAt?: string
  error?: string
  containerLogs?: string[]
  backup?: string
  logs?: string[]
  lastCheckAt?: string
  nextCheckAt?: string
  policy?: string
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
  /** One-click upgrade (admin; 501 when not configured, 409 when already running). Optional exact image tag. */
  upgrade: (version?: string) =>
    post('/admin/system/upgrade', version ? { version } : undefined, { skipErrorToast: true }),
  /** Progress / result of the current or last upgrade (admin). Fails while the gateway restarts. */
  upgradeStatus: async (timeoutMs = 4000): Promise<UpgradeStatus> => {
    const res = await get<UpgradeStatus>('/admin/system/upgrade/status', { timeout: timeoutMs, skipErrorToast: true })
    return res.data
  },
}
