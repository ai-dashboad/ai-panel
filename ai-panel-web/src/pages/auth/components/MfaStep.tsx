import { useEffect, useRef, useState } from 'react'
import { Alert, Button, Input, type InputRef } from 'antd'
import { ArrowLeftOutlined, SafetyCertificateOutlined } from '@ant-design/icons'
import { useI18n } from '@/i18n/useI18n'

export const MFA_CODE_LENGTH = 6

interface Props {
  mode: 'totp' | 'recovery'
  canRecovery: boolean
  loading: boolean
  /** Localized error to show, if any. */
  error: string | null
  /** Seconds left of a rate-limit lock (0 = none). */
  lockedFor: number
  onSubmit: (value: string) => void
  onToggleMode: () => void
  onBack: () => void
}

export default function MfaStep({
  mode,
  canRecovery,
  loading,
  error,
  lockedFor,
  onSubmit,
  onToggleMode,
  onBack,
}: Props) {
  const { t } = useI18n(['auth'])
  const [value, setValue] = useState('')
  const inputRef = useRef<InputRef>(null)
  const isTotp = mode === 'totp'

  // The parent remounts this step (via `key`) to clear the field; focus it once it is enabled again.
  useEffect(() => {
    if (!loading) inputRef.current?.focus()
  }, [loading])

  const submit = (v: string) => {
    if (loading || lockedFor > 0 || !v) return
    onSubmit(v)
  }

  return (
    <div className="auth-mfa" data-testid="mfa-step">
      <div className="auth-mfa__icon" aria-hidden>
        <SafetyCertificateOutlined />
      </div>
      <h1 className="auth-title">{isTotp ? t('auth.mfaTitle') : t('auth.recoveryTitle')}</h1>
      <p className="auth-subtitle">{isTotp ? t('auth.mfaHint') : t('auth.recoveryHint')}</p>

      {error && <Alert className="auth-alert" type="error" showIcon role="alert" title={error} />}
      {lockedFor > 0 && (
        <Alert
          className="auth-alert"
          type="warning"
          showIcon
          role="alert"
          data-testid="lock-alert"
          title={t('auth.tooManyAttempts', { seconds: lockedFor })}
        />
      )}

      <form
        onSubmit={(e) => {
          e.preventDefault()
          submit(isTotp ? value : value.trim())
        }}
      >
        <div className="auth-field">
          <label htmlFor="mfa-input">{isTotp ? t('auth.mfaCode') : t('auth.recoveryCode')}</label>
          {isTotp ? (
            <Input
              id="mfa-input"
              ref={inputRef}
              size="large"
              className="auth-code-input"
              inputMode="numeric"
              pattern="[0-9]*"
              autoComplete="one-time-code"
              maxLength={MFA_CODE_LENGTH}
              placeholder="000000"
              autoFocus
              value={value}
              disabled={loading}
              onChange={(e) => {
                const digits = e.target.value.replace(/\D/g, '').slice(0, MFA_CODE_LENGTH)
                setValue(digits)
                if (digits.length === MFA_CODE_LENGTH) submit(digits)
              }}
            />
          ) : (
            <Input
              id="mfa-input"
              ref={inputRef}
              size="large"
              className="auth-code-input auth-code-input--text"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              placeholder="xxxxx-xxxxx"
              autoFocus
              value={value}
              disabled={loading}
              onChange={(e) => setValue(e.target.value)}
            />
          )}
        </div>
        <Button
          type="primary"
          htmlType="submit"
          size="large"
          block
          loading={loading}
          disabled={lockedFor > 0 || (isTotp ? value.length < MFA_CODE_LENGTH : !value.trim())}
        >
          {t('auth.mfaVerify')}
        </Button>
      </form>

      <div className="auth-mfa__links">
        {canRecovery && (
          <Button type="link" onClick={onToggleMode} data-testid="mfa-toggle">
            {isTotp ? t('auth.mfaUseRecovery') : t('auth.mfaUseTotp')}
          </Button>
        )}
        <Button type="link" icon={<ArrowLeftOutlined />} onClick={onBack}>
          {t('auth.backToSignIn')}
        </Button>
      </div>
    </div>
  )
}
