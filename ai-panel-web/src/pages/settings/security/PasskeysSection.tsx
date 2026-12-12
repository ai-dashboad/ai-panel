import { useState } from 'react'
import { Alert, Button, Card, Form, Input, Modal, message } from 'antd'
import { DeleteOutlined, KeyOutlined, PlusOutlined } from '@ant-design/icons'
import { authApi } from '@/api/auth'
import { useI18n } from '@/i18n/useI18n'
import { createAttestation, isWebAuthnCancelled, isWebAuthnSupported } from '@/lib/webauthn'
import { describeError } from '@/pages/auth/authHelpers'
import type { SecurityOverview, SecurityPasskey } from '@/types/auth'

interface Props {
  overview: SecurityOverview
  /** Server advertises passkey support (a stable public origin is configured). */
  enabled: boolean
  onChanged: () => void
}

function fmt(d?: string | null) {
  if (!d) return ''
  const t = Date.parse(d)
  return Number.isFinite(t) ? new Date(t).toLocaleString() : d
}

export default function PasskeysSection({ overview, enabled, onChanged }: Props) {
  const { t } = useI18n(['security', 'common', 'demo'])
  const supported = isWebAuthnSupported()
  const [adding, setAdding] = useState(false)
  const [busy, setBusy] = useState(false)
  const [addError, setAddError] = useState<string | null>(null)
  const [toDelete, setToDelete] = useState<SecurityPasskey | null>(null)
  const [delError, setDelError] = useState<string | null>(null)

  if (!enabled && overview.passkeys.length === 0) return null

  const addPasskey = async (v: { name?: string }) => {
    setBusy(true)
    setAddError(null)
    const name = v.name?.trim() || t('security.passkeyDefaultName')
    try {
      const begin = await authApi.passkeyRegisterBegin({ name })
      const credential = await createAttestation(begin.data.options)
      await authApi.passkeyRegisterFinish({ sessionId: begin.data.sessionId, name, credential })
      message.success(t('security.passkeyAddOk'))
      setAdding(false)
      onChanged()
    } catch (e) {
      if (isWebAuthnCancelled(e)) setAddError(t('security.passkeyCancelled'))
      else if (describeError(e).demoReadOnly) setAddError(t('demo.readOnly.toast'))
      else setAddError(t('security.passkeyAddFail'))
    } finally {
      setBusy(false)
    }
  }

  const removePasskey = async (v: { password?: string; code?: string }) => {
    if (!toDelete) return
    setBusy(true)
    setDelError(null)
    try {
      await authApi.passkeyDelete(toDelete.id, overview.hasPassword ? { password: v.password } : { code: v.code?.trim() })
      message.success(t('security.passkeyDeleted'))
      setToDelete(null)
      onChanged()
    } catch (e) {
      const info = describeError(e)
      if (info.demoReadOnly) setDelError(t('demo.readOnly.toast'))
      else if (info.code === 409) setDelError(t('security.lastMethod'))
      else if (info.code === 401 || info.code === 400 || info.code === 403)
        setDelError(t('security.invalidCredentials'))
      else setDelError(t('security.actionFail'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card className="sec-card" title={t('security.passkeysTitle')}>
      <p className="sec-desc">{t('security.passkeysDesc')}</p>
      {overview.passkeys.length === 0 ? (
        <p className="sec-empty">{t('security.passkeyNone')}</p>
      ) : (
        <ul className="sec-list" data-testid="passkey-list">
          {overview.passkeys.map((p) => (
            <li key={p.id}>
              <KeyOutlined aria-hidden className="sec-list__icon" />
              <div className="sec-list__body">
                <strong>{p.name}</strong>
                <span>
                  {t('security.passkeyCreatedAt', { time: fmt(p.createdAt) })}
                  {' · '}
                  {p.lastUsedAt
                    ? t('security.passkeyLastUsed', { time: fmt(p.lastUsedAt) })
                    : t('security.passkeyNeverUsed')}
                </span>
              </div>
              <Button
                danger
                type="text"
                icon={<DeleteOutlined />}
                aria-label={t('security.passkeyDeleteAria', { name: p.name })}
                onClick={() => {
                  setDelError(null)
                  setToDelete(p)
                }}
              />
            </li>
          ))}
        </ul>
      )}
      {enabled &&
        (supported ? (
          <Button
            icon={<PlusOutlined />}
            onClick={() => {
              setAddError(null)
              setAdding(true)
            }}
            data-testid="passkey-add"
          >
            {t('security.passkeyAdd')}
          </Button>
        ) : (
          <Alert type="info" showIcon title={t('security.passkeyUnsupported')} />
        ))}

      <Modal
        open={adding}
        title={t('security.passkeyAdd')}
        onCancel={() => setAdding(false)}
        footer={null}
        destroyOnHidden
      >
        <Form layout="vertical" preserve={false} onFinish={(v) => void addPasskey(v)} initialValues={{ name: '' }}>
          {addError && <Alert type="error" showIcon role="alert" title={addError} style={{ marginBottom: 16 }} />}
          <Form.Item name="name" label={t('security.passkeyName')}>
            <Input maxLength={64} placeholder={t('security.passkeyNamePh')} autoFocus />
          </Form.Item>
          <div className="sec-modal-actions">
            <Button onClick={() => setAdding(false)}>{t('security.cancel')}</Button>
            <Button type="primary" htmlType="submit" loading={busy}>
              {t('security.passkeyCreate')}
            </Button>
          </div>
        </Form>
      </Modal>

      <Modal
        open={!!toDelete}
        title={t('security.passkeyDeleteTitle')}
        onCancel={() => setToDelete(null)}
        footer={null}
        destroyOnHidden
      >
        <Form layout="vertical" preserve={false} onFinish={(v) => void removePasskey(v)}>
          <p className="sec-desc">{t('security.passkeyDeleteDesc', { name: toDelete?.name ?? '' })}</p>
          {delError && <Alert type="error" showIcon role="alert" title={delError} style={{ marginBottom: 16 }} />}
          {overview.hasPassword ? (
            <Form.Item
              name="password"
              label={t('security.passwordLabel')}
              rules={[{ required: true, message: t('security.passwordRequired') }]}
            >
              <Input.Password autoComplete="current-password" autoFocus />
            </Form.Item>
          ) : (
            <Form.Item
              name="code"
              label={t('security.codeLabel')}
              rules={[{ required: true, message: t('security.codeRequired') }]}
            >
              <Input inputMode="numeric" autoComplete="one-time-code" maxLength={16} autoFocus />
            </Form.Item>
          )}
          <div className="sec-modal-actions">
            <Button onClick={() => setToDelete(null)}>{t('security.cancel')}</Button>
            <Button type="primary" danger htmlType="submit" loading={busy}>
              {t('security.passkeyDelete')}
            </Button>
          </div>
        </Form>
      </Modal>
    </Card>
  )
}
