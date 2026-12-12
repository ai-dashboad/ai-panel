import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, Button, Descriptions, Modal, Space, Steps, Typography, message, theme as antdTheme } from 'antd'
import { CopyOutlined, LinkOutlined, RocketOutlined } from '@ant-design/icons'
import axios from 'axios'
import { useI18n } from '@/i18n/useI18n'
import { fetchSystemVersion, normalizeVersion, probeHealthz, systemApi } from '@/api/system'
import { displayVersion, useSystemVersion } from '@/stores/systemVersion'
import ReleaseNotes from './ReleaseNotes'

const POLL_MS = 3000
const TIMEOUT_MS = 10 * 60 * 1000
const MANUAL_COMMAND = 'ai-panel upgrade'

type Phase = 'idle' | 'requesting' | 'running' | 'done' | 'error'

interface Props {
  open: boolean
  onClose: () => void
}

/**
 * Shows current vs latest + release notes and drives the one-click upgrade:
 * POST upgrade → poll /healthz + /system/version through the restart until the new version answers.
 */
export default function UpgradeModal({ open, onClose }: Props) {
  const { t } = useI18n(['system', 'common'])
  const { token } = antdTheme.useToken()
  const info = useSystemVersion((s) => s.info)
  const setInfo = useSystemVersion((s) => s.setInfo)

  const [phase, setPhase] = useState<Phase>('idle')
  const [wentDown, setWentDown] = useState(false)
  const [verifying, setVerifying] = useState(false)
  const [errorText, setErrorText] = useState('')
  const [notice, setNotice] = useState('')
  const [unsupportedMsg, setUnsupportedMsg] = useState('')
  const cancelled = useRef(false)

  const target = info?.latestVersion || ''
  const startVersion = useRef('')

  useEffect(() => {
    cancelled.current = false
    return () => {
      cancelled.current = true
    }
  }, [])

  const poll = useCallback(async () => {
    const startedAt = Date.now()
    let down = false
    let healthyAfterDown = 0
    while (!cancelled.current && Date.now() - startedAt < TIMEOUT_MS) {
      await new Promise((r) => setTimeout(r, POLL_MS))
      if (cancelled.current) return
      const alive = await probeHealthz()
      if (!alive) {
        if (!down) {
          down = true
          setWentDown(true)
          setVerifying(false)
        }
        healthyAfterDown = 0
        continue
      }
      try {
        const v = await fetchSystemVersion(4000)
        if (normalizeVersion(v.version) === normalizeVersion(target) && normalizeVersion(v.version) !== startVersion.current) {
          setInfo(v)
          setPhase('done')
          window.setTimeout(() => {
            if (!cancelled.current) window.location.reload()
          }, 2500)
          return
        }
        if (v.upgradeState === 'failed') {
          setErrorText(v.upgradeMessage || t('system.update.errorGeneric'))
          setPhase('error')
          return
        }
        if (v.upgradeState === 'unchanged') {
          setErrorText(t('system.update.unchanged', { version: displayVersion(v.version) }))
          setPhase('error')
          return
        }
        if (down) {
          setVerifying(true)
          healthyAfterDown += 1
          if (healthyAfterDown >= 3) {
            setErrorText(t('system.update.unchanged', { version: displayVersion(v.version) }))
            setPhase('error')
            return
          }
        }
      } catch {
        // gateway mid-restart — keep polling
      }
    }
    if (!cancelled.current) {
      setErrorText(t('system.update.timeout'))
      setPhase('error')
    }
  }, [setInfo, t, target])

  const startUpgrade = async () => {
    startVersion.current = normalizeVersion(info?.version)
    setErrorText('')
    setNotice('')
    setWentDown(false)
    setVerifying(false)
    setPhase('requesting')
    try {
      await systemApi.upgrade()
    } catch (e) {
      if (axios.isAxiosError(e) && e.response) {
        const status = e.response.status
        const msg = (e.response.data as { message?: string } | undefined)?.message
        if (status === 409) {
          setNotice(t('system.update.inProgress'))
        } else if (status === 501) {
          setUnsupportedMsg(msg || '')
          setPhase('idle')
          return
        } else {
          setErrorText(msg || t('system.update.errorGeneric'))
          setPhase('error')
          return
        }
      }
      // network drop right after the request is expected (container restarting) → keep polling
    }
    setPhase('running')
    void poll()
  }

  const busy = phase === 'requesting' || phase === 'running'
  const supported = Boolean(info?.upgradeSupported) && !unsupportedMsg
  const step = phase === 'done' ? 4 : phase === 'requesting' ? 0 : verifying ? 3 : wentDown ? 2 : 1

  const stepStatus = phase === 'error' ? 'error' : phase === 'done' ? 'finish' : 'process'

  const copyCommand = async () => {
    try {
      await navigator.clipboard.writeText(MANUAL_COMMAND)
      message.success(t('system.update.copied'))
    } catch {
      /* clipboard unavailable (insecure context) — command is visible anyway */
    }
  }

  return (
    <Modal
      open={open}
      title={
        <Space>
          <RocketOutlined />
          {t('system.update.title')}
        </Space>
      }
      onCancel={() => {
        if (!busy) onClose()
      }}
      closable={!busy}
      maskClosable={!busy}
      keyboard={!busy}
      width={620}
      destroyOnHidden
      footer={
        phase === 'done' ? (
          <Button type="primary" onClick={() => window.location.reload()}>
            {t('system.update.reloadNow')}
          </Button>
        ) : (
          <Space>
            <Button onClick={onClose} disabled={busy}>
              {phase === 'error' ? t('system.update.close') : t('system.update.later')}
            </Button>
            {supported && (
              <Button type="primary" icon={<RocketOutlined />} loading={busy} disabled={!info?.updateAvailable} onClick={() => void startUpgrade()}>
                {phase === 'error' ? t('system.update.retry') : t('system.update.upgradeNow')}
              </Button>
            )}
          </Space>
        )
      }
    >
      <Descriptions size="small" column={2} style={{ marginBottom: 12 }}>
        <Descriptions.Item label={t('system.update.current')}>
          <Typography.Text code>{displayVersion(info?.version)}</Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label={t('system.update.latest')}>
          <Typography.Text code style={{ color: token.colorSuccess }}>
            {displayVersion(info?.latestVersion)}
          </Typography.Text>
        </Descriptions.Item>
      </Descriptions>

      {info?.releaseUrl && (
        <div style={{ marginBottom: 8 }}>
          <Typography.Link href={info.releaseUrl} target="_blank" rel="noopener noreferrer">
            <LinkOutlined /> {t('system.update.viewRelease')}
          </Typography.Link>
        </div>
      )}

      <Typography.Title level={5} style={{ marginTop: 8 }}>
        {t('system.update.releaseNotes')}
      </Typography.Title>
      {info?.releaseNotes ? (
        <ReleaseNotes source={info.releaseNotes} />
      ) : (
        <Typography.Text type="secondary">{t('system.update.noNotes')}</Typography.Text>
      )}

      <div style={{ marginTop: 16 }}>
        {phase === 'idle' && supported && (
          <Alert type="info" showIcon message={t('system.update.restartNotice')} description={t('system.update.backupHint')} />
        )}

        {phase === 'idle' && !supported && (
          <Alert
            type="warning"
            showIcon
            message={t('system.update.manualTitle')}
            description={
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                {unsupportedMsg && <Typography.Text type="secondary">{unsupportedMsg}</Typography.Text>}
                <Typography.Text>{t('system.update.manualBody')}</Typography.Text>
                <Space.Compact>
                  <Typography.Text
                    code
                    style={{ padding: '4px 10px', fontSize: token.fontSize, userSelect: 'all' }}
                  >
                    {MANUAL_COMMAND}
                  </Typography.Text>
                  <Button size="small" icon={<CopyOutlined />} onClick={() => void copyCommand()}>
                    {t('system.update.manualCopy')}
                  </Button>
                </Space.Compact>
                <Typography.Text type="secondary">{t('system.update.manualCoolify')}</Typography.Text>
              </Space>
            }
          />
        )}

        {(busy || phase === 'done' || phase === 'error') && (
          <div>
            <Steps
              size="small"
              current={step}
              status={stepStatus}
              items={[
                { title: t('system.update.steps.requested') },
                { title: t('system.update.steps.pulling') },
                { title: t('system.update.steps.restarting') },
                { title: t('system.update.steps.verified') },
              ]}
            />
            <div style={{ marginTop: 12 }}>
              {phase === 'requesting' && <Typography.Text type="secondary">{t('system.update.progress.requesting')}</Typography.Text>}
              {phase === 'running' && (
                <Space direction="vertical" size={4}>
                  {notice && <Typography.Text type="warning">{notice}</Typography.Text>}
                  <Typography.Text type="secondary">
                    {verifying
                      ? t('system.update.progress.verifying')
                      : wentDown
                        ? t('system.update.progress.restarting')
                        : t('system.update.progress.pulling')}
                  </Typography.Text>
                </Space>
              )}
              {phase === 'done' && (
                <Alert type="success" showIcon message={t('system.update.done', { version: displayVersion(info?.version) })} />
              )}
              {phase === 'error' && (
                <Alert type="error" showIcon message={t('system.update.failedTitle')} description={errorText} />
              )}
            </div>
          </div>
        )}
      </div>
    </Modal>
  )
}
