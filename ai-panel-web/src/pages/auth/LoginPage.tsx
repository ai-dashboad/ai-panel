import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, Button, Form, Input, message } from 'antd'
import {
  DiscordOutlined,
  GithubOutlined,
  GoogleOutlined,
  KeyOutlined,
  LoginOutlined,
} from '@ant-design/icons'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import DemoBanner from '@/components/DemoBanner'
import { useDemoStore, useIsDemo } from '@/stores/demo'
import { authApi, oauthStartUrl } from '@/api/auth'
import { getAssertion, isWebAuthnCancelled, isWebAuthnSupported } from '@/lib/webauthn'
import { safeRedirectPath } from '@/lib/safeRedirect'
import { useMediaQuery } from '@/lib/useMediaQuery'
import type { LoginResult, MfaMethod } from '@/types/auth'
import { describeError } from './authHelpers'
import { useAuthConfig } from './useAuthConfig'
import MfaStep from './components/MfaStep'
import QrLoginPanel from './components/QrLoginPanel'
import TurnstileWidget from './components/TurnstileWidget'
import BrandMark from '@/components/BrandMark'
import './auth.scss'

interface Creds {
  usernameOrEmail: string
  password: string
}

interface LocationState {
  from?: string
  mfaToken?: string
  methods?: MfaMethod[]
}

const OAUTH_ERRORS = [
  'oauth_denied',
  'oauth_failed',
  'oauth_email_unverified',
  'oauth_email_exists',
  'oauth_disabled',
  'oauth_already_linked',
]

function ProviderIcon({ id }: { id: string }) {
  switch (id) {
    case 'github':
      return <GithubOutlined aria-hidden />
    case 'google':
      return <GoogleOutlined aria-hidden />
    case 'discord':
      return <DiscordOutlined aria-hidden />
    default:
      return <LoginOutlined aria-hidden />
  }
}

