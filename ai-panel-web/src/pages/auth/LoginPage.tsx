import { useEffect, useState } from 'react'
import { Button, Card, Form, Input, Typography, message } from 'antd'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import DemoBanner from '@/components/DemoBanner'
import { useDemoStore, useIsDemo } from '@/stores/demo'
import './auth.scss'

export default function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const login = useUserStore((s) => s.login)
  const { t } = useI18n(['auth', 'common', 'demo'])
  const [loading, setLoading] = useState(false)
  const [form] = Form.useForm<{ usernameOrEmail: string; password: string }>()
  const isDemo = useIsDemo()
  const demoInfo = useDemoStore((s) => s.info)
  const loadMode = useDemoStore((s) => s.load)
  const demoUser = demoInfo.demoUsername || 'demo'
  const demoPass = demoInfo.demoPassword || 'demo123'

  useEffect(() => {
    void loadMode()
  }, [loadMode])

  useEffect(() => {
    if (isDemo) form.setFieldsValue({ usernameOrEmail: demoUser, password: demoPass })
  }, [isDemo, demoUser, demoPass, form])

  const onFinish = async (values: { usernameOrEmail: string; password: string }) => {
    setLoading(true)
    try {
      await login(values)
      if (isDemo) localStorage.setItem('setupComplete', '1')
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
    <>
    <DemoBanner />
    <div className="auth-page">
      <Card className="auth-card">
        <div className="auth-header">
          <Typography.Title level={2}>{t('auth.brand')}</Typography.Title>
          <Typography.Paragraph type="secondary">{t('auth.signInHint')}</Typography.Paragraph>
        </div>
        {isDemo && (
          <div className="demo-login" data-testid="demo-login">
            <Typography.Title level={4} style={{ margin: 0 }}>
              {t('demo.login.title')}
            </Typography.Title>
            <Typography.Paragraph type="secondary" style={{ margin: '4px 0 12px' }}>
              {t('demo.login.desc')}
            </Typography.Paragraph>
            <Button
              type="primary"
              block
              size="large"
              loading={loading}
              data-testid="enter-demo"
              onClick={() => void onFinish({ usernameOrEmail: demoUser, password: demoPass })}
            >
              {loading ? t('demo.login.entering') : t('demo.login.enter')}
            </Button>
            <div className="demo-login__creds">
              {t('demo.login.creds')}: <code>{demoUser}</code> / <code>{demoPass}</code>
            </div>
            <div className="demo-login__or">{t('demo.login.or')}</div>
          </div>
        )}
        <Form form={form} layout="vertical" onFinish={onFinish} size="large">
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
    </>
  )
}
