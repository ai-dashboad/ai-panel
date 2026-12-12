import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, Button, Collapse, Descriptions, Modal, Space, Steps, Typography, message, theme as antdTheme } from 'antd'
import { CopyOutlined, LinkOutlined, RocketOutlined } from '@ant-design/icons'
import axios from 'axios'
import { useI18n } from '@/i18n/useI18n'
import { fetchSystemVersion, normalizeVersion, systemApi, type UpgradeStatus } from '@/api/system'
import { displayVersion, useSystemVersion } from '@/stores/systemVersion'
import ReleaseNotes from './ReleaseNotes'

const DEFAULT_POLL_MS = 2000
/** Status poll interval; the e2e suite shortens it via localStorage['ai-panel-upgrade-poll-ms']. */
function pollMs(): number {
  const v = Number(localStorage.getItem('ai-panel-upgrade-poll-ms'))
  return v >= 50 ? v : DEFAULT_POLL_MS
}
const TIMEOUT_MS = 10 * 60 * 1000
const MANUAL_COMMAND = 'ai-panel upgrade'
const ACTIVE = ['checking', 'pulling', 'backing_up', 'switching', 'verifying']

type Phase = 'idle' | 'requesting' | 'running' | 'done' | 'unchanged' | 'rolledBack' | 'error'

interface Props {
  open: boolean
  onClose: () => void
}

/** Maps an updater state to the highlighted step (0 = request sent … 4 = verifying). */
function stepFor(state: string | undefined, phase: Phase): number {
  if (phase === 'done') return 5
  if (phase === 'requesting') return 0
  switch (state) {
    case 'backing_up':
      return 2
    case 'switching':
      return 3
    case 'verifying':
      return 4
    default:
      return 1
  }
}

/**
 * Shows current vs latest + release notes and drives the one-click upgrade:
 * POST upgrade → poll the updater status (stage, rollback, failure) through the restart until the
 * new version answers, or the updater reports that it rolled the new version back.
 */
