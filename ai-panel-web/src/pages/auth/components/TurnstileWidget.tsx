import { useEffect, useRef, useState } from 'react'
import { Button } from 'antd'
import { loadTurnstile } from '@/lib/turnstile'
import { useI18n } from '@/i18n/useI18n'

interface Props {
  siteKey: string
  onToken: (token: string) => void
  onExpire?: () => void
  /** Bump to reset the widget (e.g. after the token was consumed by a failed attempt). */
  resetKey?: number
}

export default function TurnstileWidget({ siteKey, onToken, onExpire, resetKey = 0 }: Props) {
  const { t } = useI18n(['auth'])
  const hostRef = useRef<HTMLDivElement>(null)
  const widgetRef = useRef<string | null>(null)
  const cbRef = useRef({ onToken, onExpire })
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    cbRef.current = { onToken, onExpire }
  })

  useEffect(() => {
    let cancelled = false
    loadTurnstile()
      .then((api) => {
        if (cancelled || !hostRef.current) return
        widgetRef.current = api.render(hostRef.current, {
          sitekey: siteKey,
          theme: 'auto',
          callback: (token) => cbRef.current.onToken(token),
          'expired-callback': () => cbRef.current.onExpire?.(),
          'error-callback': () => setFailed(true),
        })
      })
      .catch(() => {
        if (!cancelled) setFailed(true)
      })
    return () => {
      cancelled = true
      if (widgetRef.current && window.turnstile) {
        try {
          window.turnstile.remove(widgetRef.current)
        } catch {
          // widget already gone
        }
      }
      widgetRef.current = null
    }
  }, [siteKey, attempt])

  useEffect(() => {
    if (resetKey > 0 && widgetRef.current && window.turnstile) {
      try {
        window.turnstile.reset(widgetRef.current)
      } catch {
        // ignore
      }
    }
  }, [resetKey])

  return (
    <div className="auth-captcha" data-testid="turnstile">
      <div ref={hostRef} />
      {failed && (
        <div className="auth-captcha__error" role="alert">
          <span>{t('auth.captchaLoadFail')}</span>
          <Button
            size="small"
            onClick={() => {
              setFailed(false)
              setAttempt((n) => n + 1)
            }}
          >
            {t('auth.captchaReload')}
          </Button>
        </div>
      )}
    </div>
  )
}
