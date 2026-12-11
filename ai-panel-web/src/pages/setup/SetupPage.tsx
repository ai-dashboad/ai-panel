import { Button, Card, Steps, Typography, message } from 'antd'
import { useNavigate } from 'react-router-dom'
import { useI18n } from '@/i18n/useI18n'

export default function SetupPage() {
  const navigate = useNavigate()
  const { t } = useI18n(['setup', 'common'])

  const finish = (to: string) => {
    localStorage.setItem('setupComplete', '1')
    message.success(t('setup.ready'))
    navigate(to)
  }

  return (
    <div style={{ maxWidth: 720, margin: '48px auto', padding: 24 }}>
      <Card>
        <Typography.Title level={3}>{t('setup.title')}</Typography.Title>
        <Typography.Paragraph type="secondary">{t('setup.hint')}</Typography.Paragraph>
        <Steps
          direction="vertical"
          current={0}
          items={[
            { title: t('setup.step1'), description: t('setup.step1Desc') },
            { title: t('setup.step2'), description: t('setup.step2Desc') },
            { title: t('setup.step3'), description: t('setup.step3Desc') },
          ]}
        />
        <div style={{ marginTop: 24, display: 'flex', gap: 12, flexWrap: 'wrap' }}>
          <Button type="primary" onClick={() => finish('/api-keys')}>
            {t('setup.goKeys')}
          </Button>
          <Button onClick={() => finish('/dashboard')}>{t('setup.goConsole')}</Button>
        </div>
      </Card>
    </div>
  )
}
