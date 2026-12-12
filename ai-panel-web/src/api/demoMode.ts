import { get } from './request'

export interface SystemMode {
  mode: 'demo' | 'production'
  docsUrl: string
  githubUrl: string
  /** Only present in demo mode: public read-only account for the one-click button. */
  demoUsername?: string
  demoPassword?: string
}

/** GET /api/v1/system/mode — public, unauthenticated. Never toasts: failure just means "production". */
export const fetchSystemMode = () => get<SystemMode>('/system/mode', { skipErrorToast: true })
