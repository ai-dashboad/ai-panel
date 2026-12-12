import { useState } from 'react'
import { Alert, Button, Card, Form, Input, Modal, Tag, message } from 'antd'
import { CopyOutlined } from '@ant-design/icons'
import QrCode from '@/components/QrCode'
import { authApi } from '@/api/auth'
import { useI18n } from '@/i18n/useI18n'
import { describeError } from '@/pages/auth/authHelpers'
import type { SecurityOverview, TotpSetupResponse } from '@/types/auth'
import RecoveryCodes from './RecoveryCodes'

type Flow = null | 'enable' | 'disable' | 'regen'
type Step = 'password' | 'scan' | 'codes'

interface Props {
  overview: SecurityOverview
  onChanged: () => void
  /** TOTP can be turned on only when the server advertises it. */
  canEnable: boolean
}

const CODE_LEN = 6

export default function TotpSection({ overview, onChanged, canEnable }: Props) {
  const { t } = useI18n(['security', 'common', 'demo'])
  const [flow, setFlow] = useState<Flow>(null)
  const [step, setStep] = useState<Step>('password')
  const [setup, setSetup] = useState<TotpSetupResponse | null>(null)
  const [codes, setCodes] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [form] = Form.useForm()

  const close = () => {
    setFlow(null)
    setStep('password')
    setSetup(null)
    setCodes([])
    setError(null)
  }

  const open = (f: Exclude<Flow, null>) => {
    close()
    setFlow(f)
  }

  const fail = (e: unknown, fallback: string) => {
    const info = describeError(e)
    if (info.demoReadOnly) setError(t('demo.readOnly.toast'))
    else if (info.code === 429) setError(t('security.tooMany'))
    else if (info.code === 401 || info.code === 400 || info.code === 403) setError(fallback)
    else setError(t('security.actionFail'))
  }

  const doSetup = async (v: { password?: string }) => {
    setBusy(true)
    setError(null)
    try {
      const res = await authApi.totpSetup(v.password ?? '')
      setSetup(res.data)
      setStep('scan')
    } catch (e) {
      fail(e, t('security.invalidPassword'))
    } finally {
      setBusy(false)
    }
  }

  const doEnable = async (v: { code: string }) => {
    setBusy(true)
    setError(null)
    try {
      const res = await authApi.totpEnable(v.code.trim())
      setCodes(res.data.recoveryCodes)
      setStep('codes')
    } catch (e) {
      fail(e, t('security.invalidCode'))
    } finally {
      setBusy(false)
    }
  }

  const doDisable = async (v: { password?: string; code: string }) => {
    setBusy(true)
    setError(null)
    try {
      await authApi.totpDisable({ password: v.password ?? '', code: v.code.trim() })
      message.success(t('security.totpDisabledOk'))
      close()
      onChanged()
    } catch (e) {
      fail(e, t('security.invalidCredentials'))
    } finally {
      setBusy(false)
    }
  }

  const doRegen = async (v: { password?: string; code: string }) => {
    setBusy(true)
    setError(null)
    try {
      const res = await authApi.regenerateRecoveryCodes({ password: v.password ?? '', code: v.code.trim() })
      setCodes(res.data.recoveryCodes)
      setStep('codes')
    } catch (e) {
      fail(e, t('security.invalidCredentials'))
    } finally {
      setBusy(false)
    }
  }

  const copySecret = async () => {
    if (!setup) return
    try {
      await navigator.clipboard.writeText(setup.secret)
      message.success(t('security.totpSecretCopied'))
    } catch {
      message.error(t('security.recoveryCopyFail'))
    }
  }

  const passwordField = (
    <Form.Item
      name="password"
      label={t('security.passwordLabel')}
      rules={[{ required: true, message: t('security.passwordRequired') }]}
    >
      <Input.Password autoComplete="current-password" autoFocus />
    </Form.Item>
  )

  const codeField = (hint?: string) => (
    <Form.Item
      name="code"
      label={t('security.codeLabel')}
      extra={hint}
      normalize={(v: string) => (v ?? '').replace(/[^0-9a-zA-Z-]/g, '')}
      rules={[{ required: true, message: t('security.codeRequired') }]}
    >
      <Input inputMode="numeric" autoComplete="one-time-code" maxLength={16} placeholder="000000" />
    </Form.Item>
  )

  const footer = (submitLabel: string, danger = false) => (
    <div className="sec-modal-actions">
      <Button onClick={close}>{t('security.cancel')}</Button>
      <Button type="primary" danger={danger} htmlType="submit" loading={busy}>
        {submitLabel}
      </Button>
    </div>
  )

  const errorAlert = error && <Alert type="error" showIcon role="alert" title={error} style={{ marginBottom: 16 }} />

  const title =
    flow === 'enable'
      ? step === 'password'
        ? t('security.totpStep1Title')
        : step === 'scan'
          ? t('security.totpStep2Title')
          : t('security.recoveryTitle')
      : flow === 'disable'
        ? t('security.totpDisableTitle')
        : flow === 'regen'
          ? step === 'codes'
            ? t('security.recoveryTitle')
            : t('security.regenTitle')
          : ''

  return (
    <Card
      className="sec-card"
      title={
        <span>
          {t('security.totpTitle')}{' '}
          <Tag color={overview.totpEnabled ? 'success' : 'default'} data-testid="totp-status">
            {overview.totpEnabled ? t('security.on') : t('security.off')}
          </Tag>
        </span>
      }
    >
      <p className="sec-desc">{t('security.totpDesc')}</p>
      {overview.totpEnabled ? (
        <>
          <p data-testid="recovery-remaining">{t('security.recoveryRemaining', { num: overview.recoveryCodesRemaining })}</p>
          <div className="sec-actions">
            <Button onClick={() => open('regen')} data-testid="totp-regen">
              {t('security.regenerate')}
            </Button>
            <Button danger onClick={() => open('disable')} data-testid="totp-disable">
              {t('security.totpDisable')}
            </Button>
          </div>
        </>
      ) : (
        canEnable && (
          <Button type="primary" onClick={() => open('enable')} data-testid="totp-enable">
            {t('security.totpEnable')}
          </Button>
        )
      )}

      <Modal
        open={flow !== null}
        title={title}
        onCancel={close}
        closable={step !== 'codes'}
        mask={{ closable: step !== 'codes' }}
        keyboard={step !== 'codes'}
        footer={null}
        destroyOnHidden
        width={460}
      >
        {flow === 'enable' && step === 'password' && (
          <Form form={form} preserve={false} layout="vertical" onFinish={(v) => void doSetup(v)}>
            <p className="sec-desc">{t('security.totpStep1Hint')}</p>
            {errorAlert}
            {overview.hasPassword ? passwordField : null}
            {footer(t('security.next'))}
          </Form>
        )}
        {flow === 'enable' && step === 'scan' && setup && (
          <Form form={form} preserve={false} layout="vertical" onFinish={(v) => void doEnable(v)}>
            <p className="sec-desc">{t('security.totpScanHint')}</p>
            <div className="sec-qr">
              <QrCode value={setup.otpauthUrl} label={t('security.totpQrAlt')} />
            </div>
            <div className="sec-secret">
              <span>{t('security.totpSecret')}</span>
              <code data-testid="totp-secret">{setup.secret}</code>
              <Button
                size="small"
                icon={<CopyOutlined />}
                aria-label={t('security.totpSecretCopy')}
                onClick={() => void copySecret()}
              />
            </div>
            {errorAlert}
            <Form.Item
              name="code"
              label={t('security.totpVerifyLabel')}
              normalize={(v: string) => (v ?? '').replace(/\D/g, '').slice(0, CODE_LEN)}
              rules={[
                { required: true, message: t('security.codeRequired') },
                { len: CODE_LEN, message: t('security.codeRequired') },
              ]}
            >
              <Input inputMode="numeric" autoComplete="one-time-code" maxLength={CODE_LEN} placeholder="000000" autoFocus />
            </Form.Item>
            {footer(t('security.totpEnableConfirm'))}
          </Form>
        )}
        {flow === 'disable' && (
          <Form form={form} preserve={false} layout="vertical" onFinish={(v) => void doDisable(v)}>
            <Alert type="warning" showIcon title={t('security.totpDisableWarn')} style={{ marginBottom: 16 }} />
            {errorAlert}
            {overview.hasPassword ? passwordField : null}
            {codeField(t('security.codeHint'))}
            {footer(t('security.totpDisable'), true)}
          </Form>
        )}
        {flow === 'regen' && step !== 'codes' && (
          <Form form={form} preserve={false} layout="vertical" onFinish={(v) => void doRegen(v)}>
            <Alert type="warning" showIcon title={t('security.regenWarn')} style={{ marginBottom: 16 }} />
            {errorAlert}
            {overview.hasPassword ? passwordField : null}
            {codeField()}
            {footer(t('security.regenerate'))}
          </Form>
        )}
        {step === 'codes' && (flow === 'enable' || flow === 'regen') && (
          <RecoveryCodes
            codes={codes}
            onDone={() => {
              const wasEnable = flow === 'enable'
              close()
              message.success(wasEnable ? t('security.totpEnabledOk') : t('security.regenOk'))
              onChanged()
            }}
          />
        )}
      </Modal>
    </Card>
  )
}
