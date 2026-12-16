import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Alert, Button, Card, Input, Space, Switch, Table, Tag, Typography, message } from 'antd'
import {
  ApiOutlined,
  ArrowDownOutlined,
  ArrowUpOutlined,
  CommentOutlined,
  CopyOutlined,
  DiscordOutlined,
  MailOutlined,
  ReloadOutlined,
  SendOutlined,
} from '@ant-design/icons'
import ChannelCardHead from '@/components/ChannelCardHead'
import dayjs from 'dayjs'
import {
  supportApi,
  type NotificationLogRow,
  type SupportChannel,
  type SupportSettings,
  type SupportSettingsView,
  type TestAttempt,
} from '@/api/support'
import { useI18n } from '@/i18n/useI18n'
import EmptyState from '@/components/EmptyState'
import '../../styles/resource-page.scss'
import './SupportSettingsPage.scss'

const { Text } = Typography

const EMPTY: SupportSettings = {
  enabled: false,
  chatwoot: {
    baseUrl: '',
    accountId: '',
    apiToken: '',
    websiteToken: '',
    identityKey: '',
    dashboardKey: '',
    inboxId: '',
    webhookSecret: '',
  },
  telegram: { enabled: false, botToken: '', botUsername: '', webhookSecret: '' },
  discord: {
    enabled: false,
    botToken: '',
    publicKey: '',
    applicationId: '',
    guildId: '',
    supportChannelId: '',
    opsWebhookUrl: '',
    relayEnabled: false,
    gatewayEnabled: false,
  },
  email: { enabled: false },
  webhook: { enabled: false, url: '', secret: '' },
  channels: ['discord', 'telegram', 'email'],
  publicBaseUrl: '',
}

