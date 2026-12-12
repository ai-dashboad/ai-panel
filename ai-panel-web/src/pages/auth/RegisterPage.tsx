import { useState } from 'react'
import { Button, Form, Input, message } from 'antd'
import { Link, useNavigate } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import AuthChrome from './components/AuthChrome'
import './auth.scss'

export default function RegisterPage() {
  const navigate = useNavigate()
  const register = useUserStore((s) => s.register)
  const { t } = useI18n(['auth', 'common'])
  const [loading, setLoading] = useState(false)

  const onFinish = async (values: { username: string; email: string; password: string }) => {
    setLoading(true)
    try {
      await register(values)
      message.success(t('auth.registerOk'))
      navigate('/login')
    } catch (e: unknown) {
      message.error(e instanceof Error ? e.message : t('auth.registerFail'))
    } finally {
      setLoading(false)
    }
  }

  return (
    <main className="auth-page">
      <AuthChrome />
      <div className="auth-shell auth-shell--single">
        <div className="auth-main">
        <h1 className="auth-title">{t('auth.createAccount')}</h1>
        <p className="auth-subtitle">{t('auth.registerHint')}</p>
        <Form layout="vertical" onFinish={onFinish} size="large">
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
