import { useCallback, useEffect, useState } from 'react'
import { Alert, Button, Card, Skeleton, Space, Switch, Tag, Typography, message } from 'antd'
import { supportApi, type BindStart, type Preferences } from '@/api/support'
import { useI18n } from '@/i18n/useI18n'
import './NotificationsPanel.scss'

const { Text } = Typography

/** Settings → Notifications: link Telegram, pick the events we notify about. */
export default function NotificationsPanel() {
  const { t } = useI18n(['support'])
  const [prefs, setPrefs] = useState<Preferences | null>(null)
  const [failed, setFailed] = useState(false)
  const [bind, setBind] = useState<BindStart | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      const res = await supportApi.preferences()
      setPrefs(res.data)
      setFailed(false)
      return res.data
    } catch {
      setFailed(true)
      return null
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  // After the user opens the bot, poll a few times so the card flips to "linked" without a manual refresh.
  useEffect(() => {
    if (!bind) return
    let tries = 0
    const timer = window.setInterval(async () => {
      tries += 1
      const p = await load()
      if (p?.channels.telegram.bound) {
        setBind(null)
        message.success(t('support.me.telegram.linkedOk'))
      } else if (tries >= 40) {
        window.clearInterval(timer)
      }
    }, 3000)
    return () => window.clearInterval(timer)
  }, [bind, load, t])

  const startLink = async () => {
    setBusy(true)
    try {
      setBind((await supportApi.bindStart('telegram')).data)
    } finally {
      setBusy(false)
    }
  }

  const unlink = async () => {
    setBusy(true)
    try {
      setPrefs((await supportApi.unbind('telegram')).data)
      setBind(null)
      message.success(t('support.me.telegram.unlinked'))
    } finally {
      setBusy(false)
    }
  }

  const toggle = async (event: string, enabled: boolean) => {
    if (!prefs) return
    const prev = prefs
    setPrefs({ ...prefs, events: prefs.events.map((e) => (e.event === event ? { ...e, enabled } : e)) })
    try {
      setPrefs((await supportApi.savePreferences({ [event]: enabled })).data)
      message.success(t('support.me.saved'))
    } catch {
      setPrefs(prev)
    }
  }

  if (!prefs) {
    return failed ? <Alert type="error" showIcon message={t('support.me.off')} /> : <Skeleton active />
  }
  if (!prefs.enabled) {
    return <Alert type="info" showIcon message={t('support.me.off')} data-testid="notify-off" />
  }

  const tg = prefs.channels.telegram
  const mail = prefs.channels.email

  return (
    <div className="notify-panel" data-testid="notify-panel">
      <h3>{t('support.me.title')}</h3>
      <p className="notify-panel__desc">{t('support.me.desc')}</p>

      <Card size="small" className="notify-card" title={t('support.me.telegram.title')}>
        {!tg.available ? (
          <Text type="secondary">{t('support.me.telegram.unavailable')}</Text>
        ) : (
          <>
            <Space wrap>
              {tg.bound ? (
                <Tag color={tg.optIn ? 'success' : 'warning'} data-testid="tg-status">
                  {tg.optIn
                    ? tg.handle
                      ? t('support.me.telegram.boundAs', { handle: `@${tg.handle}` })
                      : t('support.me.telegram.bound')
                    : t('support.me.telegram.paused')}
                </Tag>
              ) : (
                <Tag data-testid="tg-status">{t('support.me.telegram.notBound')}</Tag>
              )}
              <Button type="primary" loading={busy} onClick={() => void startLink()} data-testid="tg-link">
                {tg.bound ? t('support.me.telegram.relink') : t('support.me.telegram.link')}
              </Button>
              {tg.bound && (
                <Button danger loading={busy} onClick={() => void unlink()} data-testid="tg-unlink">
                  {t('support.me.telegram.unlink')}
                </Button>
              )}
            </Space>
            {bind && (
              <div className="notify-bind" data-testid="tg-bind">
                <p>{t('support.me.telegram.steps', { bot: bind.bot })}</p>
                <Text code copyable data-testid="tg-code">{`/start ${bind.code}`}</Text>
                <div className="notify-bind__row">
                  <Button href={bind.deepLink} target="_blank" rel="noopener noreferrer" data-testid="tg-open">
                    {t('support.me.telegram.open')}
                  </Button>
                  <Text type="secondary">{t('support.me.telegram.expires')}</Text>
                </div>
              </div>
            )}
          </>
        )}
      </Card>

      <Card size="small" className="notify-card" title={t('support.me.email.title')}>
        <Text type="secondary">{mail.available ? t('support.me.email.on') : t('support.me.email.unavailable')}</Text>
      </Card>

      <Card size="small" className="notify-card" title={t('support.me.events.title')}>
        {prefs.events.map((e) => (
          <div className="notify-event" key={e.event}>
            <div>
              <strong>{t(`support.me.events.${e.event}`)}</strong>
              <div className="notify-event__desc">{t(`support.me.events.${e.event}_desc`)}</div>
            </div>
            <Switch checked={e.enabled} onChange={(v) => void toggle(e.event, v)} data-testid={`notify-${e.event}`} />
          </div>
        ))}
      </Card>
    </div>
  )
}
