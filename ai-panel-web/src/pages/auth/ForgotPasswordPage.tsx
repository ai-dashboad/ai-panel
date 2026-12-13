import { useEffect, useState } from 'react'
import { Alert, Button, Form, Input, Typography } from 'antd'
import { Link } from 'react-router-dom'
import { authApi } from '@/api/auth'
import { useI18n } from '@/i18n/useI18n'
import { describeError } from './authHelpers'
import { useAuthConfig } from './useAuthConfig'
import AuthCardLayout from './components/AuthCardLayout'
import TurnstileWidget from './components/TurnstileWidget'
import './auth.scss'

export default function ForgotPasswordPage() {
  const { t } = useI18n(['auth', 'common'])
  const { config, loaded } = useAuthConfig()
  const [form] = Form.useForm<{ email: string }>()
  const [loading, setLoading] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [captchaRequired, setCaptchaRequired] = useState(false)
  const [captchaReset, setCaptchaReset] = useState(0)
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

  const send = async (email: string, captchaToken?: string) => {
    setLoading(true)
    setError(null)
    try {
      await authApi.forgotPassword({ email, ...(captchaToken ? { captchaToken } : {}) })
      setSent(true)
    } catch (e) {
      const info = describeError(e)
      if (captchaToken) setCaptchaReset((n) => n + 1)
      if (info.code === 429) setLockUntil(Date.now() + (info.retryAfter ?? 60) * 1000)
      else if (info.captchaRequired) setCaptchaRequired(true)
      else if (info.code === 503) setError(t('auth.forgotUnavailable'))
      else setError(t('auth.forgotFail'))
    } finally {
      setLoading(false)
    }
  }

  // No mailer / public URL on this server: a form that can never succeed is a dead end, so say what to do.
  if (loaded && !config.passwordReset) {
    return (
      <AuthCardLayout
        testId="forgot-page"
        title={t('auth.forgotTitle')}
        footer={<Link to="/login">{t('auth.backToSignIn')}</Link>}
      >
        <Alert
          type="info"
          showIcon
          role="status"
          data-testid="forgot-admin-help"
          title={t('auth.forgotHelpTitle')}
          description={
            <div>
              <p>{t('auth.forgotHelpUser')}</p>
              <p>{t('auth.forgotHelpAdmin')}</p>
              <Typography.Paragraph copyable={{ text: 'ai-panel passwd admin' }} code>
                ai-panel passwd admin
              </Typography.Paragraph>
              <p>{t('auth.forgotHelpMfa')}</p>
              <Typography.Paragraph copyable={{ text: 'ai-panel passwd admin --reset-mfa' }} code>
                ai-panel passwd admin --reset-mfa
              </Typography.Paragraph>
            </div>
          }
        />
      </AuthCardLayout>
    )
  }

  return (
    <AuthCardLayout
      testId="forgot-page"
      title={t('auth.forgotTitle')}
      subtitle={sent ? undefined : t('auth.forgotHint')}
      footer={<Link to="/login">{t('auth.backToSignIn')}</Link>}
    >
      {sent ? (
        <Alert
          type="success"
          showIcon
          role="status"
          data-testid="forgot-sent"
          title={t('auth.forgotSent')}
        />
      ) : (
        <>
          {error && <Alert className="auth-alert" type="error" showIcon role="alert" title={error} />}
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
          <Form
            form={form}
            layout="vertical"
            size="large"
            requiredMark={false}
            onFinish={(v) => {
              if (captchaRequired) {
                setError(t('auth.captchaHint'))
                return
              }
              void send(v.email.trim())
            }}
          >
            <Form.Item
              label={t('auth.email')}
              name="email"
              rules={[
                { required: true, message: t('auth.emailRequired') },
                { type: 'email', message: t('auth.emailInvalid') },
              ]}
            >
              <Input autoComplete="email" autoFocus placeholder={t('auth.emailPh')} />
            </Form.Item>
            {captchaRequired && config.captcha?.siteKey && (
              <TurnstileWidget
                siteKey={config.captcha.siteKey}
                resetKey={captchaReset}
                onToken={(token) => {
                  const email = (form.getFieldValue('email') as string | undefined)?.trim()
                  if (email && !loading) void send(email, token)
                }}
              />
            )}
            <Button type="primary" htmlType="submit" block loading={loading} disabled={lockedFor > 0}>
              {t('auth.forgotSubmit')}
            </Button>
          </Form>
        </>
      )}
    </AuthCardLayout>
  )
}
