import { useCallback, useEffect, useState } from 'react'
import { Alert, Button, Card, Skeleton, Space, Switch, Tag, Typography, message } from 'antd'
import { BellOutlined, DiscordOutlined, MailOutlined, SendOutlined } from '@ant-design/icons'
import { supportApi, type BindStart, type Preferences } from '@/api/support'
import ChannelCardHead from '@/components/ChannelCardHead'
import { useI18n } from '@/i18n/useI18n'
import './NotificationsPanel.scss'

const { Text } = Typography

/** Settings → Notifications: link Telegram / Discord, pick the events we notify about. */
export default function NotificationsPanel() {
  const { t } = useI18n(['support'])
  const [prefs, setPrefs] = useState<Preferences | null>(null)
  const [failed, setFailed] = useState(false)
  const [bind, setBind] = useState<(BindStart & { channel: 'telegram' | 'discord' }) | null>(null)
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
      const bound =
        bind.channel === 'telegram' ? p?.channels.telegram.bound : p?.channels.discord?.bound
      if (bound) {
        setBind(null)
        message.success(
          bind.channel === 'telegram' ? t('support.me.telegram.linkedOk') : t('support.me.discord.linkedOk'),
        )
      } else if (tries >= 40) {
        window.clearInterval(timer)
      }
    }, 3000)
    return () => window.clearInterval(timer)
  }, [bind, load, t])

  const startLink = async (channel: 'telegram' | 'discord') => {
    setBusy(true)
    try {
      const data = (await supportApi.bindStart(channel)).data
      setBind({ ...data, channel })
    } finally {
      setBusy(false)
    }
  }

  const linkDiscordOAuth = async () => {
    setBusy(true)
    try {
      setPrefs((await supportApi.bindDiscordOAuth()).data)
      message.success(t('support.me.discord.linkedOk'))
    } finally {
      setBusy(false)
    }
  }

  const unlink = async (channel: 'telegram' | 'discord') => {
    setBusy(true)
    try {
      setPrefs((await supportApi.unbind(channel)).data)
      setBind(null)
      message.success(
        channel === 'telegram' ? t('support.me.telegram.unlinked') : t('support.me.discord.unlinked'),
      )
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
  const dc = prefs.channels.discord ?? { available: false, bound: false, optIn: false }
  const mail = prefs.channels.email

  return (
    <div className="notify-panel" data-testid="notify-panel">
      <h3>{t('support.me.title')}</h3>
      <p className="notify-panel__desc">{t('support.me.desc')}</p>

      <Card
        size="small"
        className="notify-card"
        data-testid="notify-discord"
        title={
          <ChannelCardHead
            title={t('support.me.discord.title')}
            icon={<DiscordOutlined aria-hidden />}
            accent="#5865f2"
          />
        }
      >
        {!dc.available ? (
          <Text type="secondary">{t('support.me.discord.unavailable')}</Text>
        ) : (
          <>
            <Space wrap>
              {dc.bound ? (
                <Tag color={dc.optIn ? 'success' : 'warning'} data-testid="dc-status">
                  {dc.optIn
                    ? dc.handle
                      ? t('support.me.discord.boundAs', { handle: dc.handle })
                      : t('support.me.discord.bound')
                    : t('support.me.discord.paused')}
                </Tag>
              ) : (
                <Tag data-testid="dc-status">{t('support.me.discord.notBound')}</Tag>
              )}
              {prefs.discordOAuthReady && !dc.bound && (
                <Button type="primary" loading={busy} onClick={() => void linkDiscordOAuth()} data-testid="dc-oauth">
                  {t('support.me.discord.useOAuth')}
                </Button>
              )}
              <Button loading={busy} onClick={() => void startLink('discord')} data-testid="dc-link">
                {dc.bound ? t('support.me.discord.relink') : t('support.me.discord.link')}
              </Button>
              {dc.bound && (
                <Button danger loading={busy} onClick={() => void unlink('discord')} data-testid="dc-unlink">
                  {t('support.me.discord.unlink')}
                </Button>
              )}
            </Space>
            {bind?.channel === 'discord' && (
              <div className="notify-bind" data-testid="dc-bind">
                <p>{t('support.me.discord.steps')}</p>
                <Text code copyable data-testid="dc-code">{`/start ${bind.code}`}</Text>
                <div className="notify-bind__row">
                  <Text type="secondary">{t('support.me.discord.expires')}</Text>
                </div>
              </div>
            )}
          </>
        )}
      </Card>

      <Card
        size="small"
        className="notify-card"
        title={
          <ChannelCardHead
            title={t('support.me.telegram.title')}
            icon={<SendOutlined aria-hidden />}
            accent="#26a5e4"
          />
        }
      >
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
              <Button type="primary" loading={busy} onClick={() => void startLink('telegram')} data-testid="tg-link">
                {tg.bound ? t('support.me.telegram.relink') : t('support.me.telegram.link')}
              </Button>
              {tg.bound && (
                <Button danger loading={busy} onClick={() => void unlink('telegram')} data-testid="tg-unlink">
                  {t('support.me.telegram.unlink')}
                </Button>
              )}
            </Space>
            {bind?.channel === 'telegram' && (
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

      <Card
        size="small"
        className="notify-card"
        title={
          <ChannelCardHead
            title={t('support.me.email.title')}
            icon={<MailOutlined aria-hidden />}
            accent="#f0b232"
            ink="dark"
          />
        }
      >
        <Text type="secondary">{mail.available ? t('support.me.email.on') : t('support.me.email.unavailable')}</Text>
      </Card>

      <Card
        size="small"
        className="notify-card"
        title={
          <ChannelCardHead
            title={t('support.me.events.title')}
            icon={<BellOutlined aria-hidden />}
            accent="#5865f2"
          />
        }
      >
        {prefs.events.map((e) => (
          <div className="notify-event" key={e.event}>
            <div className="notify-event__meta">
              <strong className="notify-event__label">{t(`support.me.events.${e.event}`)}</strong>
              <div className="notify-event__desc">{t(`support.me.events.${e.event}_desc`)}</div>
            </div>
            <Switch checked={e.enabled} onChange={(v) => void toggle(e.event, v)} data-testid={`notify-${e.event}`} />
          </div>
        ))}
      </Card>
    </div>
  )
}
