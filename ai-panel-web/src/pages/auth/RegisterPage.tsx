import { useState } from 'react'
import { Button, Card, Form, Input, Typography, message } from 'antd'
import { Link, useNavigate } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import './auth.scss'

export default function RegisterPage() {
  const navigate = useNavigate()
  const register = useUserStore((s) => s.register)
  const [loading, setLoading] = useState(false)

  const onFinish = async (values: { username: string; email: string; password: string }) => {
    setLoading(true)
    try {
      await register(values)
      message.success('Registered — please sign in')
      navigate('/login')
    } catch (e: unknown) {
      message.error(e instanceof Error ? e.message : 'Register failed')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="auth-page">
      <Card className="auth-card">
        <div className="auth-header">
          <Typography.Title level={2}>Create account</Typography.Title>
          <Typography.Paragraph type="secondary">Join AI Gateway</Typography.Paragraph>
        </div>
        <Form layout="vertical" onFinish={onFinish} size="large">
          <Form.Item name="username" label="Username" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="email" label="Email" rules={[{ required: true, type: 'email' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="password" label="Password" rules={[{ required: true, min: 6 }]}>
            <Input.Password />
          </Form.Item>
          <Button type="primary" htmlType="submit" block loading={loading}>
            Register
          </Button>
        </Form>
        <div className="auth-footer">
          <span>Already have an account?</span> <Link to="/login">Sign in</Link>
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
