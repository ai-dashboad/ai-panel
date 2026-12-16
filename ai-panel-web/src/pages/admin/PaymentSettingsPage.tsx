import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import {
  Alert,
  Button,
  Card,
  Input,
  InputNumber,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd'
import {
  AlipayCircleOutlined,
  CreditCardOutlined,
  CopyOutlined,
  DollarOutlined,
  ReloadOutlined,
  WalletOutlined,
  WechatOutlined,
} from '@ant-design/icons'
import ChannelCardHead from '@/components/ChannelCardHead'
import dayjs from 'dayjs'
import {
  paymentApi,
  type AdminPaymentOrder,
  type PaymentFieldSpec,
  type PaymentGlobalSettings,
  type PaymentProviderSettings,
  type PaymentStatus,
} from '@/api/payment'
import { useI18n } from '@/i18n/useI18n'
import './PaymentSettingsPage.scss'
import EmptyState from '@/components/EmptyState'

const { Text } = Typography

const STATUSES: PaymentStatus[] = ['pending', 'paid', 'failed', 'expired', 'refunded']

const PAY_BRAND: Record<string, { icon: ReactNode; accent: string; ink?: 'light' | 'dark' }> = {
  stripe: { icon: <CreditCardOutlined aria-hidden />, accent: '#635bff' },
  epay: { icon: <WalletOutlined aria-hidden />, accent: '#0ea5e9' },
  alipay: { icon: <AlipayCircleOutlined aria-hidden />, accent: '#1677ff' },
  wechat: { icon: <WechatOutlined aria-hidden />, accent: '#07c160' },
  usdt: { icon: <DollarOutlined aria-hidden />, accent: '#26a17b' },
}

function statusColor(status: PaymentStatus) {
  switch (status) {
    case 'paid':
      return 'success'
    case 'pending':
      return 'processing'
    case 'failed':
      return 'error'
    case 'refunded':
      return 'warning'
    default:
      return 'default'
  }
}

interface ProviderDraft {
  enabled: boolean
  fields: Record<string, string>
}

export default function PaymentSettingsPage() {
  const { t } = useI18n(['payment', 'common'])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [providers, setProviders] = useState<PaymentProviderSettings[]>([])
  const [drafts, setDrafts] = useState<Record<string, ProviderDraft>>({})
  const [global, setGlobal] = useState<PaymentGlobalSettings | null>(null)
  const [masked, setMasked] = useState(false)

  const [orders, setOrders] = useState<AdminPaymentOrder[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [statusFilter, setStatusFilter] = useState<string>('')
  const [providerFilter, setProviderFilter] = useState<string>('')
  const [keyword, setKeyword] = useState('')
  const [ordersLoading, setOrdersLoading] = useState(false)

  const origin = typeof window !== 'undefined' ? window.location.origin : ''

  const applySettings = useCallback(
    (data: { global?: PaymentGlobalSettings; providers?: PaymentProviderSettings[]; masked?: boolean }) => {
      // The public demo answers { masked: true } instead of the settings (no secrets, no providers).
      setMasked(!!data.masked || !data.providers)
      setGlobal(data.global ?? null)
      const list = data.providers ?? []
      setProviders(list)
      const d: Record<string, ProviderDraft> = {}
      for (const p of list) {
        const fields: Record<string, string> = {}
        for (const f of p.fields) fields[f.key] = f.value
        d[p.code] = { enabled: p.enabled, fields }
      }
      setDrafts(d)
    },
    [],
  )

  const loadSettings = useCallback(async () => {
    setLoading(true)
    try {
      const res = await paymentApi.adminGetSettings()
      applySettings(res.data)
    } finally {
      setLoading(false)
    }
  }, [applySettings])

  const loadOrders = useCallback(async () => {
    setOrdersLoading(true)
    try {
      const res = await paymentApi.adminListOrders({
        pageNum: page,
        pageSize,
        status: statusFilter || undefined,
        provider: providerFilter || undefined,
        keyword: keyword.trim() || undefined,
      })
      setOrders(res.data.list || [])
      setTotal(res.data.total || 0)
    } finally {
      setOrdersLoading(false)
    }
  }, [page, pageSize, statusFilter, providerFilter, keyword])

  useEffect(() => {
    loadSettings()
  }, [loadSettings])

  useEffect(() => {
    loadOrders()
  }, [loadOrders])

  const setField = (code: string, key: string, value: string) =>
    setDrafts((d) => ({ ...d, [code]: { ...d[code], fields: { ...d[code].fields, [key]: value } } }))

  const setEnabled = (code: string, enabled: boolean) =>
    setDrafts((d) => ({ ...d, [code]: { ...d[code], enabled } }))

  const save = async () => {
    if (!global) return
    setSaving(true)
    try {
      const res = await paymentApi.adminPutSettings({ global, providers: drafts })
      applySettings(res.data)
      message.success(t('payment.saved'))
    } catch {
      // toast shown by request interceptor
    } finally {
      setSaving(false)
    }
  }

  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      message.success(t('payment.copied'))
    } catch {
      message.error(t('payment.copyFail'))
    }
  }

  const markPaid = async (orderNo: string) => {
    try {
      const res = await paymentApi.adminMarkPaid(orderNo)
      message.success(res.data.credited ? t('payment.markPaidDone') : t('payment.markPaidNoop'))
      loadOrders()
    } catch {
      // toast shown by request interceptor
    }
  }

  const statusOptions = useMemo(
    () => [
      { value: '', label: t('payment.filterAllStatus') },
      ...STATUSES.map((s) => ({ value: s, label: t(`payment.status.${s}`) })),
    ],
    [t],
  )
  const providerOptions = useMemo(
    () => [
      { value: '', label: t('payment.filterAllProvider') },
      ...providers.map((p) => ({ value: p.code, label: t(`payment.provider.${p.code}`) })),
    ],
    [providers, t],
  )

  const renderField = (code: string, f: PaymentFieldSpec) => {
    const value = drafts[code]?.fields[f.key] ?? ''
    const label = (
      <label className="paycfg-field__label">
        {t(`payment.field.${f.key}`)}
        {f.required ? <span className="paycfg-field__req"> *</span> : null}
      </label>
    )
    let input: React.ReactNode
    if (f.options && f.options.length > 0) {
      input = (
        <Select
          value={value || f.default || f.options[0]}
          onChange={(v) => setField(code, f.key, v)}
          options={f.options.map((o) => ({ value: o, label: t(`payment.option.${o}`) }))}
          style={{ width: '100%' }}
        />
      )
    } else if (f.secret) {
      input = (
        <Input.Password
          value={value}
          autoComplete="new-password"
          placeholder={t('payment.secretPlaceholder')}
          onChange={(e) => setField(code, f.key, e.target.value)}
          visibilityToggle={value !== '********'}
        />
      )
    } else if (f.multiline) {
      input = (
        <Input.TextArea
          rows={4}
          value={value}
          placeholder={f.default || ''}
          onChange={(e) => setField(code, f.key, e.target.value)}
        />
      )
    } else {
      input = (
        <Input
          value={value}
          placeholder={f.default || ''}
          onChange={(e) => setField(code, f.key, e.target.value)}
        />
      )
    }
    return (
      <div className="paycfg-field" key={f.key}>
        {label}
        {input}
      </div>
    )
  }

  return (
    <div className="payment-settings-page" data-testid="payment-settings-page">
      <div className="payment-settings-page__head">
        <div>
          <h1>{t('payment.settingsTitle')}</h1>
          <Text type="secondary">{t('payment.settingsSubtitle')}</Text>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => loadSettings()}>
            {t('payment.reload')}
          </Button>
          <Button type="primary" loading={saving} onClick={save} data-testid="payment-save">
            {t('payment.save')}
          </Button>
        </Space>
      </div>

      <Alert type="info" showIcon message={t('payment.secretsNote')} style={{ marginBottom: 16 }} />
      {masked && (
        <Alert type="warning" showIcon message={t('payment.maskedDemo')} style={{ marginBottom: 16 }} data-testid="payment-masked" />
      )}

      <Card loading={loading} title={t('payment.globalTitle')} className="paycfg-card">
        {global && (
          <div className="paycfg-grid">
            <div className="paycfg-field">
              <label className="paycfg-field__label">{t('payment.global.cnyPerUsd')}</label>
              <InputNumber
                min={0.1}
                max={1000}
                step={0.1}
                value={global.cnyPerUsd}
                onChange={(v) => setGlobal({ ...global, cnyPerUsd: Number(v ?? 0) })}
                style={{ width: '100%' }}
              />
              <Text type="secondary" className="paycfg-field__hint">
                {t('payment.global.cnyPerUsdHint')}
              </Text>
            </div>
            <div className="paycfg-field">
              <label className="paycfg-field__label">{t('payment.global.minAmountCny')}</label>
              <InputNumber
                min={0.01}
                value={global.minAmountCny}
                onChange={(v) => setGlobal({ ...global, minAmountCny: Number(v ?? 0) })}
                style={{ width: '100%' }}
              />
            </div>
            <div className="paycfg-field">
              <label className="paycfg-field__label">{t('payment.global.maxAmountCny')}</label>
              <InputNumber
                min={1}
                value={global.maxAmountCny}
                onChange={(v) => setGlobal({ ...global, maxAmountCny: Number(v ?? 0) })}
                style={{ width: '100%' }}
              />
            </div>
            <div className="paycfg-field">
              <label className="paycfg-field__label">{t('payment.global.orderTtlMinutes')}</label>
              <InputNumber
                min={5}
                max={1440}
                value={global.orderTtlMinutes}
                onChange={(v) => setGlobal({ ...global, orderTtlMinutes: Number(v ?? 0) })}
                style={{ width: '100%' }}
              />
            </div>
            <div className="paycfg-field paycfg-field--wide">
              <label className="paycfg-field__label">{t('payment.global.publicBaseUrl')}</label>
              <Input
                value={global.publicBaseUrl}
                placeholder={origin}
                onChange={(e) => setGlobal({ ...global, publicBaseUrl: e.target.value })}
              />
              <Text type="secondary" className="paycfg-field__hint">
                {t('payment.global.publicBaseUrlHint')}
              </Text>
            </div>
          </div>
        )}
      </Card>

      {providers.map((p) => {
        const draft = drafts[p.code]
        if (!draft) return null
        const base = (global?.publicBaseUrl || origin).replace(/\/$/, '')
        const webhook = `${origin}/api/v1/payment/notify/${p.code}`
        const needsWebhook = !(p.code === 'usdt' && (draft.fields.mode || 'trongrid') !== 'epusdt')
        const brand = PAY_BRAND[p.code] || { icon: <WalletOutlined aria-hidden />, accent: '#5865f2' }
        return (
          <Card
            key={p.code}
            loading={loading}
            className={`paycfg-card${draft.enabled ? ' is-on' : ''}`}
            data-testid={`payment-provider-${p.code}`}
            title={
              <ChannelCardHead
                title={t(`payment.provider.${p.code}`)}
                subtitle={p.code}
                icon={brand.icon}
                accent={brand.accent}
                ink={brand.ink}
                tag={{
                  label: p.configured ? t('payment.configured') : t('payment.incomplete'),
                  color: p.configured ? 'success' : 'warning',
                }}
              />
            }
            extra={
              <Space>
                <Text type="secondary">{t('payment.enabled')}</Text>
                <Switch checked={draft.enabled} onChange={(v) => setEnabled(p.code, v)} />
              </Space>
            }
          >
            <p className="paycfg-desc">{t(`payment.desc.${p.code}`)}</p>
            <div className="paycfg-grid">{p.fields.map((f) => renderField(p.code, f))}</div>

            {needsWebhook && (
              <div className="paycfg-webhook">
                <label className="paycfg-field__label">{t('payment.webhookUrl')}</label>
                <div className="paycfg-webhook__row">
                  <Input readOnly value={webhook} />
                  <Tooltip title={t('payment.copy')}>
                    <Button icon={<CopyOutlined />} onClick={() => copy(webhook)} />
                  </Tooltip>
                </div>
                <Text type="secondary" className="paycfg-field__hint">
                  {t(`payment.webhookHint.${p.code}`)}
                  {base && base !== origin ? ` ${t('payment.webhookBaseNote', { base })}` : ''}
                </Text>
              </div>
            )}

            <Alert type="warning" showIcon className="paycfg-test" message={t(`payment.test.${p.code}`)} />
          </Card>
        )
      })}

      <Card
        className="paycfg-card"
        title={t('payment.ordersTitle')}
        extra={
          <Button size="small" icon={<ReloadOutlined />} onClick={() => loadOrders()}>
            {t('payment.reload')}
          </Button>
        }
      >
        <Space wrap style={{ marginBottom: 12 }}>
          <Select
            value={statusFilter}
            options={statusOptions}
            style={{ width: 160 }}
            onChange={(v) => {
              setPage(1)
              setStatusFilter(v)
            }}
          />
          <Select
            value={providerFilter}
            options={providerOptions}
            style={{ width: 160 }}
            onChange={(v) => {
              setPage(1)
              setProviderFilter(v)
            }}
          />
          <Input.Search
            allowClear
            placeholder={t('payment.searchPlaceholder')}
            style={{ width: 260 }}
            onSearch={(v) => {
              setPage(1)
              setKeyword(v)
            }}
          />
        </Space>
        <Table
          rowKey="orderNo"
          size="middle"
          loading={ordersLoading}
          dataSource={orders}
          data-testid="admin-payment-orders"
          scroll={{ x: 'max-content' }}
          locale={{ emptyText: <EmptyState compact title={t('payment.noOrders')} /> }}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            onChange: (p, s) => {
              setPage(p)
              setPageSize(s)
            },
          }}
          columns={[
            { title: t('payment.orderNo'), dataIndex: 'orderNo', width: 230 },
            { title: t('payment.colUser'), dataIndex: 'username', width: 120 },
            {
              title: t('payment.colPurpose'),
              dataIndex: 'purpose',
              width: 130,
              render: (v: string, row: AdminPaymentOrder) =>
                v === 'sku_order' ? `${t('payment.purposeSku')} · ${row.sku}` : t('payment.purposeTopup'),
            },
            {
              title: t('payment.colMethod'),
              dataIndex: 'provider',
              width: 150,
              render: (v: string, row: AdminPaymentOrder) =>
                `${t(`payment.provider.${v}`)}${row.channel ? ` / ${t(`payment.channel.${row.channel}`)}` : ''}`,
            },
            {
              title: t('payment.colAmount'),
              dataIndex: 'amountCny',
              width: 130,
              render: (v: number, row: AdminPaymentOrder) =>
                `¥${Number(v).toFixed(2)}${row.creditUsd ? ` → $${row.creditUsd.toFixed(2)}` : ''}`,
            },
            {
              title: t('payment.colStatus'),
              dataIndex: 'status',
              width: 110,
              render: (v: PaymentStatus, row: AdminPaymentOrder) => (
                <Tooltip title={row.failReason || undefined}>
                  <Tag color={statusColor(v)}>{t(`payment.status.${v}`)}</Tag>
                </Tooltip>
              ),
            },
            { title: t('payment.colTrade'), dataIndex: 'providerTradeNo', width: 180, ellipsis: true },
            {
              title: t('payment.colCreated'),
              dataIndex: 'createdAt',
              width: 150,
              render: (v: string) => (v ? dayjs(v).format('YYYY-MM-DD HH:mm') : '—'),
            },
            {
              title: t('payment.colActions'),
              key: 'actions',
              fixed: 'right',
              width: 120,
              render: (_: unknown, row: AdminPaymentOrder) =>
                row.status === 'paid' || row.status === 'refunded' ? null : (
                  <Popconfirm
                    title={t('payment.markPaidConfirm')}
                    okText={t('payment.markPaid')}
                    cancelText={t('payment.cancel')}
                    onConfirm={() => markPaid(row.orderNo)}
                  >
                    <Button size="small" type="link" data-testid="mark-paid">
                      {t('payment.markPaid')}
                    </Button>
                  </Popconfirm>
                ),
            },
          ]}
        />
      </Card>
    </div>
  )
}