export default function SupportSettingsPage() {
  const { t } = useI18n(['support', 'common'])
  const [view, setView] = useState<SupportSettingsView | null>(null)
  const [draft, setDraft] = useState<SupportSettings>(EMPTY)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [busy, setBusy] = useState<'register' | 'test' | null>(null)
  const [attempts, setAttempts] = useState<TestAttempt[] | null>(null)
  const [logs, setLogs] = useState<NotificationLogRow[]>([])
  const [logTotal, setLogTotal] = useState(0)
  const [logPage, setLogPage] = useState(1)
  const [logLoading, setLogLoading] = useState(false)

  const apply = useCallback((v: SupportSettingsView) => {
    setView(v)
    setDraft({
      ...EMPTY,
      ...v.settings,
      chatwoot: { ...EMPTY.chatwoot, ...v.settings.chatwoot },
      telegram: { ...EMPTY.telegram, ...v.settings.telegram },
      discord: { ...EMPTY.discord, ...v.settings.discord },
      email: { ...EMPTY.email, ...v.settings.email },
      webhook: { ...EMPTY.webhook, ...v.settings.webhook },
      channels: v.settings.channels?.length ? v.settings.channels : EMPTY.channels,
    })
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      apply((await supportApi.getSettings()).data)
    } finally {
      setLoading(false)
    }
  }, [apply])

  const loadLogs = useCallback(async (page: number) => {
    setLogLoading(true)
    try {
      const res = await supportApi.notifications({ pageNum: page, pageSize: 10 })
      setLogs(res.data.list ?? [])
      setLogTotal(res.data.total ?? 0)
    } finally {
      setLogLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])
  useEffect(() => {
    void loadLogs(logPage)
  }, [loadLogs, logPage])

  const set = <K extends keyof SupportSettings>(key: K, patch: Partial<SupportSettings[K]> | SupportSettings[K]) =>
    setDraft((d) => ({
      ...d,
      [key]: typeof patch === 'object' && patch !== null && !Array.isArray(patch) ? { ...(d[key] as object), ...patch } : patch,
    }))

  const save = async () => {
    setSaving(true)
    try {
      apply((await supportApi.putSettings(draft)).data)
      message.success(t('support.admin.saved'))
      return true
    } catch {
      return false
    } finally {
      setSaving(false)
    }
  }

  const registerTelegram = async () => {
    if (!(await save())) return
    setBusy('register')
    try {
      const res = await supportApi.registerTelegram()
      message.success(t('support.admin.telegram.registered', { bot: res.data.username }))
      await load()
    } finally {
      setBusy(null)
    }
  }

  const sendTest = async () => {
    setBusy('test')
    try {
      const res = await supportApi.sendTest()
      setAttempts(res.data.attempts ?? [])
      await loadLogs(1)
      setLogPage(1)
    } catch {
      setAttempts(null)
    } finally {
      setBusy(null)
    }
  }

  const move = (ch: SupportChannel, dir: -1 | 1) =>
    setDraft((d) => {
      const list = [...d.channels]
      const i = list.indexOf(ch)
      const j = i + dir
      if (i < 0 || j < 0 || j >= list.length) return d
      ;[list[i], list[j]] = [list[j], list[i]]
      return { ...d, channels: list }
    })

  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      message.success(t('support.admin.chatwoot.copied'))
    } catch {
      message.error('Clipboard unavailable')
    }
  }

  const masked = view?.maskedValue ?? '********'
  const secretInput = (value: string, onChange: (v: string) => void, testId: string, placeholder?: string) => (
    <Input.Password
      value={value}
      placeholder={placeholder}
      autoComplete="off"
      data-testid={testId}
      onChange={(e) => onChange(e.target.value)}
      onFocus={(e) => value === masked && e.target.select()}
    />
  )

  const field = (label: string, control: React.ReactNode, hint?: React.ReactNode, wide?: boolean) => (
    <div className={`supcfg-field${wide ? ' supcfg-field--wide' : ''}`}>
      <label className="supcfg-field__label">{label}</label>
      {control}
      {hint && <Text type="secondary" className="supcfg-field__hint">{hint}</Text>}
    </div>
  )

  return (
    <div className="resource-page admin-page support-settings" data-testid="support-settings-page">
      <div className="page-header">
        <div>
          <h1>{t('support.admin.title')}</h1>
          <p className="subtitle">{t('support.admin.subtitle')}</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => void load()}>
            {t('support.admin.reload')}
          </Button>
          <Button type="primary" loading={saving} onClick={() => void save()} data-testid="support-save">
            {t('support.admin.save')}
          </Button>
        </Space>
      </div>

      <Alert type="info" showIcon message={t('support.admin.secretsNote')} style={{ marginBottom: 16 }} />

      <Card loading={loading} className="supcfg-card">
        <div className="supcfg-switch">
          <Switch checked={draft.enabled} onChange={(v) => set('enabled', v)} data-testid="support-enabled" />
          <div>
            <strong>{t('support.admin.enabled')}</strong>
            <div className="supcfg-field__hint">{t('support.admin.enabledHint')}</div>
          </div>
        </div>
        <div className="supcfg-grid" style={{ marginTop: 16 }}>
          {field(
            t('support.admin.publicBase'),
            <Input
              value={draft.publicBaseUrl}
              placeholder={view?.baseUrl}
              onChange={(e) => set('publicBaseUrl', e.target.value)}
              data-testid="support-public-base"
            />,
            <>
              {t('support.admin.publicBaseHint')}{' '}
              <Link to={view?.systemSettingsPath || '/admin/system'}>{t('support.admin.openSystemSettings')}</Link>
            </>,
            true,
          )}
        </div>
      </Card>

      <Card
        loading={loading}
        className="supcfg-card"
        title={
          <ChannelCardHead
            title={t('support.admin.chatwoot.title')}
            subtitle="chatwoot"
            icon={<CommentOutlined aria-hidden />}
            accent="#1f93ff"
          />
        }
      >
        <p className="supcfg-desc">{t('support.admin.chatwoot.desc')}</p>
        <div className="supcfg-grid">
          {field(
            t('support.admin.chatwoot.baseUrl'),
            <Input
              value={draft.chatwoot.baseUrl}
              placeholder="https://chat.example.com"
              onChange={(e) => set('chatwoot', { baseUrl: e.target.value })}
              data-testid="support-cw-base"
            />,
          )}
          {field(
            t('support.admin.chatwoot.accountId'),
            <Input value={draft.chatwoot.accountId} onChange={(e) => set('chatwoot', { accountId: e.target.value })} />,
          )}
          {field(
            t('support.admin.chatwoot.websiteToken'),
            <Input
              value={draft.chatwoot.websiteToken}
              onChange={(e) => set('chatwoot', { websiteToken: e.target.value })}
              data-testid="support-cw-website"
            />,
          )}
          {field(
            t('support.admin.chatwoot.identityKey'),
            secretInput(draft.chatwoot.identityKey, (v) => set('chatwoot', { identityKey: v }), 'support-cw-identity'),
            t('support.admin.chatwoot.identityHint'),
          )}
          {field(
            t('support.admin.chatwoot.apiToken'),
            secretInput(draft.chatwoot.apiToken, (v) => set('chatwoot', { apiToken: v }), 'support-cw-api'),
            t('support.admin.chatwoot.apiTokenHint'),
          )}
        </div>

        <div className="supcfg-dash">
          <strong>{t('support.admin.chatwoot.dashboardTitle')}</strong>
          <p className="supcfg-desc">{t('support.admin.chatwoot.dashboardHint')}</p>
          {view?.dashboardAppUrl ? (
            <Space.Compact style={{ width: '100%' }}>
              <Input readOnly value={view.dashboardAppUrl} data-testid="support-dash-url" />
              <Button icon={<CopyOutlined />} onClick={() => void copy(view.dashboardAppUrl!)}>
                {t('support.admin.chatwoot.copy')}
              </Button>
              <Button
                onClick={() => {
                  set('chatwoot', { dashboardKey: '' })
                  message.info(t('support.admin.chatwoot.regenerated'))
                }}
              >
                {t('support.admin.chatwoot.regenerate')}
              </Button>
            </Space.Compact>
          ) : (
            <Text type="secondary">{t('support.admin.chatwoot.regenerated')}</Text>
          )}
        </div>
      </Card>

      <Card
        loading={loading}
        className="supcfg-card"
        title={
          <ChannelCardHead
            title={t('support.admin.telegram.title')}
            subtitle="telegram"
            icon={<SendOutlined aria-hidden />}
            accent="#26a5e4"
            extra={
              <Switch
                checked={draft.telegram.enabled}
                onChange={(v) => set('telegram', { enabled: v })}
                data-testid="support-tg-enabled"
              />
            }
          />
        }
      >
        <p className="supcfg-desc">{t('support.admin.telegram.desc')}</p>
        {draft.telegram.botUsername ? (
          <div className="supcfg-switch">
            <Tag color="blue" data-testid="support-tg-bot">
              @{draft.telegram.botUsername}
            </Tag>
          </div>
        ) : null}
        <div className="supcfg-grid" style={{ marginTop: 14 }}>
          {field(
            t('support.admin.telegram.botToken'),
            secretInput(draft.telegram.botToken, (v) => set('telegram', { botToken: v }), 'support-tg-token', '123456:ABC…'),
          )}
        </div>
        <Space style={{ marginTop: 14 }} wrap>
          <Button loading={busy === 'register'} onClick={() => void registerTelegram()} disabled={!draft.telegram.botToken} data-testid="support-tg-register">
            {t('support.admin.telegram.register')}
          </Button>
          {view?.webhookUrl && (
            <Text type="secondary" copyable={{ text: view.webhookUrl }}>
              {t('support.admin.telegram.webhookUrl')}: {view.webhookUrl}
            </Text>
          )}
        </Space>
      </Card>

      <Card
        loading={loading}
        className="supcfg-card"
        data-testid="support-discord-card"
        title={
          <ChannelCardHead
            title={t('support.admin.discord.title')}
            subtitle="discord"
            icon={<DiscordOutlined aria-hidden />}
            accent="#5865f2"
            extra={
              <Switch
                checked={draft.discord?.enabled}
                onChange={(v) => set('discord', { enabled: v })}
                data-testid="support-dc-enabled"
              />
            }
          />
        }
      >
        <p className="supcfg-desc">{t('support.admin.discord.desc')}</p>
        <div className="supcfg-grid" style={{ marginTop: 14 }}>
          {field(
            t('support.admin.discord.botToken'),
            secretInput(draft.discord?.botToken || '', (v) => set('discord', { botToken: v }), 'support-dc-token'),
          )}
          {field(
            t('support.admin.discord.publicKey'),
            <Input
              value={draft.discord?.publicKey || ''}
              onChange={(e) => set('discord', { publicKey: e.target.value })}
              data-testid="support-dc-pubkey"
              placeholder="hex public key"
            />,
          )}
          {field(
            t('support.admin.discord.applicationId'),
            <Input
              value={draft.discord?.applicationId || ''}
              onChange={(e) => set('discord', { applicationId: e.target.value })}
              data-testid="support-dc-appid"
            />,
          )}
          {field(
            t('support.admin.discord.guildId'),
            <Input value={draft.discord?.guildId || ''} onChange={(e) => set('discord', { guildId: e.target.value })} />,
          )}
          {field(
            t('support.admin.discord.supportChannelId'),
            <Input
              value={draft.discord?.supportChannelId || ''}
              onChange={(e) => set('discord', { supportChannelId: e.target.value })}
            />,
          )}
          {field(
            t('support.admin.discord.opsWebhookUrl'),
            secretInput(draft.discord?.opsWebhookUrl || '', (v) => set('discord', { opsWebhookUrl: v }), 'support-dc-ops'),
          )}
          {field(
            t('support.admin.discord.inboxId'),
            <Input
              value={draft.chatwoot.inboxId || ''}
              onChange={(e) => set('chatwoot', { inboxId: e.target.value })}
              data-testid="support-dc-inbox"
            />,
          )}
        </div>
        <div className="supcfg-switch" style={{ marginTop: 12 }}>
          <Switch
            checked={!!draft.discord?.relayEnabled}
            onChange={(v) => set('discord', { relayEnabled: v })}
            data-testid="support-dc-relay"
          />
          <span>{t('support.admin.discord.relayEnabled')}</span>
        </div>
        <div className="supcfg-switch" style={{ marginTop: 8 }}>
          <Switch
            checked={!!draft.discord?.gatewayEnabled}
            onChange={(v) => set('discord', { gatewayEnabled: v })}
            data-testid="support-dc-gateway"
          />
          <span>{t('support.admin.discord.gatewayEnabled')}</span>
        </div>
        {view?.discordInteractionsUrl && (
          <Text type="secondary" copyable={{ text: view.discordInteractionsUrl }} style={{ display: 'block', marginTop: 12 }}>
            {t('support.admin.discord.interactionsUrl')}: {view.discordInteractionsUrl}
          </Text>
        )}
        {view?.chatwootWebhookUrl && (
          <Text type="secondary" copyable={{ text: view.chatwootWebhookUrl }} style={{ display: 'block', marginTop: 8 }}>
            {t('support.admin.discord.chatwootWebhookUrl')}: {view.chatwootWebhookUrl}
          </Text>
        )}
      </Card>

      <Card
        loading={loading}
        className="supcfg-card"
        title={
          <ChannelCardHead
            title={t('support.admin.email.title')}
            subtitle="email"
            icon={<MailOutlined aria-hidden />}
            accent="#f0b232"
            ink="dark"
            extra={
              <Switch
                checked={draft.email.enabled}
                onChange={(v) => set('email', { enabled: v })}
                data-testid="support-email-enabled"
              />
            }
          />
        }
      >
        <p className="supcfg-desc">{t('support.admin.email.desc')}</p>
        {view && (
          <Alert
            style={{ marginTop: 12 }}
            type={view.smtp ? 'success' : 'warning'}
            showIcon
            message={
              view.smtp ? (
                <>
                  {t('support.admin.email.smtpReady')}{' '}
                  <Link to={view.systemSettingsPath || '/admin/system'}>{t('support.admin.openSystemSettings')}</Link>
                </>
              ) : (
                <>
                  {t('support.admin.email.smtpMissing')}{' '}
                  <Link to={view.systemSettingsPath || '/admin/system'}>{t('support.admin.openSystemSettings')}</Link>
                </>
              )
            }
          />
        )}
      </Card>

      <Card
        loading={loading}
        className="supcfg-card"
        title={
          <ChannelCardHead
            title={t('support.admin.webhook.title')}
            subtitle="webhook"
            icon={<ApiOutlined aria-hidden />}
            accent="#949ba4"
            extra={
              <Switch
                checked={draft.webhook.enabled}
                onChange={(v) => set('webhook', { enabled: v })}
                data-testid="support-wh-enabled"
              />
            }
          />
        }
      >
        <p className="supcfg-desc">{t('support.admin.webhook.desc')}</p>
        <div className="supcfg-grid" style={{ marginTop: 14 }}>
          {field(
            t('support.admin.webhook.url'),
            secretInput(draft.webhook.url, (v) => set('webhook', { url: v }), 'support-wh-url', 'https://hooks.example.com/…'),
          )}
          {field(
            t('support.admin.webhook.secret'),
            secretInput(draft.webhook.secret, (v) => set('webhook', { secret: v }), 'support-wh-secret'),
            t('support.admin.webhook.signHint'),
          )}
        </div>
      </Card>

      <Card loading={loading} title={t('support.admin.channels.title')} className="supcfg-card">
        <p className="supcfg-desc">{t('support.admin.channels.desc')}</p>
        <ol className="supcfg-order" data-testid="support-channels">
          {draft.channels.map((ch, i) => (
            <li key={ch}>
              <span>{t(`support.admin.channels.${ch}`)}</span>
              <Space size={4}>
                <Button size="small" icon={<ArrowUpOutlined />} disabled={i === 0} aria-label={t('support.admin.channels.up')} onClick={() => move(ch, -1)} />
                <Button size="small" icon={<ArrowDownOutlined />} disabled={i === draft.channels.length - 1} aria-label={t('support.admin.channels.down')} onClick={() => move(ch, 1)} />
              </Space>
            </li>
          ))}
        </ol>
        <Space style={{ marginTop: 14 }} wrap>
          <Button loading={busy === 'test'} onClick={() => void sendTest()} data-testid="support-test">
            {t('support.admin.test.button')}
          </Button>
        </Space>
        {attempts && (
          <div className="supcfg-test" data-testid="support-test-result">
            {attempts.length === 0 ? (
              <Alert type="warning" showIcon message={t('support.admin.test.none')} />
            ) : (
              attempts.map((a, i) => (
                <div key={i}>
                  <Tag color={a.status === 'sent' ? 'success' : 'error'}>{t(`support.status.${a.status}`)}</Tag>
                  {t(`support.channel.${a.channel}`, { defaultValue: a.channel })}
                  {a.error ? <Text type="secondary"> — {a.error}</Text> : null}
                </div>
              ))
            )}
          </div>
        )}
      </Card>

      <h3 className="section-title">{t('support.admin.log.title')}</h3>
      <Table<NotificationLogRow>
        rowKey="id"
        size="middle"
        loading={logLoading}
        dataSource={logs}
        locale={{ emptyText: <EmptyState compact title={t('support.admin.log.empty')} /> }}
        pagination={{ current: logPage, pageSize: 10, total: logTotal, showSizeChanger: false, onChange: setLogPage }}
        columns={[
          { title: t('support.admin.log.time'), dataIndex: 'createdAt', width: 170, render: (v: string) => dayjs(v).format('YYYY-MM-DD HH:mm:ss') },
          { title: t('support.admin.log.user'), dataIndex: 'username', width: 130, render: (v: string) => v || '—' },
          { title: t('support.admin.log.event'), dataIndex: 'event', render: (v: string) => t(`support.event.${v}`, { defaultValue: v }) },
          { title: t('support.admin.log.channel'), dataIndex: 'channel', render: (v: string) => t(`support.channel.${v}`, { defaultValue: v }) },
          {
            title: t('support.admin.log.status'),
            dataIndex: 'status',
            width: 110,
            render: (v: string) => <Tag color={v === 'sent' ? 'success' : v === 'failed' ? 'error' : 'default'}>{t(`support.status.${v}`, { defaultValue: v })}</Tag>,
          },
          { title: t('support.admin.log.error'), dataIndex: 'error', ellipsis: true, render: (v: string) => v || '—' },
        ]}
      />
    </div>
  )
}