export default function UpgradeModal({ open, onClose }: Props) {
  const { t } = useI18n(['system', 'common'])
  const { token } = antdTheme.useToken()
  const info = useSystemVersion((s) => s.info)

  const [phase, setPhase] = useState<Phase>('idle')
  const [status, setStatus] = useState<UpgradeStatus | null>(null)
  const [connLost, setConnLost] = useState(false)
  const [doneVersion, setDoneVersion] = useState('')
  const [errorText, setErrorText] = useState('')
  const [notice, setNotice] = useState('')
  const [unsupportedMsg, setUnsupportedMsg] = useState('')
  const cancelled = useRef(false)

  const startVersion = useRef('')
  const requestedAt = useRef(0)

  useEffect(() => {
    cancelled.current = false
    return () => {
      cancelled.current = true
    }
  }, [])

  const poll = useCallback(async () => {
    const t0 = Date.now()
    const legacy = info?.upgradeBackend === 'watchtower'
    const finishOk = (v: Awaited<ReturnType<typeof fetchSystemVersion>>) => {
      // Do not push v into the store: it clears `updateAvailable`, which unmounts this modal
      // (and its success message) before the page reload below.
      setDoneVersion(v.version)
      setPhase('done')
      window.setTimeout(() => {
        if (!cancelled.current) window.location.reload()
      }, 2500)
    }
    while (!cancelled.current && Date.now() - t0 < TIMEOUT_MS) {
      await new Promise((r) => setTimeout(r, pollMs()))
      if (cancelled.current) return
      let st: UpgradeStatus | null = null
      try {
        st = await systemApi.upgradeStatus()
        setConnLost(false)
      } catch {
        setConnLost(true) // gateway is being replaced — keep polling
      }

      if (!st) {
        if (legacy) {
          // Watchtower keeps no history: detect success by the version changing after the restart.
          try {
            const v = await fetchSystemVersion(3000)
            if (normalizeVersion(v.version) !== startVersion.current) return finishOk(v)
          } catch {
            /* still restarting */
          }
        }
        continue
      }
      // ignore a result left over from an earlier run
      if (st.startedAt && Date.parse(st.startedAt) < requestedAt.current - 15000 && !ACTIVE.includes(st.state)) continue
      setStatus(st)

      if (ACTIVE.includes(st.state) || st.state === 'running' || st.state === 'idle') {
        if (legacy) {
          try {
            const v = await fetchSystemVersion(3000)
            if (normalizeVersion(v.version) !== startVersion.current) return finishOk(v)
          } catch {
            /* ignore */
          }
        }
        continue
      }
      switch (st.state) {
        case 'upgraded': {
          try {
            return finishOk(await fetchSystemVersion(4000))
          } catch {
            continue
          }
        }
        case 'unchanged':
          setErrorText(t('system.update.unchanged', { version: displayVersion(info?.version) }))
          setPhase('unchanged')
          return
        case 'rolled_back':
          setPhase('rolledBack')
          return
        case 'failed':
          setErrorText(st.error || t('system.update.errorGeneric'))
          setPhase('error')
          return
      }
    }
    if (!cancelled.current) {
      setErrorText(t('system.update.timeout'))
      setPhase('error')
    }
  }, [info?.upgradeBackend, info?.version, t])

  const startUpgrade = async () => {
    startVersion.current = normalizeVersion(info?.version)
    requestedAt.current = Date.now()
    setErrorText('')
    setNotice('')
    setStatus(null)
    setConnLost(false)
    setPhase('requesting')
    try {
      await systemApi.upgrade()
    } catch (e) {
      if (axios.isAxiosError(e) && e.response) {
        const code = e.response.status
        const msg = (e.response.data as { message?: string } | undefined)?.message
        if (code === 409) {
          setNotice(t('system.update.inProgress'))
        } else if (code === 501) {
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
  const stage = status?.state
  const step = stepFor(stage, phase)
  const stepStatus = phase === 'error' || phase === 'rolledBack' || phase === 'unchanged' ? 'error' : phase === 'done' ? 'finish' : 'process'
  const legacyBackend = info?.upgradeBackend === 'watchtower'

  const copyText = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      message.success(t('system.update.copied'))
    } catch {
      /* clipboard unavailable (insecure context) — command is visible anyway */
    }
  }

  const progressText = () => {
    if (connLost && (stage === 'switching' || stage === 'backing_up' || stage === 'verifying' || !stage)) {
      return t('system.update.progress.connectionLost')
    }
    const key = stage && ACTIVE.includes(stage) ? stage : 'pulling'
    return t(`system.update.progress.${key}`)
  }

  const fromV = displayVersion(status?.from?.version || info?.upgradeFrom || info?.version)
  const toV = displayVersion(status?.to?.version || info?.upgradeTo || info?.latestVersion)
  const rollbackManual = `AI_PANEL_VERSION=${status?.from?.version || '<previous-version>'} ai-panel upgrade`
  const lastBad = (info?.upgradeState === 'rolled_back' || info?.upgradeState === 'failed') && phase === 'idle'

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
      width={640}
      destroyOnHidden
      footer={
        phase === 'done' ? (
          <Button type="primary" onClick={() => window.location.reload()}>
            {t('system.update.reloadNow')}
          </Button>
        ) : (
          <Space>
            <Button onClick={onClose} disabled={busy}>
              {phase === 'error' || phase === 'rolledBack' || phase === 'unchanged' ? t('system.update.close') : t('system.update.later')}
            </Button>
            {supported && (
              <Button
                type="primary"
                icon={<RocketOutlined />}
                loading={busy}
                disabled={!info?.updateAvailable}
                onClick={() => void startUpgrade()}
                data-testid="upgrade-now"
              >
                {phase === 'error' || phase === 'rolledBack' || phase === 'unchanged' ? t('system.update.retry') : t('system.update.upgradeNow')}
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
          <Space direction="vertical" size={8} style={{ width: '100%' }}>
            {lastBad && (
              <Alert
                type="warning"
                showIcon
                data-testid="last-upgrade-result"
                message={t(info?.upgradeState === 'rolled_back' ? 'system.update.lastRolledBack' : 'system.update.lastFailed', {
                  from: displayVersion(info?.upgradeFrom),
                  to: displayVersion(info?.upgradeTo),
                })}
                description={info?.upgradeMessage}
              />
            )}
            {legacyBackend && <Alert type="warning" showIcon message={t('system.update.legacyNotice')} />}
            <Alert type="info" showIcon message={t('system.update.restartNotice')} description={t('system.update.backupHint')} />
          </Space>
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
                  <Typography.Text code style={{ padding: '4px 10px', fontSize: token.fontSize, userSelect: 'all' }}>
                    {MANUAL_COMMAND}
                  </Typography.Text>
                  <Button size="small" icon={<CopyOutlined />} onClick={() => void copyText(MANUAL_COMMAND)}>
                    {t('system.update.manualCopy')}
                  </Button>
                </Space.Compact>
                <Typography.Text type="secondary">{t('system.update.manualCoolify')}</Typography.Text>
              </Space>
            }
          />
        )}

        {(busy || phase === 'done' || phase === 'error' || phase === 'rolledBack' || phase === 'unchanged') && (
          <div data-testid="upgrade-progress">
            <Steps
              size="small"
              current={step}
              status={stepStatus}
              items={[
                { title: t('system.update.steps.requested') },
                { title: t('system.update.steps.pulling') },
                { title: t('system.update.steps.backingUp') },
                { title: t('system.update.steps.switching') },
                { title: t('system.update.steps.verifying') },
              ]}
            />
            <div style={{ marginTop: 12 }}>
              {phase === 'requesting' && <Typography.Text type="secondary">{t('system.update.progress.requesting')}</Typography.Text>}
              {phase === 'running' && (
                <Space direction="vertical" size={4}>
                  {notice && <Typography.Text type="warning">{notice}</Typography.Text>}
                  <Typography.Text type="secondary" data-testid="upgrade-stage" data-stage={stage ?? ''}>
                    {progressText()}
                  </Typography.Text>
                </Space>
              )}
              {phase === 'done' && (
                <Alert type="success" showIcon message={t('system.update.done', { version: displayVersion(doneVersion) })} />
              )}
              {phase === 'unchanged' && <Alert type="info" showIcon message={t('system.update.failedTitle')} description={errorText} />}
              {phase === 'error' && (
                <Alert
                  type="error"
                  showIcon
                  data-testid="upgrade-failed"
                  message={t('system.update.failedTitle')}
                  description={
                    <Space direction="vertical" size={8} style={{ width: '100%' }}>
                      <Typography.Text>{errorText}</Typography.Text>
                      <Typography.Text type="secondary">{t('system.update.manualRecovery')}</Typography.Text>
                      <Space.Compact>
                        <Typography.Text code style={{ padding: '4px 10px', userSelect: 'all' }}>
                          {rollbackManual}
                        </Typography.Text>
                        <Button size="small" icon={<CopyOutlined />} onClick={() => void copyText(rollbackManual)}>
                          {t('system.update.manualCopy')}
                        </Button>
                      </Space.Compact>
                    </Space>
                  }
                />
              )}
              {phase === 'rolledBack' && (
                <Alert
                  type="warning"
                  showIcon
                  data-testid="upgrade-rolled-back"
                  message={t('system.update.rolledBack.title')}
                  description={
                    <Space direction="vertical" size={8} style={{ width: '100%' }}>
                      <Typography.Text>{t('system.update.rolledBack.body', { from: fromV, to: toV })}</Typography.Text>
                      <Typography.Text strong>
                        {t('system.update.rolledBack.reason')}: <span data-testid="rollback-reason">{status?.error}</span>
                      </Typography.Text>
                      {status?.containerLogs && status.containerLogs.length > 0 && (
                        <Collapse
                          size="small"
                          items={[
                            {
                              key: 'logs',
                              label: t('system.update.rolledBack.logs'),
                              children: (
                                <pre style={{ margin: 0, maxHeight: 160, overflow: 'auto', fontSize: 12, whiteSpace: 'pre-wrap' }}>
                                  {status.containerLogs.join('\n')}
                                </pre>
                              ),
                            },
                          ]}
                        />
                      )}
                      <Typography.Text type="secondary">{t('system.update.rolledBack.hint')}</Typography.Text>
                    </Space>
                  }
                />
              )}
            </div>
          </div>
        )}
      </div>
    </Modal>
  )
}
