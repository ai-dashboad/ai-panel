import { useEffect, useState } from 'react'
import { Button, Form, Input, message } from 'antd'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import { useAuthConfig } from './useAuthConfig'
import AuthChrome from './components/AuthChrome'
import './auth.scss'

export default function RegisterPage() {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const register = useUserStore((s) => s.register)
  const { t } = useI18n(['auth', 'common'])
  const { config, loaded } = useAuthConfig()
  const [loading, setLoading] = useState(false)
  const [form] = Form.useForm()

  const inviteRequired = !!config?.inviteRequired
  const closed = config?.registrationMode === 'closed' || config?.registration === false

  useEffect(() => {
    const code = params.get('invite') || params.get('code') || ''
    if (code) form.setFieldsValue({ inviteCode: code })
  }, [params, form])

  useEffect(() => {
    if (loaded && closed) {
      message.warning(t('auth.registerClosed'))
      navigate('/login', { replace: true })
    }
  }, [loaded, closed, navigate, t])

  const onFinish = async (values: {
    username: string
    email: string
    password: string
    inviteCode?: string
  }) => {
    setLoading(true)
    try {
      await register({
        username: values.username,
        email: values.email,
        password: values.password,
        inviteCode: values.inviteCode?.trim() || undefined,
      })
      message.success(t('auth.registerOk'))
      navigate('/login')
    } catch (e: unknown) {
      message.error(e instanceof Error ? e.message : t('auth.registerFail'))
    } finally {
      setLoading(false)
    }
  }

  if (!loaded || closed) {
    return null
  }

  return (
    <main className="auth-page">
      <AuthChrome />
      <div className="auth-shell auth-shell--single">
        <div className="auth-main">
          <h1 className="auth-title">{t('auth.createAccount')}</h1>
          <p className="auth-subtitle">{t('auth.registerHint')}</p>
          <Form form={form} layout="vertical" onFinish={onFinish} size="large">
            <Form.Item name="username" label={t('auth.username')} rules={[{ required: true }]}>
              <Input />
            </Form.Item>
            <Form.Item name="email" label={t('auth.email')} rules={[{ required: true, type: 'email' }]}>
              <Input />
            </Form.Item>
            <Form.Item
              name="password"
              label={t('auth.password')}
              rules={[{ required: true, min: 6, message: t('auth.passwordMin') }]}
            >
              <Input.Password />
            </Form.Item>
            <Form.Item
              name="inviteCode"
              label={t('auth.inviteCode')}
              rules={inviteRequired ? [{ required: true, message: t('auth.inviteRequired') }] : undefined}
              extra={inviteRequired ? t('auth.inviteRequired') : t('auth.inviteOptional')}
            >
              <Input autoComplete="off" data-testid="register-invite" />
            </Form.Item>
            <Button type="primary" htmlType="submit" block loading={loading}>
              {t('auth.register')}
            </Button>
          </Form>
          <div className="auth-footer">
            <span>{t('auth.haveAccount')}</span> <Link to="/login">{t('auth.signInLink')}</Link>
          </div>
        </div>
      </div>
    </main>
  )
}
