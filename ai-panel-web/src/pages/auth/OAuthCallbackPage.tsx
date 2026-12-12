import { useEffect, useRef, useState } from 'react'
import { Alert, Button } from 'antd'
import { LoadingOutlined } from '@ant-design/icons'
import { Link, useNavigate } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import { safeRedirectPath } from '@/lib/safeRedirect'
import { parseCallbackFragment } from '@/lib/oauthFragment'
import AuthCardLayout from './components/AuthCardLayout'
import './auth.scss'

/**
 * `/login/callback#token=…&expiresAt=…&redirect=…` or `#mfaToken=…&redirect=…` (docs/AUTH_API.md).
 * The fragment is read once and removed from the address bar immediately so the token never lingers
 * in history or gets copied around.
 */
export default function OAuthCallbackPage() {
  const { t } = useI18n(['auth'])
  const navigate = useNavigate()
  const setSessionToken = useUserStore((s) => s.setSessionToken)
  const [asyncFailed, setAsyncFailed] = useState(false)
  const [frag] = useState(() => parseCallbackFragment(window.location.hash))
  const failed = asyncFailed || (!frag.token && !frag.mfaToken)
  const started = useRef(false)

  useEffect(() => {
    if (started.current) return
    started.current = true
    // Clear the fragment before doing anything async.
    window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search)

    const redirect = safeRedirectPath(frag.redirect, '/dashboard')
    if (frag.token) {
      setSessionToken(frag.token)
        .then(() => navigate(redirect, { replace: true }))
        .catch(() => setAsyncFailed(true))
    } else if (frag.mfaToken) {
      navigate('/login', {
        replace: true,
        state: { mfaToken: frag.mfaToken, methods: ['totp', 'recovery'], from: redirect },
      })
    }
  }, [frag, navigate, setSessionToken])

  return (
    <AuthCardLayout testId="oauth-callback" title={failed ? t('auth.callbackFailTitle') : t('auth.callbackTitle')}>
      {failed ? (
        <>
          <Alert type="error" showIcon role="alert" title={t('auth.callbackFail')} style={{ marginBottom: 16 }} />
          <Link to="/login">
            <Button type="primary" block size="large">
              {t('auth.backToSignIn')}
            </Button>
          </Link>
        </>
      ) : (
        <p className="auth-subtitle" role="status">
          <LoadingOutlined /> {t('auth.callbackWorking')}
        </p>
      )}
    </AuthCardLayout>
  )
}
