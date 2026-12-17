import { Link, NavLink, Outlet } from 'react-router-dom'
import { Button } from 'antd'
import BrandMark from '@/components/BrandMark'
import FeaturedOn from '@/components/FeaturedOn'
import { useI18n } from '@/i18n/useI18n'
import { useUserStore } from '@/stores/user'
import './PublicLayout.scss'

export default function PublicLayout() {
  const token = useUserStore((s) => s.token)
  const { t } = useI18n(['nav'])
  const nav = [
    { to: '/pricing', label: t('nav.publicPricing') },
    { to: '/docs', label: t('nav.publicDocs') },
  ]

  return (
    <div className="public-shell">
      <header className="public-header">
        <div className="public-header__inner">
          <Link to="/pricing" className="public-brand">
            <BrandMark size={34} className="public-brand__mark" />
            <span className="public-brand__name">AI Panel</span>
          </Link>
          <nav className="public-nav">
            {nav.map((item) => (
              <NavLink key={item.to} to={item.to} className={({ isActive }) => (isActive ? 'is-active' : undefined)}>
                {item.label}
              </NavLink>
            ))}
            <Link to={token ? '/recharge' : '/login'}>{t('nav.publicTopUp')}</Link>
          </nav>
          <div className="public-actions">
            {token ? (
              <Link to="/dashboard">
                <Button type="primary">{t('nav.publicConsole')}</Button>
              </Link>
            ) : (
              <>
                <Link to="/login">{t('nav.publicSignIn')}</Link>
                <Link to="/register">
                  <Button type="primary">{t('nav.publicSignUp')}</Button>
                </Link>
              </>
            )}
          </div>
        </div>
      </header>
      <main className="public-main">
        <Outlet />
      </main>
      <footer className="public-footer">
        <FeaturedOn label={t('nav.publicFeatured')} />
        <div className="public-footer__inner">
          <span>{t('nav.publicFooter')}</span>
          <div className="public-footer__links">
            <Link to="/pricing">{t('nav.publicPricing')}</Link>
            <Link to="/docs">{t('nav.publicDocs')}</Link>
            <Link to="/login">{t('nav.publicFooterSignIn')}</Link>
          </div>
        </div>
      </footer>
    </div>
  )
}
