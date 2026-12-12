import type { ReactNode } from 'react'
import BrandMark from '@/components/BrandMark'
import DemoBanner from '@/components/DemoBanner'
import { useI18n } from '@/i18n/useI18n'

interface Props {
  title: string
  subtitle?: string
  children: ReactNode
  footer?: ReactNode
  testId?: string
}

/** Single-column auth card (forgot / reset password, QR approval, OAuth callback). */
export default function AuthCardLayout({ title, subtitle, children, footer, testId }: Props) {
  const { t } = useI18n(['auth'])
  return (
    <>
      <DemoBanner />
      <main className="auth-page">
        <div className="auth-shell auth-shell--single" data-testid={testId}>
          <div className="auth-main">
            <div className="auth-brand">
              <BrandMark size={44} className="auth-brand__mark" />
              <span className="auth-brand__name">{t('auth.brand')}</span>
            </div>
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
