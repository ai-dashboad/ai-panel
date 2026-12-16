import { useEffect, useState } from 'react'
import { Alert, Button, Steps, Tag, message } from 'antd'
import { CheckCircleFilled, CloseCircleFilled } from '@ant-design/icons'
import { useNavigate } from 'react-router-dom'
import AuthCardLayout from '@/pages/auth/components/AuthCardLayout'
import { useI18n } from '@/i18n/useI18n'
import { useUserStore } from '@/stores/user'
import { billingApi } from '@/api/billing'
import { systemSettingsApi } from '@/api/systemSettings'
import { apiKeyApi } from '@/api/apiKey'
import { providerApi } from '@/api/provider'

type Check = { id: string; ok: boolean; label: string; href?: string }

export default function SetupPage() {
  const navigate = useNavigate()
  const { t } = useI18n(['setup', 'common'])
  const isAdmin = useUserStore((s) => s.userInfo?.role === 'admin')
  const [checks, setChecks] = useState<Check[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let cancelled = false
    ;(async () => {
      setLoading(true)
      const next: Check[] = []
      try {
        const keys = await apiKeyApi.listKeys()
        next.push({
          id: 'keys',
          ok: (keys.data?.list?.length ?? 0) > 0,
          label: t('setup.checkKeys'),
          href: '/api-keys',
        })
      } catch {
        next.push({ id: 'keys', ok: false, label: t('setup.checkKeys'), href: '/api-keys' })
      }
      try {
        const bal = await billingApi.balance()
        const available = bal.data.availableBalance ?? bal.data.balance ?? 0
        next.push({
          id: 'balance',
          ok: available > 0,
          label: t('setup.checkBalance'),
          href: '/recharge',
        })
      } catch {
        next.push({ id: 'balance', ok: false, label: t('setup.checkBalance'), href: '/recharge' })
      }
      if (isAdmin) {
        try {
          const prov = await providerApi.listProviders()
          const enabled = (prov.data || []).filter((p) => p.enabled)
          next.push({
            id: 'providers',
            ok: enabled.length > 0,
            label: t('setup.checkProviders'),
            href: '/providers',
          })
        } catch {
          next.push({ id: 'providers', ok: false, label: t('setup.checkProviders'), href: '/providers' })
        }
        try {
          const sys = await systemSettingsApi.get()
          const url = sys.data.effective?.publicBaseUrl || ''
          next.push({
            id: 'publicUrl',
            ok: /^https?:\/\//i.test(url),
            label: t('setup.checkPublicUrl'),
            href: '/admin/system',
          })
        } catch {
          next.push({ id: 'publicUrl', ok: false, label: t('setup.checkPublicUrl'), href: '/admin/system' })
        }
      }
      if (!cancelled) {
        setChecks(next)
        setLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [isAdmin, t])

  const readyCount = checks.filter((c) => c.ok).length
  const allOk = checks.length > 0 && readyCount === checks.length
  const currentStep = allOk ? 2 : readyCount > 0 ? 1 : 0

  const finish = (to: string) => {
    localStorage.setItem('setupComplete', '1')
    message.success(t('setup.ready'))
    navigate(to)
  }

  return (
    <AuthCardLayout title={t('setup.title')} subtitle={t('setup.hint')} testId="setup-page" wide>
      <Steps
        orientation="vertical"
        current={currentStep}
        items={[
          { title: t('setup.step1'), description: t('setup.step1Desc') },
          { title: t('setup.step2'), description: t('setup.step2Desc') },
          { title: t('setup.step3'), description: t('setup.step3Desc') },
        ]}
      />

      <div style={{ marginTop: 24 }} data-testid="setup-checks">
        <h3 style={{ fontSize: 15, marginBottom: 12 }}>{t('setup.checksTitle')}</h3>
        {loading ? (
          <p>{t('common.loading')}</p>
        ) : (
          <ul style={{ listStyle: 'none', padding: 0, margin: 0 }}>
            {checks.map((c) => (
              <li
                key={c.id}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  marginBottom: 8,
                  cursor: c.href ? 'pointer' : 'default',
                }}
                onClick={() => c.href && navigate(c.href)}
              >
                {c.ok ? (
                  <CheckCircleFilled style={{ color: 'var(--dc-positive)' }} />
                ) : (
                  <CloseCircleFilled style={{ color: 'var(--dc-danger, #cf1322)' }} />
                )}
                <span>{c.label}</span>
                <Tag color={c.ok ? 'success' : 'warning'}>{c.ok ? 'OK' : 'TODO'}</Tag>
              </li>
            ))}
          </ul>
        )}
        {!loading && !allOk && (
          <Alert type="info" showIcon style={{ marginTop: 12 }} message={t('setup.checksHint')} />
        )}
      </div>

      <div className="auth-actions auth-actions--start" style={{ marginTop: 24 }}>
        <Button type="primary" size="large" onClick={() => finish('/api-keys')}>
          {t('setup.goKeys')}
        </Button>
        <Button size="large" onClick={() => finish('/dashboard')}>
          {t('setup.goConsole')}
        </Button>
        <Button size="large" type="link" onClick={() => finish('/connect')}>
          {t('setup.goConnect')}
        </Button>
      </div>
    </AuthCardLayout>
  )
}
