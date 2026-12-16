import { useCallback, useEffect, useState } from 'react'
import {
  Alert,
  Button,
  Card,
  Input,
  InputNumber,
  Select,
  Space,
  Switch,
  Tabs,
  Tag,
  Typography,
  message,
} from 'antd'
import { ReloadOutlined, SendOutlined } from '@ant-design/icons'
import {
  MASKED_SECRET,
  normalizeSystemSettings,
  systemSettingsApi,
  type SystemSettings,
  type SystemSettingsEffective,
} from '@/api/systemSettings'
import InviteCodesPanel from './InviteCodesPanel'
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'
import './SystemSettingsPage.scss'

const { Text } = Typography

const OAUTH_IDS = ['github', 'google', 'discord'] as const

export default function SystemSettingsPage() {
  const { t } = useI18n(['system', 'common'])
  const [draft, setDraft] = useState<SystemSettings>(() => normalizeSystemSettings())
  const [effective, setEffective] = useState<SystemSettingsEffective | null>(null)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [masked, setMasked] = useState(false)
  const [testTo, setTestTo] = useState('')

  const apply = useCallback((data: { settings?: SystemSettings; effective?: SystemSettingsEffective; masked?: boolean }) => {
    setMasked(!!data.masked)
    setEffective(data.effective ?? null)
    if (data.settings) setDraft(normalizeSystemSettings(data.settings))
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      apply((await systemSettingsApi.get()).data)
    } finally {
      setLoading(false)
    }
  }, [apply])

  useEffect(() => {
    void load()
  }, [load])

  const save = async () => {
    setSaving(true)
    try {
      const res = await systemSettingsApi.put(draft)
      apply({ settings: res.data.settings, effective: effective ?? undefined })
      message.success(t('system.settings.saved'))
      await load()
    } finally {
      setSaving(false)
    }
  }

  const testSMTP = async () => {
    setTesting(true)
    try {
      const res = await systemSettingsApi.testSMTP(testTo.trim() || undefined)
      message.success(t('system.settings.smtp.testSent', { to: res.data.to }))
    } finally {
      setTesting(false)
    }
  }

  const secretInput = (value: string, onChange: (v: string) => void, testId: string) => (
    <Input.Password
      value={value}
      autoComplete="off"
      data-testid={testId}
      onChange={(e) => onChange(e.target.value)}
      onFocus={(e) => value === MASKED_SECRET && e.target.select()}
    />
  )

  const field = (label: string, control: React.ReactNode, hint?: string) => (
    <div className="syscfg-field">
      <label className="syscfg-field__label">{label}</label>
      {control}
      {hint && (
        <Text type="secondary" className="syscfg-field__hint">
          {hint}
        </Text>
      )}
    </div>
  )

  if (masked) {
    return (
      <div className="resource-page admin-page system-settings" data-testid="system-settings-page">
        <div className="page-header">
          <div>
            <h1>{t('system.settings.title')}</h1>
            <p className="subtitle">{t('system.settings.subtitle')}</p>
          </div>
        </div>
        <Alert type="info" showIcon message={t('system.settings.demoReadonly')} />
      </div>
    )
  }

  const srcTag = (src?: string) => {
    if (!src || src === 'none') return <Tag>{t('system.settings.source.none')}</Tag>
    if (src === 'db') return <Tag color="blue">{t('system.settings.source.db')}</Tag>
    return <Tag color="default">{t('system.settings.source.env')}</Tag>
  }

  return (
    <div className="resource-page admin-page system-settings" data-testid="system-settings-page">
      <div className="page-header">
        <div>
          <h1>{t('system.settings.title')}</h1>
          <p className="subtitle">{t('system.settings.subtitle')}</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => void load()}>
            {t('system.settings.reload')}
          </Button>
          <Button type="primary" loading={saving} onClick={() => void save()} data-testid="system-settings-save">
            {t('system.settings.save')}
          </Button>
        </Space>
      </div>

      <Alert type="info" showIcon message={t('system.settings.secretsNote')} style={{ marginBottom: 16 }} />

      {effective && !effective.publicBaseUrl && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('system.settings.publicUrlMissing')}
          data-testid="sys-public-url-missing"
        />
      )}

      {effective && (
        <Card size="small" className="syscfg-status" loading={loading}>
          <Space wrap size="middle">
            <span>
              {t('system.settings.status.publicUrl')}: {srcTag(effective.source.publicBaseUrl)}{' '}
              <Text code>{effective.publicBaseUrl || '—'}</Text>
            </span>
            <span>
              {t('system.settings.status.smtp')}: {srcTag(effective.source.smtp)}{' '}
              {effective.smtpConfigured ? (
                <Tag color="success">{t('system.settings.status.ready')}</Tag>
              ) : (
                <Tag>{t('system.settings.status.missing')}</Tag>
              )}
            </span>
            <span>
              {t('system.settings.status.turnstile')}:{' '}
              {effective.turnstileConfigured ? (
                <Tag color="success">{t('system.settings.status.ready')}</Tag>
              ) : (
                <Tag>{t('system.settings.status.missing')}</Tag>
              )}
            </span>
            <span>
              OAuth:{' '}
              {effective.oauth.length
                ? effective.oauth.map((id) => (
                    <Tag key={id} color="blue">
                      {id}
                    </Tag>
                  ))
                : <Tag>{t('system.settings.status.missing')}</Tag>}
            </span>
          </Space>
        </Card>
      )}

      <Tabs
        className="syscfg-tabs"
        items={[
          {
            key: 'mail',
            label: t('system.settings.tabs.mail'),
            children: (
              <Card loading={loading} className="syscfg-card">
                <div className="syscfg-grid">
                  {field(
                    t('system.settings.smtp.host'),
                    <Input
                      value={draft.smtp.host}
                      onChange={(e) => setDraft((d) => ({ ...d, smtp: { ...d.smtp, host: e.target.value } }))}
                      data-testid="sys-smtp-host"
                    />,
                  )}
                  {field(
                    t('system.settings.smtp.port'),
                    <InputNumber
                      min={1}
                      max={65535}
                      style={{ width: '100%' }}
                      value={draft.smtp.port || undefined}
                      onChange={(v) => setDraft((d) => ({ ...d, smtp: { ...d.smtp, port: Number(v) || 0 } }))}
                    />,
                  )}
                  {field(
                    t('system.settings.smtp.user'),
                    <Input
                      value={draft.smtp.user}
                      onChange={(e) => setDraft((d) => ({ ...d, smtp: { ...d.smtp, user: e.target.value } }))}
                      autoComplete="off"
                    />,
                  )}
                  {field(
                    t('system.settings.smtp.password'),
                    secretInput(
                      draft.smtp.password,
                      (v) => setDraft((d) => ({ ...d, smtp: { ...d.smtp, password: v } })),
                      'sys-smtp-password',
                    ),
                  )}
                  {field(
                    t('system.settings.smtp.from'),
                    <Input
                      value={draft.smtp.from}
                      onChange={(e) => setDraft((d) => ({ ...d, smtp: { ...d.smtp, from: e.target.value } }))}
                      placeholder="noreply@example.com"
                      data-testid="sys-smtp-from"
                    />,
                  )}
                  {field(
                    t('system.settings.smtp.tls'),
                    <Select
                      style={{ width: '100%' }}
                      value={draft.smtp.tls || 'starttls'}
                      options={[
                        { value: 'starttls', label: 'STARTTLS (587)' },
                        { value: 'tls', label: 'TLS (465)' },
                        { value: 'none', label: 'None' },
                      ]}
                      onChange={(v) => setDraft((d) => ({ ...d, smtp: { ...d.smtp, tls: v } }))}
                    />,
                  )}
                </div>
                <div className="syscfg-test">
                  <Input
                    style={{ maxWidth: 280 }}
                    value={testTo}
                    onChange={(e) => setTestTo(e.target.value)}
                    placeholder={t('system.settings.smtp.testToPlaceholder')}
                    data-testid="sys-smtp-test-to"
                  />
                  <Button icon={<SendOutlined />} loading={testing} onClick={() => void testSMTP()} data-testid="sys-smtp-test">
                    {t('system.settings.smtp.test')}
                  </Button>
                </div>
              </Card>
            ),
          },
          {
            key: 'public',
            label: t('system.settings.tabs.public'),
            children: (
              <Card loading={loading} className="syscfg-card">
                <div className="syscfg-grid">
                  {field(
                    t('system.settings.publicBaseUrl'),
                    <Input
                      value={draft.publicBaseUrl}
                      onChange={(e) => setDraft((d) => ({ ...d, publicBaseUrl: e.target.value }))}
                      placeholder="https://panel.example.com"
                      data-testid="sys-public-base"
                    />,
                    t('system.settings.publicBaseUrlHint'),
                  )}
                  {field(
                    t('system.settings.turnstile.siteKey'),
                    <Input
                      value={draft.turnstile.siteKey}
                      onChange={(e) => setDraft((d) => ({ ...d, turnstile: { ...d.turnstile, siteKey: e.target.value } }))}
                      data-testid="sys-turnstile-site"
                    />,
                  )}
                  {field(
                    t('system.settings.turnstile.secret'),
                    secretInput(
                      draft.turnstile.secret,
                      (v) => setDraft((d) => ({ ...d, turnstile: { ...d.turnstile, secret: v } })),
                      'sys-turnstile-secret',
                    ),
                  )}
                </div>
                <Typography.Title level={5} style={{ marginTop: 24 }}>
                  {t('system.settings.login.title')}
                </Typography.Title>
                <p className="syscfg-desc">{t('system.settings.login.hint')}</p>
                <div className="syscfg-grid">
                  {field(
                    t('system.settings.login.maxFails'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.login.maxFails || undefined}
                      placeholder={String(effective?.loginDefaults.maxFails ?? 5)}
                      onChange={(v) => setDraft((d) => ({ ...d, login: { ...d.login, maxFails: Number(v) || 0 } }))}
                    />,
                  )}
                  {field(
                    t('system.settings.login.lockSeconds'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.login.lockSeconds || undefined}
                      placeholder={String(effective?.loginDefaults.lockSeconds ?? 900)}
                      onChange={(v) => setDraft((d) => ({ ...d, login: { ...d.login, lockSeconds: Number(v) || 0 } }))}
                    />,
                  )}
                  {field(
                    t('system.settings.login.captchaAfter'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.login.captchaAfter || undefined}
                      placeholder={String(effective?.loginDefaults.captchaAfter ?? 3)}
                      onChange={(v) => setDraft((d) => ({ ...d, login: { ...d.login, captchaAfter: Number(v) || 0 } }))}
                    />,
                  )}
                  {field(
                    t('system.settings.login.ipMaxFails'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.login.ipMaxFails || undefined}
                      placeholder={String(effective?.loginDefaults.ipMaxFails ?? 20)}
                      onChange={(v) => setDraft((d) => ({ ...d, login: { ...d.login, ipMaxFails: Number(v) || 0 } }))}
                    />,
                  )}
                  {field(
                    t('system.settings.login.ipRpm'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.login.ipRpm || undefined}
                      placeholder={String(effective?.loginDefaults.ipRpm ?? 120)}
                      onChange={(v) => setDraft((d) => ({ ...d, login: { ...d.login, ipRpm: Number(v) || 0 } }))}
                    />,
                  )}
                </div>
              </Card>
            ),
          },
          {
            key: 'auth',
            label: t('system.settings.tabs.auth'),
            children: (
              <Card loading={loading} className="syscfg-card">
                <p className="syscfg-desc">{t('system.settings.auth.desc')}</p>
                <div className="syscfg-grid">
                  {field(
                    t('system.settings.auth.registration'),
                    <Select
                      style={{ width: '100%' }}
                      value={draft.auth.registration || 'open'}
                      onChange={(v) => setDraft((d) => ({ ...d, auth: { ...d.auth, registration: v } }))}
                      options={[
                        { value: 'open', label: t('system.settings.auth.regOpen') },
                        { value: 'invite', label: t('system.settings.auth.regInvite') },
                        { value: 'closed', label: t('system.settings.auth.regClosed') },
                      ]}
                      data-testid="sys-auth-registration"
                    />,
                    t('system.settings.auth.registrationHint'),
                  )}
                  {field(
                    t('system.settings.auth.qrEnabled'),
                    <Switch
                      checked={!draft.auth.qrDisabled}
                      onChange={(checked) =>
                        setDraft((d) => ({ ...d, auth: { ...d.auth, qrDisabled: !checked } }))
                      }
                      data-testid="sys-auth-qr"
                    />,
                    t('system.settings.auth.qrHint'),
                  )}
                </div>
                <Typography.Title level={5} style={{ marginTop: 24 }}>
                  {t('system.settings.auth.invitesTitle')}
                </Typography.Title>
                <p className="syscfg-desc">{t('system.settings.auth.invitesHint')}</p>
                <InviteCodesPanel />
              </Card>
            ),
          },
          {
            key: 'oauth',
            label: t('system.settings.tabs.oauth'),
            children: (
              <Card loading={loading} className="syscfg-card">
                <p className="syscfg-desc">{t('system.settings.oauth.desc')}</p>
                {OAUTH_IDS.map((id) => (
                  <div key={id} className="syscfg-oauth">
                    <Typography.Title level={5}>{id}</Typography.Title>
                    <div className="syscfg-grid">
                      {field(
                        t('system.settings.oauth.clientId'),
                        <Input
                          value={draft.oauth[id]?.clientId ?? ''}
                          onChange={(e) =>
                            setDraft((d) => ({
                              ...d,
                              oauth: { ...d.oauth, [id]: { ...d.oauth[id], clientId: e.target.value } },
                            }))
                          }
                          data-testid={`sys-oauth-${id}-id`}
                        />,
                      )}
                      {field(
                        t('system.settings.oauth.clientSecret'),
                        secretInput(
                          draft.oauth[id]?.clientSecret ?? '',
                          (v) =>
                            setDraft((d) => ({
                              ...d,
                              oauth: { ...d.oauth, [id]: { ...d.oauth[id], clientSecret: v } },
                            })),
                          `sys-oauth-${id}-secret`,
                        ),
                      )}
                    </div>
                  </div>
                ))}
              </Card>
            ),
          },
          {
            key: 'runtime',
            label: t('system.settings.tabs.runtime'),
            children: (
              <Card loading={loading} className="syscfg-card">
                <Typography.Title level={5}>{t('system.settings.limits.title')}</Typography.Title>
                <p className="syscfg-desc">{t('system.settings.limits.hint')}</p>
                <div className="syscfg-grid">
                  {(
                    [
                      ['defaultRpm', 'defaultRpm'],
                      ['defaultTpm', 'defaultTpm'],
                      ['defaultConcurrency', 'defaultConcurrency'],
                      ['userRpm', 'userRpm'],
                      ['userTpm', 'userTpm'],
                      ['userConcurrency', 'userConcurrency'],
                      ['defaultMaxTokens', 'defaultMaxTokens'],
                    ] as const
                  ).map(([key, labelKey]) =>
                    field(
                      t(`system.settings.limits.${labelKey}`),
                      <InputNumber
                        min={0}
                        style={{ width: '100%' }}
                        value={draft.limits[key] || undefined}
                        placeholder={String(effective?.limitsDefaults?.[key] ?? effective?.limits?.[key] ?? '')}
                        onChange={(v) =>
                          setDraft((d) => ({ ...d, limits: { ...d.limits, [key]: Number(v) || 0 } }))
                        }
                        data-testid={`sys-limits-${key}`}
                      />,
                    ),
                  )}
                </div>
                <Typography.Title level={5} style={{ marginTop: 24 }}>
                  {t('system.settings.runtime.title')}
                </Typography.Title>
                <p className="syscfg-desc">{t('system.settings.runtime.hint')}</p>
                <div className="syscfg-grid">
                  {field(
                    t('system.settings.runtime.trustedProxyHops'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.runtime.trustedProxyHops || undefined}
                      placeholder={String(effective?.runtimeDefaults?.trustedProxyHops ?? 1)}
                      onChange={(v) =>
                        setDraft((d) => ({
                          ...d,
                          runtime: { ...d.runtime, trustedProxyHops: Number(v) || 0 },
                        }))
                      }
                    />,
                  )}
                  {field(
                    t('system.settings.runtime.holdMaxAgeSec'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.runtime.holdMaxAgeSec || undefined}
                      placeholder={String(effective?.runtimeDefaults?.holdMaxAgeSec ?? 600)}
                      onChange={(v) =>
                        setDraft((d) => ({
                          ...d,
                          runtime: { ...d.runtime, holdMaxAgeSec: Number(v) || 0 },
                        }))
                      }
                    />,
                  )}
                  {field(
                    t('system.settings.runtime.holdJanitorIntervalSec'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      value={draft.runtime.holdJanitorIntervalSec || undefined}
                      placeholder={String(effective?.runtimeDefaults?.holdJanitorIntervalSec ?? 60)}
                      onChange={(v) =>
                        setDraft((d) => ({
                          ...d,
                          runtime: { ...d.runtime, holdJanitorIntervalSec: Number(v) || 0 },
                        }))
                      }
                    />,
                  )}
                  {field(
                    t('system.settings.runtime.healthIntervalSec'),
                    <InputNumber
                      min={0}
                      style={{ width: '100%' }}
                      disabled={draft.runtime.healthDisabled}
                      value={draft.runtime.healthIntervalSec || undefined}
                      placeholder={String(effective?.runtimeDefaults?.healthIntervalSec ?? 60)}
                      onChange={(v) =>
                        setDraft((d) => ({
                          ...d,
                          runtime: { ...d.runtime, healthIntervalSec: Number(v) || 0 },
                        }))
                      }
                    />,
                  )}
                </div>
                <div className="syscfg-switch" style={{ marginTop: 16 }}>
                  <Switch
                    checked={draft.runtime.healthDisabled}
                    onChange={(v) => setDraft((d) => ({ ...d, runtime: { ...d.runtime, healthDisabled: v } }))}
                    data-testid="sys-health-disabled"
                  />
                  <span>{t('system.settings.runtime.healthDisabled')}</span>
                </div>
              </Card>
            ),
          },
        ]}
      />
    </div>
  )
}
