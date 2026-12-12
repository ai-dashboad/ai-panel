import { useState } from 'react'
import { Alert, Button, Form, Input, message } from 'antd'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { authApi } from '@/api/auth'
import { useI18n } from '@/i18n/useI18n'
import { describeError } from './authHelpers'
import AuthCardLayout from './components/AuthCardLayout'
import './auth.scss'

/** Same client-side minimum as registration. */
const MIN_PASSWORD = 6

export default function ResetPasswordPage() {
  const { t } = useI18n(['auth', 'common'])
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const onFinish = async (v: { newPassword: string }) => {
    setLoading(true)
    setError(null)
    try {
      await authApi.resetPassword({ token, newPassword: v.newPassword })
      message.success(t('auth.resetOk'))
      navigate('/login', { replace: true })
    } catch (e) {
      const info = describeError(e)
      if (info.code === 400) setError(t('auth.resetInvalidToken'))
      else if (info.code === 429) setError(t('auth.tooManyAttemptsNoTime'))
      else setError(t('auth.resetFail'))
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthCardLayout
      testId="reset-page"
      title={t('auth.resetTitle')}
      subtitle={token ? t('auth.resetHint') : undefined}
      footer={<Link to="/login">{t('auth.backToSignIn')}</Link>}
    >
      {!token ? (
        <Alert type="error" showIcon role="alert" data-testid="reset-missing" title={t('auth.resetMissingToken')} />
      ) : (
        <>
          {error && (
            <Alert className="auth-alert" type="error" showIcon role="alert" data-testid="reset-error" title={error} />
          )}
          <Form layout="vertical" size="large" requiredMark={false} onFinish={(v) => void onFinish(v)}>
            <Form.Item
              label={t('auth.newPassword')}
              name="newPassword"
              rules={[
                { required: true, message: t('auth.passwordRequired') },
                { min: MIN_PASSWORD, message: t('auth.passwordMin') },
              ]}
            >
              <Input.Password autoComplete="new-password" autoFocus />
            </Form.Item>
            <Form.Item
              label={t('auth.confirmPassword')}
              name="confirmPassword"
              dependencies={['newPassword']}
              rules={[
                { required: true, message: t('auth.confirmPasswordRequired') },
                ({ getFieldValue }) => ({
                  validator(_, value) {
                    if (!value || getFieldValue('newPassword') === value) return Promise.resolve()
                    return Promise.reject(new Error(t('auth.passwordMismatch')))
                  },
                }),
              ]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
            <Button type="primary" htmlType="submit" block loading={loading}>
              {t('auth.resetSubmit')}
            </Button>
          </Form>
        </>
      )}
    </AuthCardLayout>
  )
}