export default function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const [searchParams] = useSearchParams()
  const login = useUserStore((s) => s.login)
  const verifyMfa = useUserStore((s) => s.verifyMfa)
  const completeLogin = useUserStore((s) => s.completeLogin)
  const { t } = useI18n(['auth', 'common', 'demo'])
  const { config } = useAuthConfig()
  const [loading, setLoading] = useState(false)
  const [form] = Form.useForm<Creds>()
  const isDemo = useIsDemo()
  const demoInfo = useDemoStore((s) => s.info)
  const loadMode = useDemoStore((s) => s.load)
  const demoUser = demoInfo.demoUsername || 'demo'
  const demoPass = demoInfo.demoPassword || 'demo123'

  const locState = (location.state as LocationState | null) ?? null
  const redirectTarget = safeRedirectPath(locState?.from ?? searchParams.get('redirect'), '/dashboard')

  // --- step machine -----------------------------------------------------------------------
  const [mfa, setMfa] = useState<{ token: string; methods: MfaMethod[] } | null>(() =>
    locState?.mfaToken
      ? { token: locState.mfaToken, methods: locState.methods ?? ['totp', 'recovery'] }
      : null,
  )
  const [mfaMode, setMfaMode] = useState<'totp' | 'recovery'>('totp')
  const [mfaError, setMfaError] = useState<string | null>(null)
  const [mfaReset, setMfaReset] = useState(0)

  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [oauthError, setOauthError] = useState<string | null>(() => {
    const e = searchParams.get('error')
    return e && e.startsWith('oauth_') ? e : null
  })

  // --- rate limit lock ----------------------------------------------------------------------
  const [lockUntil, setLockUntil] = useState(0)
  const [lockedFor, setLockedFor] = useState(0)
  useEffect(() => {
    if (!lockUntil) return
    const tick = () => {
      const left = Math.max(0, Math.ceil((lockUntil - Date.now()) / 1000))
      setLockedFor(left)
      if (left === 0) setLockUntil(0)
    }
    tick()
    const id = setInterval(tick, 1000)
    return () => clearInterval(id)
  }, [lockUntil])
  const startLock = (seconds?: number) => setLockUntil(Date.now() + (seconds && seconds > 0 ? seconds : 60) * 1000)

  // --- captcha ----------------------------------------------------------------------------------
  const [captchaRequired, setCaptchaRequired] = useState(false)
  const [captchaToken, setCaptchaToken] = useState('')
  const [captchaReset, setCaptchaReset] = useState(0)
  const pendingCreds = useRef<Creds | null>(null)

  const wide = useMediaQuery('(min-width: 760px)')
  const showQr = !!config.qr && wide && !mfa
  const passkeyOk = !!config.passkey && isWebAuthnSupported()

  useEffect(() => {
    void loadMode()
  }, [loadMode])

  useEffect(() => {
    if (isDemo) form.setFieldsValue({ usernameOrEmail: demoUser, password: demoPass })
  }, [isDemo, demoUser, demoPass, form])

  // Scrub one-shot inputs (oauth error query param, MFA token in router state) from the URL/history.
  useEffect(() => {
    if (!searchParams.has('error') && !locState?.mfaToken) return
    const next = new URLSearchParams(searchParams)
    next.delete('error')
    const search = next.toString()
    navigate(
      { pathname: location.pathname, search: search ? `?${search}` : '' },
      { replace: true, state: locState?.from ? { from: locState.from } : null },
    )
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const finish = useCallback(
    (result: LoginResult) => {
      void result
      if (isDemo) localStorage.setItem('setupComplete', '1')
      message.success(t('auth.loginOk'))
      navigate(redirectTarget, { replace: true })
    },
    [isDemo, navigate, redirectTarget, t],
  )

  const submit = async (values: Creds, token?: string) => {
    setLoading(true)
    setError(null)
    setNotice(null)
    setOauthError(null)
    pendingCreds.current = values
    try {
      const out = await login({ ...values, ...(token ? { captchaToken: token } : {}) })
      if (out.mfaRequired) {
        setMfa({ token: out.mfaToken, methods: out.methods })
        setMfaMode('totp')
        setMfaError(null)
        setCaptchaRequired(false)
        setCaptchaToken('')
        return
      }
      finish(out.result)
    } catch (e) {
      const info = describeError(e)
      if (token) {
        // A Turnstile token is single use.
        setCaptchaToken('')
        setCaptchaReset((n) => n + 1)
      }
      if (info.code === 429) {
        startLock(info.retryAfter)
      } else if (info.captchaRequired) {
        setCaptchaRequired(true)
        setNotice(t('auth.captchaHint'))
      } else if (info.code === 401) {
        setError(t('auth.invalidCredentials'))
      } else if (info.code === 403) {
        setError(info.demoReadOnly ? t('demo.readOnly.toast') : t('auth.accountDisabled'))
      } else {
        setError(t('auth.loginFail'))
      }
    } finally {
      setLoading(false)
    }
  }

  // Captcha solved after a 4301: retry the pending attempt automatically.
  const onCaptchaToken = (token: string) => {
    setCaptchaToken(token)
    if (captchaRequired && pendingCreds.current && !loading && lockedFor === 0) {
      void submit(pendingCreds.current, token)
    }
  }

  const onFinish = (values: Creds) => {
    if (captchaRequired && !captchaToken) {
      setNotice(t('auth.captchaHint'))
      return
    }
    void submit(values, captchaRequired ? captchaToken : undefined)
  }

  const onMfaSubmit = async (value: string) => {
    if (!mfa) return
    setLoading(true)
    setMfaError(null)
    try {
      const result = await verifyMfa(
        mfaMode === 'totp' ? { mfaToken: mfa.token, code: value } : { mfaToken: mfa.token, recoveryCode: value },
      )
      finish(result)
    } catch (e) {
      const info = describeError(e)
      if (info.code === 429) startLock(info.retryAfter)
      else if (info.code === 401 || info.code === 400)
        setMfaError(mfaMode === 'totp' ? t('auth.mfaInvalid') : t('auth.recoveryInvalid'))
      else setMfaError(t('auth.loginFail'))
      setMfaReset((n) => n + 1)
    } finally {
      setLoading(false)
    }
  }

  const backToPassword = () => {
    setMfa(null)
    setMfaError(null)
    setMfaMode('totp')
    setError(null)
  }

  const onPasskey = async () => {
    setLoading(true)
    setError(null)
    setNotice(null)
    setOauthError(null)
    try {
      const typed = (form.getFieldValue('usernameOrEmail') as string | undefined)?.trim()
      const begin = await authApi.passkeyLoginBegin(typed ? { usernameOrEmail: typed } : {})
      const credential = await getAssertion(begin.data.options)
      const res = await authApi.passkeyLoginFinish({ sessionId: begin.data.sessionId, credential })
      finish(completeLogin(res.data))
    } catch (e) {
      if (isWebAuthnCancelled(e)) {
        setNotice(t('auth.passkeyCancelled'))
      } else {
        const info = describeError(e)
        if (info.code === 429) startLock(info.retryAfter)
        else setError(t('auth.passkeyFail'))
      }
    } finally {
      setLoading(false)
    }
  }

  const oauthList = config.oauth ?? []
  const hasAlt = passkeyOk || oauthList.length > 0
  const canRecovery = !mfa || mfa.methods.includes('recovery')

  return (
    <>
      <DemoBanner />
      <main className="auth-page">
        <div className={`auth-shell ${showQr ? 'has-qr' : ''}`} data-testid="auth-shell">
          <div className="auth-main">
            {mfa ? (
              <MfaStep
                key={`${mfaMode}:${mfaReset}`}
                mode={mfaMode}
                canRecovery={canRecovery}
                loading={loading}
                error={mfaError}
                lockedFor={lockedFor}
                onSubmit={(v) => void onMfaSubmit(v)}
                onToggleMode={() => {
                  setMfaMode((m) => (m === 'totp' ? 'recovery' : 'totp'))
                  setMfaError(null)
                }}
                onBack={backToPassword}
              />
            ) : (
              <>
                <div className="auth-brand">
                  <BrandMark size={44} className="auth-brand__mark" />
                  <span className="auth-brand__name">{t('auth.brand')}</span>
                </div>
                <h1 className="auth-title">{t('auth.welcomeBack')}</h1>
                <p className="auth-subtitle">{t('auth.signInHint')}</p>

                {oauthError && (
                  <Alert
                    className="auth-alert"
                    type="error"
                    showIcon
                    role="alert"
                    data-testid="oauth-error"
                    title={t(OAUTH_ERRORS.includes(oauthError) ? `auth.oauthError.${oauthError}` : 'auth.oauthError.unknown')}
                  />
                )}
                {error && <Alert className="auth-alert" type="error" showIcon role="alert" title={error} data-testid="login-error" />}
                {lockedFor > 0 && (
                  <Alert
                    className="auth-alert"
                    type="warning"
                    showIcon
                    role="alert"
                    data-testid="lock-alert"
                    title={t('auth.tooManyAttempts', { seconds: lockedFor })}
                  />
                )}
                {captchaRequired && !config.captcha?.siteKey && (
                  <Alert className="auth-alert" type="error" showIcon role="alert" title={t('auth.captchaUnavailable')} />
                )}
                {notice && <Alert className="auth-alert" type="info" showIcon role="status" title={notice} />}

                {isDemo && (
                  <div className="demo-login" data-testid="demo-login">
                    <h2 className="demo-login__title">{t('demo.login.title')}</h2>
                    <p className="demo-login__desc">{t('demo.login.desc')}</p>
                    <Button
                      type="primary"
                      block
                      size="large"
                      loading={loading}
                      data-testid="enter-demo"
                      onClick={() => void submit({ usernameOrEmail: demoUser, password: demoPass })}
                    >
                      {loading ? t('demo.login.entering') : t('demo.login.enter')}
                    </Button>
                    <div className="demo-login__creds">
                      {t('demo.login.creds')}: <code>{demoUser}</code> / <code>{demoPass}</code>
                    </div>
                    <div className="demo-login__or">{t('demo.login.or')}</div>
                  </div>
                )}

                <Form form={form} layout="vertical" onFinish={onFinish} size="large" requiredMark={false}>
                  <Form.Item
                    label={t('auth.usernameOrEmail')}
                    name="usernameOrEmail"
                    rules={[{ required: true, message: t('auth.usernameOrEmailRequired') }]}
                  >
                    <Input placeholder={t('auth.usernameOrEmailPh')} autoComplete="username" autoFocus />
                  </Form.Item>
                  <Form.Item
                    label={t('auth.password')}
                    name="password"
                    rules={[{ required: true, message: t('auth.passwordRequired') }]}
                    extra={
                      config.passwordReset ? (
                        <Link to="/forgot-password" className="auth-forgot" data-testid="forgot-link">
                          {t('auth.forgotPassword')}
                        </Link>
                      ) : undefined
                    }
                  >
                    <Input.Password placeholder={t('auth.passwordPh')} autoComplete="current-password" />
                  </Form.Item>

                  {captchaRequired && config.captcha?.siteKey && (
                    <TurnstileWidget
                      siteKey={config.captcha.siteKey}
                      onToken={onCaptchaToken}
                      onExpire={() => setCaptchaToken('')}
                      resetKey={captchaReset}
                    />
                  )}

                  <Button
                    type="primary"
                    htmlType="submit"
                    block
                    loading={loading}
                    disabled={lockedFor > 0}
                  >
                    {t('auth.signIn')}
                  </Button>
                </Form>

                {hasAlt && (
                  <>
                    <div className="auth-divider" role="separator">
                      <span>{t('auth.or')}</span>
                    </div>
                    <div className="auth-alt">
                      {passkeyOk && (
                        <Button
                          block
                          size="large"
                          icon={<KeyOutlined />}
                          onClick={() => void onPasskey()}
                          disabled={loading || lockedFor > 0}
                          data-testid="passkey-btn"
                        >
                          {t('auth.usePasskey')}
                        </Button>
                      )}
                      {oauthList.map((p) => (
                        <Button
                          key={p.id}
                          block
                          size="large"
                          href={oauthStartUrl(p.id, redirectTarget)}
                          icon={<ProviderIcon id={p.id} />}
                          data-testid={`oauth-${p.id}`}
                        >
                          {t('auth.continueWith', { name: p.name || p.id })}
                        </Button>
                      ))}
                    </div>
                  </>
                )}

                <div className="auth-footer">
                  {config.registration !== false && (
                    <>
                      <span>{t('auth.noAccount')}</span> <Link to="/register">{t('auth.createOne')}</Link>
                    </>
                  )}
                  <div className="auth-footer__links">
                    <Link to="/pricing">{t('auth.pricing')}</Link>
                    <span aria-hidden> · </span>
                    <Link to="/docs">{t('auth.docs')}</Link>
                  </div>
                </div>
              </>
            )}
          </div>
          {showQr && <QrLoginPanel onApproved={(r) => finish(completeLogin(r))} />}
        </div>
      </main>
    </>
  )
}
