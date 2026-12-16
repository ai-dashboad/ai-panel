import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  Col,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  Progress,
  Row,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  message,
} from 'antd'
import {
  DeleteOutlined,
  EditOutlined,
  ExperimentOutlined,
  KeyOutlined,
  PlusOutlined,
  ReloadOutlined,
  CloseOutlined,
} from '@ant-design/icons'
import { providerApi, type ProviderPreset } from '@/api/provider'
import { routingApi, type RoutingMode } from '@/api/routing'
import type {
  Provider,
  ProviderApiKey,
  CreateProviderRequest,
  CreateProviderApiKeyRequest,
  KeyState,
} from '@/types/provider'
import { useI18n } from '@/i18n/useI18n'
import ProviderLogo from '@/components/ProviderLogo'
import ModelMappings from './ModelMappings'
import './ProvidersPage.scss'

interface RoutingConfig {
  mode: RoutingMode
  defaultProvider: string
  defaultGroupCode: string
  failover: string[]
}

const MODE_KEYS = [
  { value: 'direct' as const, labelKey: 'providers.direct' as const, descKey: 'providers.directHint' as const },
  { value: 'routing' as const, labelKey: 'providers.routing' as const, descKey: 'providers.routingHint' as const },
  { value: 'aggregation' as const, labelKey: 'providers.aggregation' as const, descKey: 'providers.aggregationHint' as const },
]

