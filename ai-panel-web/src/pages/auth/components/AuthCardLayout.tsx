import type { ReactNode } from 'react'
import AuthChrome from './AuthChrome'
import DemoBanner from '@/components/DemoBanner'

interface Props {
  title: string
  subtitle?: string
  children: ReactNode
  footer?: ReactNode
  testId?: string
  /** Wider card for content-heavy pages (setup wizard). */
  wide?: boolean
}

/** Single-column auth card (forgot / reset password, QR approval, OAuth callback). */
export default function AuthCardLayout({ title, subtitle, children, footer, testId, wide }: Props) {
  return (
    <>
      <DemoBanner />
      <main className="auth-page">
        <AuthChrome />
        <div className={`auth-shell auth-shell--single${wide ? ' auth-shell--wide' : ''}`} data-testid={testId}>
          <div className="auth-main">
            <h1 className="auth-title">{title}</h1>
            {subtitle && <p className="auth-subtitle">{subtitle}</p>}
            {children}
            {footer && <div className="auth-footer">{footer}</div>}
          </div>
        </div>
      </main>
    </>
  )
}
