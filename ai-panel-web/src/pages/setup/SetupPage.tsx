import { Button, Steps, message } from 'antd'
import { useNavigate } from 'react-router-dom'
import AuthCardLayout from '@/pages/auth/components/AuthCardLayout'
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
    <AuthCardLayout title={t('setup.title')} subtitle={t('setup.hint')} testId="setup-page" wide>
      <Steps
        orientation="vertical"
        current={0}
        items={[
          { title: t('setup.step1'), content: t('setup.step1Desc') },
          { title: t('setup.step2'), content: t('setup.step2Desc') },
          { title: t('setup.step3'), content: t('setup.step3Desc') },
        ]}
      />
      <div className="auth-actions auth-actions--start">
        <Button type="primary" size="large" onClick={() => finish('/api-keys')}>
          {t('setup.goKeys')}
        </Button>
        <Button size="large" onClick={() => finish('/dashboard')}>
          {t('setup.goConsole')}
        </Button>
      </div>
    </AuthCardLayout>
  )
}