export default function ProvidersPage() {
  const { t } = useI18n(['providers', 'common'])
  const [providers, setProviders] = useState<Provider[]>([])
  const [apiKeys, setApiKeys] = useState<ProviderApiKey[]>([])
  const [presets, setPresets] = useState<ProviderPreset[]>([])
  const [routing, setRouting] = useState<RoutingConfig>({
    mode: 'direct',
    defaultProvider: 'openai',
    defaultGroupCode: 'openai-main',
    failover: [],
  })

  const [loading, setLoading] = useState(false)
  const [keysLoading, setKeysLoading] = useState(false)
  const [reloading, setReloading] = useState(false)
  const [discovering, setDiscovering] = useState('')
  const [selectedProvider, setSelectedProvider] = useState<Provider | null>(null)
  const [testingKey, setTestingKey] = useState<number | null>(null)

  const [keyModalOpen, setKeyModalOpen] = useState(false)
  const [editingKey, setEditingKey] = useState<ProviderApiKey | null>(null)
  const [keyForm] = Form.useForm()

  const [providerModalOpen, setProviderModalOpen] = useState(false)
  const [editingProvider, setEditingProvider] = useState<Provider | null>(null)
  const [providerForm] = Form.useForm()
  const [savingProvider, setSavingProvider] = useState(false)

  const [presetDrawerOpen, setPresetDrawerOpen] = useState(false)
  const [presetForm] = Form.useForm()
  const [discoveredModels, setDiscoveredModels] = useState<string[]>([])

  const loadProviders = async () => {
    setLoading(true)
    try {
      const res = await providerApi.listProviders()
      setProviders(res.data || [])
    } catch (err: any) {
      message.error(err?.message || t('providers.loadProvidersFail'))
    } finally {
      setLoading(false)
    }
  }

  const loadApiKeys = async () => {
    setKeysLoading(true)
    try {
      const res = await providerApi.listApiKeys()
      setApiKeys(res.data || [])
    } catch (err: any) {
      message.error(err?.message || t('providers.loadKeysFail'))
    } finally {
      setKeysLoading(false)
    }
  }

  const loadRouting = async () => {
    try {
      const res = await routingApi.getMode()
      setRouting({
        mode: res.data.mode || 'direct',
        defaultProvider: res.data.defaultProvider || 'openai',
        defaultGroupCode: res.data.defaultGroupCode || 'openai-main',
        failover: res.data.failover || [],
      })
    } catch {
      // keep defaults
    }
  }

  useEffect(() => {
    loadProviders()
    loadApiKeys()
    loadRouting()
  }, [])

  const handleSetMode = async (mode: RoutingMode) => {
    try {
      const res = await routingApi.setMode({ ...routing, mode })
      setRouting({
        mode: res.data.mode,
        defaultProvider: res.data.defaultProvider,
        defaultGroupCode: res.data.defaultGroupCode,
        failover: res.data.failover || [],
      })
      message.success(t('providers.routingMode', { mode }))
    } catch (err: any) {
      message.error(err?.message || t('providers.routingModeFail'))
    }
  }

  const handleSaveRouting = async (key: keyof RoutingConfig, value: any) => {
    try {
      const updated = { ...routing, [key]: value }
      const res = await routingApi.setMode(updated)
      setRouting({
        mode: res.data.mode,
        defaultProvider: res.data.defaultProvider,
        defaultGroupCode: res.data.defaultGroupCode,
        failover: res.data.failover || [],
      })
      message.success(t('providers.routingUpdated'))
    } catch (err: any) {
      message.error(err?.message || t('providers.routingFail'))
    }
  }

  const handleReload = async () => {
    setReloading(true)
    try {
      await providerApi.reloadKeyPool()
      message.success(t('providers.poolReloaded'))
      await loadApiKeys()
    } catch (err: any) {
      message.error(err?.message || t('providers.poolReloadFail'))
    } finally {
      setReloading(false)
    }
  }

  const handleToggleProvider = async (provider: Provider) => {
    try {
      await providerApi.updateProvider(provider.id, {
        name: provider.name,
        type: provider.type,
        enabled: provider.enabled,
      })
      message.success(provider.enabled ? t('providers.providerEnabled') : t('providers.providerDisabled'))
      await loadProviders()
    } catch (err: any) {
      message.error(err?.message || t('providers.updateProviderFail'))
      await loadProviders() // Revert
    }
  }

  const handleEditProvider = (provider: Provider) => {
    setEditingProvider(provider)
    providerForm.setFieldsValue({
      name: provider.name,
      type: provider.type,
      baseUrl: provider.baseUrl || '',
      priority: provider.priority,
      timeoutSeconds: provider.timeoutSeconds,
      retryCount: provider.retryCount,
      description: provider.description || '',
      healthProbe: provider.healthProbe ?? false,
    })
    setProviderModalOpen(true)
  }

  const handleSaveProvider = async () => {
    if (!editingProvider) return
    try {
      const values = await providerForm.validateFields()
      setSavingProvider(true)
      await providerApi.updateProvider(editingProvider.id, values as CreateProviderRequest)
      message.success(t('providers.providerUpdated'))
      setProviderModalOpen(false)
      await loadProviders()
    } catch (err: any) {
      if (err?.errorFields) return // validation error
      message.error(err?.message || t('providers.updateProviderFail'))
    } finally {
      setSavingProvider(false)
    }
  }

  const handleDiscoverModels = async (provider: Provider) => {
    setDiscovering(provider.type)
    try {
      const res = await providerApi.discoverModels(provider.type)
      message.success(
        t('providers.discoverResult', {
          name: provider.name,
          count: res.data.models?.length || 0,
          source: res.data.source,
        })
      )
      await loadProviders()
    } catch (err: any) {
      message.error(err?.message || t('providers.discoverFail'))
    } finally {
      setDiscovering('')
    }
  }

  const handleViewKeys = (provider: Provider) => {
    setSelectedProvider(provider)
  }

  const handleAddKey = () => {
    setEditingKey(null)
    keyForm.resetFields()
    keyForm.setFieldsValue({
      providerId: selectedProvider?.id || undefined,
      enabled: true,
      weight: 100,
      priority: 0,
      rateLimitPerMinute: 0,
      dailyQuota: 0,
    })
    setKeyModalOpen(true)
  }

  const handleEditKey = (key: ProviderApiKey) => {
    setEditingKey(key)
    keyForm.setFieldsValue({
      providerId: key.providerId,
      keyName: key.keyName,
      apiKey: '', // Don't show existing key
      baseUrl: key.baseUrl || '',
      enabled: key.enabled,
      weight: key.weight,
      priority: key.priority ?? 0,
      rateLimitPerMinute: key.rateLimitPerMinute ?? 0,
      dailyQuota: key.dailyQuota ?? 0,
    })
    setKeyModalOpen(true)
  }

  const handleSaveKey = async () => {
    try {
      const values = await keyForm.validateFields()
      const data: any = {
        providerId: values.providerId,
        keyName: values.keyName,
        baseUrl: values.baseUrl || '',
        enabled: values.enabled,
        weight: values.weight ?? 100,
        priority: values.priority ?? 0,
        // 0 = unlimited, so an explicit 0 must be sent (it is how a limit is removed again)
        rateLimitPerMinute: values.rateLimitPerMinute ?? 0,
        dailyQuota: values.dailyQuota ?? 0,
      }
      if (values.apiKey) data.apiKey = values.apiKey

      if (editingKey) {
        await providerApi.updateApiKey(editingKey.id, data)
        message.success(t('providers.keyUpdated'))
      } else {
        await providerApi.createApiKey(data as CreateProviderApiKeyRequest)
        message.success(t('providers.keyAdded'))
      }
      setKeyModalOpen(false)
      await loadApiKeys()
    } catch (err: any) {
      if (err?.errorFields) return // validation error
      message.error(err?.message || t('providers.saveKeyFail'))
    }
  }

  const handleTestKey = async (key: ProviderApiKey) => {
    setTestingKey(key.id)
    try {
      const res = await providerApi.testApiKey(key.providerId, key.id)
      const r = res.data
      if (r.ok) message.success(t('providers.testOk', { ms: r.latencyMs }))
      else if (r.inconclusive) message.info(t('providers.testInconclusive', { status: r.httpStatus }))
      else message.error(t('providers.testFail', { class: errorLabel(r.errorClass), status: r.httpStatus || '-' }))
      await Promise.all([loadApiKeys(), loadProviders()])
    } catch (err: any) {
      message.error(err?.message || t('providers.testError'))
    } finally {
      setTestingKey(null)
    }
  }

  const handleToggleKey = async (key: ProviderApiKey, enabled: boolean) => {
    try {
      await providerApi.updateApiKey(key.id, { enabled })
      await loadApiKeys()
    } catch (err: any) {
      message.error(err?.message || t('providers.saveKeyFail'))
      await loadApiKeys()
    }
  }

  const handleResetKey = async (key: ProviderApiKey) => {
    try {
      await providerApi.resetApiKeyStatus(key.id)
      message.success(t('providers.keyReset'))
      await loadApiKeys()
    } catch (err: any) {
      message.error(err?.message || t('providers.resetKeyFail'))
    }
  }

  const handleDeleteKey = async (key: ProviderApiKey) => {
    Modal.confirm({
      title: t('providers.deleteKey'),
      content: t('providers.deleteKeyContent', { name: key.keyName }),
      okText: t('providers.delete'),
      cancelText: t('common.cancel'),
      okType: 'danger',
      onOk: async () => {
        try {
          await providerApi.deleteApiKey(key.id)
          message.success(t('providers.keyDeleted'))
          await loadApiKeys()
        } catch (err: any) {
          message.error(err?.message || t('providers.deleteKeyFail'))
        }
      },
    })
  }

  const handleOpenPresetDrawer = async () => {
    setPresetDrawerOpen(true)
    setDiscoveredModels([])
    if (!presets.length) {
      try {
        const res = await providerApi.listPresets()
        setPresets(res.data || [])
      } catch (err: any) {
        message.error(t('providers.loadPresetsFail'))
      }
    }
  }

  const handlePresetSelect = (code: string) => {
    const preset = presets.find((p) => p.code === code)
    if (!preset) return
    presetForm.setFieldsValue({
      code: preset.code,
      name: preset.name,
      baseUrl: preset.baseUrl,
      protocol: preset.protocol,
    })
    setDiscoveredModels(preset.defaultModels || [])
  }

  const handleDiscoverPreset = async () => {
    const code = presetForm.getFieldValue('code')
    const apiKey = presetForm.getFieldValue('apiKey')
    if (!code) return

    setDiscovering(code)
    try {
      // Check if provider exists
      const existing = providers.find((p) => p.type === code)
      if (!existing) {
        message.info(t('providers.createFirstHint'))
        const preset = presets.find((p) => p.code === code)
        setDiscoveredModels(preset?.defaultModels || [])
        return
      }
      const res = await providerApi.discoverModels(code, apiKey || undefined)
      setDiscoveredModels(res.data.models || [])
      message.success(t('providers.foundModels', { count: res.data.models?.length || 0 }))
    } catch (err: any) {
      message.error(err?.message || t('providers.discoverFail'))
    } finally {
      setDiscovering('')
    }
  }

  const handleCreateFromPreset = async () => {
    try {
      const values = await presetForm.validateFields()
      setSavingProvider(true)
      await providerApi.createProvider({
        name: values.name,
        type: values.code,
        baseUrl: values.baseUrl,
        apiKey: values.apiKey,
        protocol: values.protocol,
      } as CreateProviderRequest)

      if (values.apiKey) {
        try {
          const res = await providerApi.discoverModels(values.code, values.apiKey)
          setDiscoveredModels(res.data.models || [])
        } catch {
          // optional
        }
      }
      message.success(t('providers.providerCreated'))
      setPresetDrawerOpen(false)
      await loadProviders()
    } catch (err: any) {
      if (err?.errorFields) return
      message.error(err?.message || t('providers.createFail'))
    } finally {
      setSavingProvider(false)
    }
  }

  const formatNumber = (num: number): string => {
    if (num >= 1000000) return (num / 1000000).toFixed(1) + 'M'
    if (num >= 1000) return (num / 1000).toFixed(1) + 'K'
    return String(num)
  }

  const STATE_COLOR: Record<KeyState, string> = {
    ready: 'success',
    cooldown: 'warning',
    invalid: 'error',
    quota_exhausted: 'orange',
    rate_limited: 'gold',
    disabled: 'default',
  }

  const STATE_LABEL: Record<KeyState, string> = {
    ready: 'providers.stateReady',
    cooldown: 'providers.stateCooldown',
    invalid: 'providers.stateInvalid',
    quota_exhausted: 'providers.stateQuota',
    rate_limited: 'providers.stateRateLimited',
    disabled: 'providers.stateDisabled',
  }

  const ERROR_LABEL: Record<string, string> = {
    rate_limited: 'providers.errRateLimited',
    server_error: 'providers.errServer',
    timeout: 'providers.errTimeout',
    network: 'providers.errNetwork',
    auth: 'providers.errAuth',
    other: 'providers.errOther',
  }

  const errorLabel = (cls: string): string => (ERROR_LABEL[cls] ? t(ERROR_LABEL[cls]) : cls || '—')

  const timeLeft = (until: string | null | undefined): string => {
    if (!until) return ''
    const sec = Math.max(0, Math.round((new Date(until).getTime() - Date.now()) / 1000))
    if (sec >= 3600) return `${Math.round(sec / 3600)}h`
    if (sec >= 60) return `${Math.round(sec / 60)}m`
    return `${sec}s`
  }

  const HEALTH_COLOR: Record<string, string> = { up: 'success', down: 'error', unknown: 'default' }
  const HEALTH_LABEL: Record<string, string> = {
    up: 'providers.healthUp',
    down: 'providers.healthDown',
    unknown: 'providers.healthUnknown',
  }

  const filteredKeys = selectedProvider
    ? apiKeys.filter((k) => k.providerId === selectedProvider.id)
    : apiKeys

  return (
    <div className="providers-page">
      <div className="page-header">
        <div className="page-header__title">
          <span className="channel-hash" aria-hidden>
            #
          </span>
          <h1>{t('providers.title')}</h1>
        </div>
        <div className="header-actions">
          <Button icon={<ReloadOutlined />} loading={reloading} onClick={handleReload}>
            {t('providers.reload')}
          </Button>
          <Button icon={<PlusOutlined />} onClick={handleOpenPresetDrawer} data-testid="add-from-preset">
            {t('providers.addPreset')}
          </Button>
          <Button type="primary" className="dc-cta" icon={<PlusOutlined />} onClick={handleAddKey}>
            {t('providers.addKey')}
          </Button>
        </div>
      </div>

      {/* Routing Mode Panel */}
      <div className="mode-panel">
        <div className="mode-tabs">
          {MODE_KEYS.map((m) => (
            <button
              key={m.value}
              className={`mode-tab ${routing.mode === m.value ? 'active' : ''}`}
              onClick={() => handleSetMode(m.value)}
            >
              <strong>{t(m.labelKey)}</strong>
              <span>{t(m.descKey)}</span>
            </button>
          ))}
        </div>
        {routing.mode !== 'direct' && (
          <div className="mode-config">
            <Form layout="inline">
              {routing.mode === 'routing' && (
                <>
                  <Form.Item label={t('providers.defaultProvider')}>
                    <Input
                      value={routing.defaultProvider}
                      style={{ width: 160 }}
                      onChange={(e) => handleSaveRouting('defaultProvider', e.target.value)}
                    />
                  </Form.Item>
                  <Form.Item label={t('providers.failoverCsv')}>
                    <Input
                      value={routing.failover.join(', ')}
                      style={{ width: 260 }}
                      onChange={(e) =>
                        handleSaveRouting(
                          'failover',
                          e.target.value
                            .split(',')
                            .map((s) => s.trim())
                            .filter(Boolean)
                        )
                      }
                    />
                  </Form.Item>
                </>
              )}
              {routing.mode === 'aggregation' && (
                <Form.Item label={t('providers.defaultGroup')}>
                  <Input
                    value={routing.defaultGroupCode}
                    style={{ width: 180 }}
                    onChange={(e) => handleSaveRouting('defaultGroupCode', e.target.value)}
                  />
                </Form.Item>
              )}
            </Form>
          </div>
        )}
      </div>

      {/* Provider Cards */}
      <Row gutter={[20, 20]} style={{ marginBottom: 32 }} className="providers-grid">
        {providers.map((provider) => (
          <Col key={provider.id} xs={24} sm={12} md={8} lg={6}>
            <Card
              className={`provider-card ${!provider.enabled ? 'disabled' : ''}`}
              loading={loading}
            >
              <div className="provider-header">
                <div className="provider-info">
                  <ProviderLogo type={provider.type} size={44} title={provider.name} />
                  <div className="provider-meta">
                    <h3 title={provider.name}>
                      {provider.name.replace(/^["'«»]+|["'»«]+$/g, '').trim() || provider.name}
                    </h3>
                    <span className="provider-type" title={provider.type}>
                      {provider.type}
                    </span>
                  </div>
                </div>
                <Switch
                  className="provider-toggle"
                  checked={provider.enabled}
                  onChange={(checked) => handleToggleProvider({ ...provider, enabled: checked })}
                />
              </div>

              <div className="provider-health" data-testid={`provider-health-${provider.type}`}>
                <Tooltip
                  title={
                    provider.healthCheckedAt
                      ? t('providers.healthCheckedAt', { time: new Date(provider.healthCheckedAt).toLocaleString() })
                      : t('providers.healthNeverChecked')
                  }
                >
                  <Tag color={HEALTH_COLOR[provider.healthStatus || 'unknown']}>
                    {t(HEALTH_LABEL[provider.healthStatus || 'unknown'])}
                    {provider.healthStatus === 'down' && provider.healthError ? ` · ${errorLabel(provider.healthError)}` : ''}
                  </Tag>
                </Tooltip>
                {provider.circuitOpenUntil && (
                  <Tag color="volcano">{t('providers.circuitOpen', { time: timeLeft(provider.circuitOpenUntil) })}</Tag>
                )}
                {provider.healthProbe && <Tag color="blue">{t('providers.probeOn')}</Tag>}
              </div>

              <div className="provider-stats">
                <div className="stat">
                  <span className="stat-value">{provider.activeKeyCount}</span>
                  <span className="stat-label">{t('providers.activeKeys')}</span>
                </div>
                <div className="stat">
                  <span className="stat-value">{provider.keyCount}</span>
                  <span className="stat-label">{t('providers.totalKeys')}</span>
                </div>
                <div className="stat">
                  <span className="stat-value">{provider.models?.length || 0}</span>
                  <span className="stat-label">{t('providers.models')}</span>
                </div>
              </div>

              <div className="provider-models">
                {(provider.models || []).slice(0, 3).map((model) => (
                  <Tag key={model} color="blue">
                    {model}
                  </Tag>
                ))}
                {(provider.models?.length || 0) > 3 && (
                  <Tag color="blue">{t('providers.more', { n: provider.models.length - 3 })}</Tag>
                )}
              </div>

              <Space size="small" className="provider-actions">
                <Button size="small" icon={<KeyOutlined />} onClick={() => handleViewKeys(provider)}>
                  {t('providers.keys')}
                </Button>
                <Button
                  size="small"
                  loading={discovering === provider.type}
                  onClick={() => handleDiscoverModels(provider)}
                >
                  {t('providers.fetch')}
                </Button>
                <Button size="small" icon={<EditOutlined />} onClick={() => handleEditProvider(provider)}>
                  {t('providers.edit')}
                </Button>
              </Space>
            </Card>
          </Col>
        ))}
      </Row>

      {/* API Keys Section */}
      <div className="keys-section">
        <div className="section-header">
          <h2>
            {t('providers.apiKeys')}
            {selectedProvider && (
              <Tag color="blue" closable onClose={() => setSelectedProvider(null)} style={{ marginLeft: 12 }}>
                {selectedProvider.name}
              </Tag>
            )}
          </h2>
        </div>

        <Table
          rowKey="id"
          loading={keysLoading}
          dataSource={filteredKeys}
          pagination={{ pageSize: 10 }}
          scroll={{ x: 1180 }}
          columns={[
            { title: t('providers.colName'), dataIndex: 'keyName', width: 120 },
            {
              title: t('providers.colProvider'),
              width: 110,
              render: (_, row) => (
                <span className={`provider-badge ${row.providerType}`}>
                  <ProviderLogo type={row.providerType} size={18} title={row.providerName} />
                  {row.providerName}
                </span>
              ),
            },
            {
              title: t('providers.colKey'),
              width: 120,
              render: (_, row) => <code className="key-display">{row.keyPrefix}</code>,
            },
            {
              title: t('providers.colState'),
              width: 150,
              render: (_, row) => (
                <div className="key-state" data-testid={`key-state-${row.id}`}>
                  <Tag color={STATE_COLOR[row.state] || 'default'}>{t(STATE_LABEL[row.state] || 'providers.stateReady')}</Tag>
                  {row.state === 'cooldown' && row.cooldownUntil && (
                    <span className="muted">{t('providers.cooldownLeft', { time: timeLeft(row.cooldownUntil) })}</span>
                  )}
                </div>
              ),
            },
            {
              title: t('providers.colPriority'),
              dataIndex: 'priority',
              width: 80,
              align: 'center',
              render: (v: number) => <Tooltip title={t('providers.priorityHint')}>{v ?? 0}</Tooltip>,
            },
            { title: t('providers.colWeight'), dataIndex: 'weight', width: 80, align: 'center' },
            {
              title: t('providers.colUsage'),
              width: 190,
              render: (_, row) => (
                <div className="usage-info">
                  <span>{t('providers.reqs', { value: formatNumber(row.totalRequests) })}</span>
                  <span className="usage-tokens">{t('providers.tokensCount', { value: formatNumber(row.totalTokens) })}</span>
                  {row.dailyQuota ? (
                    <Tooltip title={t('providers.quotaToday', { used: formatNumber(row.usedQuotaToday), quota: formatNumber(row.dailyQuota) })}>
                      <Progress
                        size="small"
                        percent={Math.min(100, Math.round((row.usedQuotaToday / row.dailyQuota) * 100))}
                        status={row.usedQuotaToday >= row.dailyQuota ? 'exception' : 'normal'}
                      />
                    </Tooltip>
                  ) : null}
                </div>
              ),
            },
            {
              title: t('providers.colHealth'),
              width: 180,
              render: (_, row) => (
                <div className="usage-info">
                  <span>
                    {row.successRate === null || row.successRate === undefined
                      ? t('providers.noSamples')
                      : t('providers.successRate', { pct: Math.round(row.successRate * 100), n: row.recentSamples })}
                  </span>
                  <span className="usage-tokens">
                    {row.lastErrorClass
                      ? t('providers.lastError', { class: errorLabel(row.lastErrorClass) })
                      : t('providers.noError')}
                  </span>
                </div>
              ),
            },
            {
              title: t('providers.colActions'),
              width: 250,
              fixed: 'right',
              render: (_, row) => (
                <Space size="small">
                  <Switch
                    size="small"
                    checked={row.enabled}
                    onChange={(v) => handleToggleKey(row, v)}
                    aria-label={t('providers.enabled')}
                    data-testid={`key-enabled-${row.id}`}
                  />
                  <Button
                    size="small"
                    icon={<ExperimentOutlined />}
                    loading={testingKey === row.id}
                    onClick={() => handleTestKey(row)}
                    data-testid={`key-test-${row.id}`}
                  >
                    {t('providers.test')}
                  </Button>
                  {(row.state === 'invalid' || row.state === 'cooldown') && (
                    <Button size="small" type="primary" onClick={() => handleResetKey(row)}>
                      {t('providers.reset')}
                    </Button>
                  )}
                  <Button size="small" icon={<EditOutlined />} onClick={() => handleEditKey(row)} aria-label={t('providers.edit')} />
                  <Button
                    size="small"
                    danger
                    icon={<DeleteOutlined />}
                    onClick={() => handleDeleteKey(row)}
                    aria-label={t('providers.delete')}
                  />
                </Space>
              ),
            },
          ]}
        />
      </div>

      <ModelMappings providers={providers} />

      {/* Add/Edit Key Modal */}
      <Modal
        title={editingKey ? t('providers.editKey') : t('providers.addKey')}
        open={keyModalOpen}
        onCancel={() => setKeyModalOpen(false)}
        onOk={handleSaveKey}
        okText={editingKey ? t('providers.update') : t('providers.add')}
        cancelText={t('common.cancel')}
      >
        <Form form={keyForm} layout="vertical">
          <Form.Item
            name="providerId"
            label={t('providers.colProvider')}
            rules={[{ required: true, message: t('providers.selectProviderRequired') }]}
          >
            <Select placeholder={t('providers.selectProvider')}>
              {providers.map((p) => (
                <Select.Option key={p.id} value={p.id}>
                  {p.name}
                </Select.Option>
              ))}
            </Select>
          </Form.Item>
          <Form.Item
            name="keyName"
            label={t('providers.keyName')}
            rules={[{ required: true, message: t('providers.keyNameRequired') }]}
          >
            <Input placeholder={t('providers.keyNamePlaceholder')} />
          </Form.Item>
          <Form.Item
            name="apiKey"
            label={t('providers.apiKey')}
            rules={editingKey ? [] : [{ required: true, message: t('providers.apiKeyRequired') }]}
          >
            <Input.Password
              placeholder={editingKey ? t('providers.keepExisting') : t('providers.enterApiKey')}
            />
          </Form.Item>
          <Form.Item name="baseUrl" label={t('providers.keyBaseUrl')} extra={t('providers.keyBaseUrlHint')}>
            <Input placeholder={t('providers.keyBaseUrlPlaceholder')} />
          </Form.Item>
          <Row gutter={20}>
            <Col span={12}>
              <Form.Item name="priority" label={t('providers.colPriority')} extra={t('providers.priorityHint')}>
                <InputNumber min={0} max={1000} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="weight" label={t('providers.colWeight')} initialValue={100} extra={t('providers.weightHint')}>
                <InputNumber min={0} max={10000} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Row gutter={20}>
            <Col span={12}>
              <Form.Item name="rateLimitPerMinute" label={t('providers.rateLimit')} extra={t('providers.rateLimitHint')}>
                <InputNumber min={0} max={100000} style={{ width: '100%' }} placeholder={t('providers.unlimited')} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="dailyQuota" label={t('providers.dailyQuota')} extra={t('providers.quotaHint')}>
                <InputNumber min={0} step={100000} style={{ width: '100%' }} placeholder={t('providers.unlimited')} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="enabled" label={t('providers.enabled')} valuePropName="checked" initialValue={true}>
            <Switch />
          </Form.Item>
        </Form>
      </Modal>

      {/* Edit Provider Modal */}
      <Modal
        title={t('providers.editProvider')}
        open={providerModalOpen}
        onCancel={() => setProviderModalOpen(false)}
        onOk={handleSaveProvider}
        confirmLoading={savingProvider}
      >
        <Form form={providerForm} layout="vertical">
          <Form.Item
            name="name"
            label={t('providers.colName')}
            rules={[{ required: true, message: t('providers.fieldRequired', { field: t('providers.colName') }) }]}
          >
            <Input />
          </Form.Item>
          <Form.Item name="type" label={t('providers.type')}>
            <Input disabled />
          </Form.Item>
          <Form.Item name="baseUrl" label={t('providers.baseUrl')}>
            <Input placeholder={t('providers.defaultApiUrl')} />
          </Form.Item>
          <Row gutter={20}>
            <Col span={8}>
              <Form.Item name="priority" label={t('providers.priority')}>
                <InputNumber min={1} max={1000} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="timeoutSeconds" label={t('providers.timeout')}>
                <InputNumber min={1} max={300} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="retryCount" label={t('providers.retries')}>
                <InputNumber min={0} max={10} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="description" label={t('providers.description')}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="healthProbe" label={t('providers.healthProbe')} valuePropName="checked" extra={t('providers.healthProbeHint')}>
            <Switch data-testid="health-probe-switch" />
          </Form.Item>
        </Form>
      </Modal>

      {/* Add from Preset Drawer */}
      <Drawer
        title={t('providers.addFromPresetTitle')}
        open={presetDrawerOpen}
        onClose={() => setPresetDrawerOpen(false)}
        width={560}
        extra={
          <Space>
            <Button
              disabled={!presetForm.getFieldValue('code')}
              loading={discovering === presetForm.getFieldValue('code')}
              onClick={handleDiscoverPreset}
            >
              {t('providers.fetchModels')}
            </Button>
            <Button type="primary" loading={savingProvider} onClick={handleCreateFromPreset}>
              {t('providers.create')}
            </Button>
          </Space>
        }
      >
        <Form form={presetForm} layout="vertical">
          <Form.Item
            name="code"
            label={t('providers.preset')}
            rules={[{ required: true, message: t('providers.fieldRequired', { field: t('providers.preset') }) }]}
          >
            <Select
              placeholder={t('providers.selectPreset')}
              showSearch
              optionFilterProp="label"
              onChange={handlePresetSelect}
              optionRender={(opt) => (
                <span className="preset-option">
                  <ProviderLogo type={String(opt.value)} size={22} title={String(opt.label)} />
                  <span>{opt.label}</span>
                </span>
              )}
              options={presets.map((p) => ({
                label: `${p.name} (${p.protocol})`,
                value: p.code,
              }))}
            />
          </Form.Item>
          <Form.Item
            name="name"
            label={t('providers.colName')}
            rules={[{ required: true, message: t('providers.fieldRequired', { field: t('providers.colName') }) }]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            name="baseUrl"
            label={t('providers.baseUrl')}
            rules={[{ required: true, message: t('providers.fieldRequired', { field: t('providers.baseUrl') }) }]}
          >
            <Input />
          </Form.Item>
          <Form.Item name="protocol" label={t('providers.protocol')} initialValue="openai">
            <Input disabled />
          </Form.Item>
          <Form.Item name="apiKey" label={t('providers.apiKey')}>
            <Input.Password placeholder={t('providers.apiKeyOptionalHint')} />
          </Form.Item>
          {discoveredModels.length > 0 && (
            <Form.Item label={t('providers.discoveredModels')}>
              <div className="discovered">
                {discoveredModels.slice(0, 20).map((m) => (
                  <Tag key={m} style={{ margin: 2 }}>
                    {m}
                  </Tag>
                ))}
                {discoveredModels.length > 20 && <span>{t('providers.more', { n: discoveredModels.length - 20 })}</span>}
              </div>
            </Form.Item>
          )}
        </Form>
      </Drawer>
    </div>
  )
}
