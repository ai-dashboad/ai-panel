import { create } from 'zustand'
import { fetchSystemVersion, type SystemVersionInfo } from '@/api/system'

interface SystemVersionState {
  info: SystemVersionInfo | null
  loading: boolean
  error: boolean
  fetchedAt: number
  /** Fetch (deduplicated). Skips the request if data is fresher than `maxAgeMs` unless force. */
  refresh: (opts?: { force?: boolean; maxAgeMs?: number }) => Promise<SystemVersionInfo | null>
  setInfo: (info: SystemVersionInfo) => void
}

let inflight: Promise<SystemVersionInfo | null> | null = null

export const useSystemVersion = create<SystemVersionState>((set, get) => ({
  info: null,
  loading: false,
  error: false,
  fetchedAt: 0,
  setInfo: (info) => set({ info, error: false, fetchedAt: Date.now() }),
  refresh: async (opts) => {
    const { info, fetchedAt } = get()
    const maxAge = opts?.maxAgeMs ?? 5 * 60 * 1000
    if (!opts?.force && info && Date.now() - fetchedAt < maxAge) return info
    if (inflight) return inflight
    set({ loading: true })
    inflight = fetchSystemVersion(5000, Boolean(opts?.force))
      .then((data) => {
        set({ info: data, loading: false, error: false, fetchedAt: Date.now() })
        return data
      })
      .catch(() => {
        set({ loading: false, error: true })
        return get().info
      })
      .finally(() => {
        inflight = null
      })
    return inflight
  },
}))

/** "v0.2.0" for semver builds, otherwise the raw value ("dev"). */
export function displayVersion(v: string | undefined): string {
  if (!v) return '—'
  return /^\d/.test(v) ? `v${v}` : v
}
