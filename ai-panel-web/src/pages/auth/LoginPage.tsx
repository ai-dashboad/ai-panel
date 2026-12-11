import { useState } from 'react'
import { Button, Card, Form, Input, Typography, message } from 'antd'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import './auth.scss'

export default function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const login = useUserStore((s) => s.login)
  const [loading, setLoading] = useState(false)

  const onFinish = async (values: { usernameOrEmail: string; password: string }) => {
    setLoading(true)
    try {
      await login(values)
      message.success('Login successful')
      const from = (location.state as { from?: string } | null)?.from
      navigate(from || '/dashboard')
    } catch (e: unknown) {
      message.error(e instanceof Error ? e.message : 'Login failed')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="auth-page">
      <Card className="auth-card">
        <div className="auth-header">
          <Typography.Title level={2}>AI Gateway</Typography.Title>
          <Typography.Paragraph type="secondary">Sign in to your account</Typography.Paragraph>
        </div>
        <Form layout="vertical" onFinish={onFinish} size="large">
          <Form.Item
            label="Username or Email"
            name="usernameOrEmail"
            rules={[{ required: true, message: 'Please enter your username or email' }]}
          >
            <Input placeholder="Enter your username or email" />
          </Form.Item>
          <Form.Item
            label="Password"
            name="password"
            rules={[
              { required: true, message: 'Please enter your password' },
              { min: 6, message: 'Password must be at least 6 characters' },
            ]}
          >
            <Input.Password placeholder="Enter your password" />
          </Form.Item>
          <Button type="primary" htmlType="submit" block loading={loading}>
            Sign In
          </Button>
        </Form>
        <div className="auth-footer">
          <span>Don&apos;t have an account?</span> <Link to="/register">Create one</Link>
          <div style={{ marginTop: 12 }}>
            <Link to="/pricing">模型价格</Link>
            <span style={{ margin: '0 8px', color: '#cbd5e1' }}>·</span>
            <Link to="/docs">接入文档</Link>
          </div>
        </div>
      </Card>
    </div>
  )
}
