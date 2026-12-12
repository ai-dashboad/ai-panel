import { useEffect, useRef, useState } from 'react'
import { Button } from 'antd'
import { CheckCircleOutlined, LoadingOutlined, MobileOutlined, ReloadOutlined } from '@ant-design/icons'
import QrCode from '@/components/QrCode'
import { authApi } from '@/api/auth'
import { ApiError } from '@/api/request'
import { useI18n } from '@/i18n/useI18n'
import type { LoginResult, QrCreateResponse, QrDevice } from '@/types/auth'

export const QR_POLL_MS = 2000

type Phase = 'loading' | 'pending' | 'scanned' | 'denied' | 'expired' | 'error'

interface Props {
  onApproved: (result: LoginResult) => void
}

/**
 * Right-hand "sign in with QR code" panel. Creates a code, polls its status every 2 s and hands the
 * resulting session to `onApproved`. Unmounting (narrow screen, MFA step) stops all network activity.
 */
export default function QrLoginPanel({ onApproved }: Props) {
  const { t } = useI18n(['auth'])
  const [phase, setPhase] = useState<Phase>('loading')
  const [qrUrl, setQrUrl] = useState('')
  const [device, setDevice] = useState<QrDevice | undefined>()
  const [generation, setGeneration] = useState(0)
  const approvedRef = useRef(onApproved)
  // One create request per generation, even if the effect re-runs (React StrictMode remount in dev).
  const createRef = useRef<{ gen: number; p: Promise<QrCreateResponse> } | null>(null)

  useEffect(() => {
    approvedRef.current = onApproved
  })

  useEffect(() => {
    let cancelled = false
    let timer: ReturnType<typeof setTimeout> | undefined

    const run = async () => {
      let code: string
      let pollToken: string
      let expiresAt = 0
      try {
        if (createRef.current?.gen !== generation) {
          createRef.current = { gen: generation, p: authApi.qrCreate().then((r) => r.data) }
        }
        const created = await createRef.current.p
        if (cancelled) return
        code = created.code
        pollToken = created.pollToken
        expiresAt = Date.parse(created.expiresAt) || 0
        setQrUrl(created.qrUrl)
        setPhase('pending')
      } catch {
        if (!cancelled) setPhase('error')
        return
      }

      const tick = async () => {
        if (cancelled) return
        if (expiresAt && Date.now() > expiresAt + 5000) {
          setPhase('expired')
          return
        }
        try {
          const res = await authApi.qrStatus(code, pollToken)
          if (cancelled) return
          const data = res.data
          switch (data.state) {
            case 'approved': {
              const result = data as Partial<LoginResult>
              if (result.token || result.accessToken) {
                approvedRef.current(result as LoginResult)
              } else {
                setPhase('error')
              }
              return
            }
            case 'denied':
            case 'expired':
              setPhase(data.state)
              return
            case 'scanned':
              setPhase('scanned')
              setDevice(data.device)
              break
            default:
              setPhase('pending')
          }
        } catch (e) {
          if (cancelled) return
          // A definite server answer (bad/consumed code) ends this code; transport errors just retry.
          if (e instanceof ApiError && e.code >= 400 && e.code < 500 && e.code !== 429) {
            setPhase('expired')
            return
          }
        }
        timer = setTimeout(tick, QR_POLL_MS)
      }
      timer = setTimeout(tick, QR_POLL_MS)
    }
    void run()

    return () => {
      cancelled = true
      if (timer) clearTimeout(timer)
    }
  }, [generation])

  const refresh = () => {
    setPhase('loading')
    setDevice(undefined)
    setGeneration((n) => n + 1)
  }
  const terminal = phase === 'denied' || phase === 'expired' || phase === 'error'

  return (
    <section className="auth-qr" aria-labelledby="auth-qr-title" data-testid="qr-panel" data-state={phase}>
      <div className="auth-qr__code">
        {phase === 'loading' && (
          <div className="auth-qr__placeholder" role="status" aria-label={t('auth.qrLoading')}>
            <LoadingOutlined />
          </div>
        )}
        {(phase === 'pending' || terminal) && qrUrl && phase !== 'error' && (
          <div className={`auth-qr__frame ${terminal ? 'is-dim' : ''}`}>
            <QrCode value={qrUrl} label={t('auth.qrAlt')} />
          </div>
        )}
        {phase === 'scanned' && (
          <div className="auth-qr__placeholder is-ok" data-testid="qr-scanned">
            <CheckCircleOutlined aria-hidden />
          </div>
        )}
        {phase === 'error' && <div className="auth-qr__placeholder" aria-hidden />}
        {terminal && (
          <div className="auth-qr__overlay">
            <Button type="primary" icon={<ReloadOutlined />} onClick={refresh} data-testid="qr-refresh">
              {t('auth.qrRefresh')}
            </Button>
          </div>
        )}
      </div>
      <h2 id="auth-qr-title" className="auth-qr__title">
        {phase === 'scanned' ? t('auth.qrScannedTitle') : t('auth.qrTitle')}
      </h2>
      <p className="auth-qr__hint" role="status" aria-live="polite">
        {phase === 'scanned' && (
          <>
            <MobileOutlined aria-hidden />{' '}
            {t('auth.qrScannedHint')}
            {device && (device.browser || device.os) && (
              <span className="auth-qr__device">
                {' '}
                ({[device.browser, device.os].filter(Boolean).join(' · ')})
              </span>
            )}
          </>
        )}
        {phase === 'denied' && t('auth.qrDenied')}
        {phase === 'expired' && t('auth.qrExpired')}
        {phase === 'error' && t('auth.qrFail')}
        {(phase === 'pending' || phase === 'loading') && t('auth.qrHint')}
      </p>
    </section>
  )
}
