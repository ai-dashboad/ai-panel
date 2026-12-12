import { create } from 'zustand'
import { fetchSystemMode, type SystemMode } from '@/api/demoMode'

const FALLBACK: SystemMode = {
  mode: 'production',
  docsUrl: 'https://docs.ai.dtok.io',
  githubUrl: 'https://github.com/ai-dashboad/ai-panel',
}

interface DemoState {
  info: SystemMode
  loaded: boolean
  load: () => Promise<void>
}

let inflight: Promise<void> | null = null

/** GET /api/v1/system/mode once per page load (not persisted; the server decides). */
export const useDemoStore = create<DemoState>()((set, get) => ({
  info: FALLBACK,
  loaded: false,
  load: () => {
    if (get().loaded) return Promise.resolve()
    if (!inflight) {
      inflight = fetchSystemMode()
        .then((res) => {
          set({ info: { ...FALLBACK, ...res.data }, loaded: true })
          // Demo visitors skip the first-run setup wizard and land straight on the populated dashboard.
          if (res.data?.mode === 'demo') localStorage.setItem('setupComplete', '1')
        })
        .catch(() => {
          set({ loaded: true })
        })
        .finally(() => {
          inflight = null
        })
    }
    return inflight
  },
}))

export function useIsDemo(): boolean {
  return useDemoStore((s) => s.info.mode === 'demo')
}
