import { useState } from 'react'
import { Button, Card, Form, Input, Typography, message } from 'antd'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import './auth.scss'

export default function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const login = useUserStore((s) => s.login)
  const { t } = useI18n(['auth', 'common'])
  const [loading, setLoading] = useState(false)

  const onFinish = async (values: { usernameOrEmail: string; password: string }) => {
    setLoading(true)
    try {
      await login(values)
      message.success(t('auth.loginOk'))
      const from = (location.state as { from?: string } | null)?.from
      navigate(from || '/dashboard')
    } catch (e: unknown) {
      message.error(e instanceof Error ? e.message : t('auth.loginFail'))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="auth-page">
      <Card className="auth-card">
        <div className="auth-header">
          <Typography.Title level={2}>{t('auth.brand')}</Typography.Title>
          <Typography.Paragraph type="secondary">{t('auth.signInHint')}</Typography.Paragraph>
        </div>
        <Form layout="vertical" onFinish={onFinish} size="large">
          <Form.Item
            label={t('auth.usernameOrEmail')}
            name="usernameOrEmail"
            rules={[{ required: true, message: t('auth.usernameOrEmailRequired') }]}
          >
            <Input placeholder={t('auth.usernameOrEmailPh')} />
          </Form.Item>
          <Form.Item
            label={t('auth.password')}
            name="password"
            rules={[
              { required: true, message: t('auth.passwordRequired') },
              { min: 6, message: t('auth.passwordMin') },
            ]}
          >
            <Input.Password placeholder={t('auth.passwordPh')} />
          </Form.Item>
          <Button type="primary" htmlType="submit" block loading={loading}>
            {t('auth.signIn')}
          </Button>
        </Form>
        <div className="auth-footer">
          <span>{t('auth.noAccount')}</span> <Link to="/register">{t('auth.createOne')}</Link>
          <div style={{ marginTop: 12 }}>
            <Link to="/pricing">{t('auth.pricing')}</Link>
            <span style={{ margin: '0 8px', color: 'var(--dc-text-muted)' }}>·</span>
            <Link to="/docs">{t('auth.docs')}</Link>
          </div>
        </div>
      </Card>
    </div>
  )
}
