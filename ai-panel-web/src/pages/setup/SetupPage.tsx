import { Button, Card, Steps, Typography, message } from 'antd'
import { useNavigate } from 'react-router-dom'

export default function SetupPage() {
  const navigate = useNavigate()

  const finish = () => {
    localStorage.setItem('setupComplete', '1')
    message.success('Setup complete')
    navigate('/dashboard')
  }

  return (
    <div style={{ maxWidth: 720, margin: '48px auto', padding: 24 }}>
      <Card>
        <Typography.Title level={3}>Welcome to AI Panel</Typography.Title>
        <Typography.Paragraph type="secondary">
          Quick first-run checklist. You can configure providers and keys anytime from the console.
        </Typography.Paragraph>
        <Steps
          direction="vertical"
          current={2}
          items={[
            { title: 'Account ready', description: 'You are signed in' },
            { title: 'Create an API key', description: 'Use API Keys page for Claude Code / Cursor' },
            { title: 'Add upstream providers', description: 'Admin → Providers (optional now)' },
          ]}
        />
        <Button type="primary" style={{ marginTop: 24 }} onClick={finish}>
          Enter console
        </Button>
      </Card>
    </div>
  )
}
