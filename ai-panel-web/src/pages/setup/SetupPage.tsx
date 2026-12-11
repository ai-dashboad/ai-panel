import { Button, Card, Steps, Typography, message } from 'antd'
import { useNavigate } from 'react-router-dom'

export default function SetupPage() {
  const navigate = useNavigate()

  const finish = (to: string) => {
    localStorage.setItem('setupComplete', '1')
    message.success('可以开始配置了')
    navigate(to)
  }

  return (
    <div style={{ maxWidth: 720, margin: '48px auto', padding: 24 }}>
      <Card>
        <Typography.Title level={3}>欢迎使用 AI Gateway</Typography.Title>
        <Typography.Paragraph type="secondary">
          先完成这三步，即可用本站 Key 接入 Claude Code / Cursor，无需再申请官方 API Key。
        </Typography.Paragraph>
        <Steps
          direction="vertical"
          current={0}
          items={[
            {
              title: '创建 API Key',
              description: '控制台可下载 Claude 配置、安装脚本，或一键复制 Cursor 设置',
            },
            {
              title: '（管理员）配置上游 Provider Key',
              description: 'Providers 页添加 OpenAI / Anthropic / DeepSeek 等上游密钥与余额',
            },
            {
              title: '开始调用',
              description: '用下载的配置打开 Claude Code 或 Cursor 即可编程',
            },
          ]}
        />
        <div style={{ marginTop: 24, display: 'flex', gap: 12, flexWrap: 'wrap' }}>
          <Button type="primary" onClick={() => finish('/api-keys')}>
            去创建 API Key
          </Button>
          <Button onClick={() => finish('/dashboard')}>进入控制台</Button>
        </div>
      </Card>
    </div>
  )
}
