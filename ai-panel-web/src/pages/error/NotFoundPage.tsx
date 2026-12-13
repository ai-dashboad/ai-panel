import { Button } from 'antd'
import { useNavigate } from 'react-router-dom'
import AuthChrome from '@/pages/auth/components/AuthChrome'
import { useI18n } from '@/i18n/useI18n'
import '@/pages/auth/auth.scss'

export default function NotFoundPage() {
  const navigate = useNavigate()
  const { t } = useI18n(['error', 'common'])
  return (
    <main className="auth-page notfound-page" data-testid="not-found">
      <AuthChrome cards={false} />
      <div className="notfound">
        <h1 className="notfound__code">{t('error.notFoundTitle')}</h1>
        <p className="notfound__sub">{t('error.notFoundSub')}</p>
        <Button type="primary" size="large" onClick={() => navigate('/dashboard')}>
          {t('error.backHome')}
        </Button>
      </div>
    </main>
  )
}
