import type { WidgetConfig } from '@/api/support'

interface ChatwootGlobal {
  setUser: (identifier: string, attrs: Record<string, string>) => void
  reset: () => void
  toggle: (state?: 'open' | 'close') => void
  toggleBubbleVisibility: (state: 'show' | 'hide') => void
}

declare global {
  interface Window {
    chatwootSDK?: { run: (cfg: { websiteToken: string; baseUrl: string }) => void }
    chatwootSettings?: Record<string, unknown>
    $chatwoot?: ChatwootGlobal
  }
}

const SCRIPT_ID = 'chatwoot-sdk'

/** Chatwoot's widget locale codes differ slightly from ours. */
export function chatwootLocale(lng?: string): string {
  if (!lng) return 'en'
  if (lng.startsWith('zh')) return 'zh_CN'
  if (lng.startsWith('ja')) return 'ja'
  return 'en'
}

function applyIdentity(cfg: WidgetConfig) {
  if (cfg.identifier && cfg.identifierHash && window.$chatwoot) {
    window.$chatwoot.setUser(cfg.identifier, {
      identifier_hash: cfg.identifierHash,
      name: cfg.name ?? '',
      email: cfg.email ?? '',
    })
  }
}

/**
 * Loads the Chatwoot SDK from the configured server and signs the visitor in with the server-computed
 * identity hash. Returns a cleanup that clears the visitor (so the next user never inherits a session).
 */
export function startChatwoot(cfg: WidgetConfig): () => void {
  if (!cfg.enabled || !cfg.baseUrl || !cfg.websiteToken) return () => undefined
  const base = cfg.baseUrl.replace(/\/+$/, '')
  window.chatwootSettings = { locale: chatwootLocale(cfg.locale), position: 'right', type: 'standard' }

  const onReady = () => applyIdentity(cfg)
  window.addEventListener('chatwoot:ready', onReady)

  if (!document.getElementById(SCRIPT_ID)) {
    const s = document.createElement('script')
    s.id = SCRIPT_ID
    s.src = `${base}/packs/js/sdk.js`
    s.async = true
    s.onload = () => window.chatwootSDK?.run({ websiteToken: cfg.websiteToken!, baseUrl: base })
    document.body.appendChild(s)
  } else if (window.$chatwoot) {
    applyIdentity(cfg)
  }

  return () => {
    window.removeEventListener('chatwoot:ready', onReady)
    window.$chatwoot?.reset()
    window.$chatwoot?.toggleBubbleVisibility('hide')
  }
}
