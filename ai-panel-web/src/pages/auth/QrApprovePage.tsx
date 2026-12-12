import { useEffect, useState } from 'react'
import { Alert, Button, Descriptions, Spin } from 'antd'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { authApi } from '@/api/auth'
import { useI18n } from '@/i18n/useI18n'
import { useUserStore } from '@/stores/user'
import type { QrDevice } from '@/types/auth'
import { describeError } from './authHelpers'
import AuthCardLayout from './components/AuthCardLayout'
import './auth.scss'

type Phase = 'loading' | 'ready' | 'invalid' | 'approved' | 'denied'

/** `/qr-login?code=` — the signed-in device that scanned a QR code approves or denies the request. */
export default function QrApprovePage() {
  const { t } = useI18n(['auth', 'demo'])
  const [params] = useSearchParams()
  const code = params.get('code') ?? ''
  const navigate = useNavigate()
  const location = useLocation()
  const logout = useUserStore((s) => s.logout)
  const [phase, setPhase] = useState<Phase>(code ? 'loading' : 'invalid')
  const [device, setDevice] = useState<QrDevice | undefined>()
  const [busy, setBusy] = useState<'approve' | 'deny' | null>(null)
  const [error, setError] = useState<string | null>(null)

  const expired = (e: unknown) => {
    // Session no longer valid: sign in again and come back to this exact request.
    if (describeError(e).code === 401) {
      logout()
      navigate('/login', { replace: true, state: { from: `${location.pathname}${location.search}` } })
      return true
    }
    return false
  }

  useEffect(() => {
    if (!code) return
    let cancelled = false
    authApi
      .qrScan(code)
      .then((res) => {
        if (cancelled) return
        setDevice(res.data.device)
        setPhase('ready')
      })
      .catch((e) => {
        if (cancelled || expired(e)) return
        setPhase('invalid')
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [code])

  const act = async (kind: 'approve' | 'deny') => {
    setBusy(kind)
    setError(null)
    try {
      await (kind === 'approve' ? authApi.qrApprove(code) : authApi.qrDeny(code))
      setPhase(kind === 'approve' ? 'approved' : 'denied')
    } catch (e) {
      if (expired(e)) return
      const info = describeError(e)
      if (info.demoReadOnly) setError(t('demo.readOnly.toast'))
      else if (info.code === 400 || info.code === 404 || info.code === 410) setPhase('invalid')
      else setError(t('auth.qrActionFail'))
    } finally {
      setBusy(null)
    }
  }

  const rows = [
    { key: 'browser', label: t('auth.qrDeviceBrowser'), value: device?.browser },
    { key: 'os', label: t('auth.qrDeviceOs'), value: device?.os },
    { key: 'ip', label: t('auth.qrDeviceIp'), value: device?.ip },
    {
      key: 'time',
      label: t('auth.qrDeviceTime'),
      value: device?.createdAt ? new Date(device.createdAt).toLocaleString() : undefined,
    },
  ].filter((r) => r.value)

  return (
    <AuthCardLayout
      testId="qr-approve-page"
      title={t('auth.qrApproveTitle')}
      subtitle={phase === 'ready' ? t('auth.qrApproveHint') : undefined}
      footer={<Link to="/dashboard">{t('auth.qrBackToConsole')}</Link>}
    >
      {phase === 'loading' && (
        <div className="auth-center" role="status">
          <Spin />
        </div>
      )}
      {phase === 'invalid' && (
        <Alert type="error" showIcon role="alert" data-testid="qr-invalid" title={t('auth.qrInvalid')} />
      )}
      {phase === 'approved' && (
        <Alert type="success" showIcon role="status" data-testid="qr-approved" title={t('auth.qrApproved')} />
      )}
      {phase === 'denied' && (
        <Alert type="info" showIcon role="status" data-testid="qr-denied" title={t('auth.qrDeniedDone')} />
      )}
      {phase === 'ready' && (
        <>
          {error && <Alert className="auth-alert" type="error" showIcon role="alert" title={error} />}
          <h2 className="auth-section-title">{t('auth.qrDeviceTitle')}</h2>
          <Descriptions
            size="small"
            column={1}
            bordered
            data-testid="qr-device"
            items={rows.map((r) => ({ key: r.key, label: r.label, children: r.value }))}
          />
          <p className="auth-warning">{t('auth.qrApproveWarning')}</p>
          <div className="auth-actions">
            <Button
              type="primary"
              size="large"
              loading={busy === 'approve'}
              disabled={busy !== null}
              onClick={() => void act('approve')}
              data-testid="qr-approve"
            >
              {t('auth.qrApprove')}
            </Button>
            <Button
              danger
              size="large"
              loading={busy === 'deny'}
              disabled={busy !== null}
              onClick={() => void act('deny')}
              data-testid="qr-deny"
            >
              {t('auth.qrDeny')}
            </Button>
          </div>
        </>
      )}
    </AuthCardLayout>
  )
}
