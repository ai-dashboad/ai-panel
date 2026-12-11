import { Button, Result } from 'antd'
import { useNavigate } from 'react-router-dom'
import { useI18n } from '@/i18n/useI18n'

export default function NotFoundPage() {
  const navigate = useNavigate()
  const { t } = useI18n(['error', 'common'])
  return (
    <Result
      status="404"
      title={t('error.notFoundTitle')}
      subTitle={t('error.notFoundSub')}
      extra={
        <Button type="primary" onClick={() => navigate('/dashboard')}>
          {t('error.backHome')}
        </Button>
      }
    />
  )
}
