import BalanceAvailable from '@/components/BalanceAvailable'
import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  Button,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Spin,
  Table,
  Tag,
  message,
} from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { rechargeApi, type RechargeOrder, type RechargeSKU } from '@/api/recharge'
import {
  paymentApi,
  type PaymentMethod,
  type PaymentMethods,
  type PaymentOrder,
  type PaymentStatus,
} from '@/api/payment'
import { billingApi } from '@/api/billing'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import PayModal from './PayModal'
import '../../styles/resource-page.scss'
import './RechargePage.scss'
import EmptyState from '@/components/EmptyState'

function statusColor(status: string) {
  const s = (status || '').toLowerCase()
  if (s.includes('deliver') || s === 'done' || s === 'completed' || s === 'success' || s === 'paid') return 'success'
  if (s.includes('cancel') || s.includes('fail') || s.includes('reject')) return 'error'
  if (s.includes('pending') || s.includes('process') || s.includes('wait')) return 'processing'
  return 'default'
}

function paymentStatusColor(status: PaymentStatus) {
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

/** One selectable (provider, channel) combination. */
interface MethodOption {
  key: string
  provider: PaymentMethod['provider']
  channel: string
}

function flattenMethods(methods: PaymentMethod[]): MethodOption[] {
  const out: MethodOption[] = []
  for (const m of methods) {
    if (m.channels && m.channels.length > 0) {
      for (const c of m.channels) out.push({ key: `${m.provider}|${c}`, provider: m.provider, channel: c })
    } else {
      out.push({ key: m.provider, provider: m.provider, channel: '' })
    }
  }
  return out
}

function MethodPicker({
  options,
  value,
  onChange,
}: {
  options: MethodOption[]
  value: string
  onChange: (key: string) => void
}) {
  const { t } = useI18n(['payment'])
  return (
    <div className="method-grid" role="radiogroup">
      {options.map((o) => (
        <button
          key={o.key}
          type="button"
          role="radio"
          aria-checked={value === o.key}
          data-testid={`pay-method-${o.key}`}
          className={`method-chip${value === o.key ? ' active' : ''}`}
          onClick={() => onChange(o.key)}
        >
          <span className="method-chip__name">
            {o.channel ? t(`payment.channel.${o.channel}`) : t(`payment.provider.${o.provider}`)}
          </span>
          {o.channel ? <span className="method-chip__sub">{t(`payment.provider.${o.provider}`)}</span> : null}
        </button>
      ))}
    </div>
  )
}

export default function RechargePage() {
  const { t } = useI18n(['recharge', 'payment', 'common'])
  const fetchUserInfo = useUserStore((s) => s.fetchUserInfo)
  const [searchParams, setSearchParams] = useSearchParams()

  const [skus, setSkus] = useState<RechargeSKU[]>([])
  const [orders, setOrders] = useState<RechargeOrder[]>([])
  const [payments, setPayments] = useState<PaymentOrder[]>([])
  const [methods, setMethods] = useState<PaymentMethods | null>(null)
  const [balance, setBalance] = useState<number | null>(null)
  const [balanceHold, setBalanceHold] = useState<{ held?: number; available?: number }>({})
  const [filter, setFilter] = useState('')
  const [loading, setLoading] = useState(true)

  // manual apply modal
  const [current, setCurrent] = useState<RechargeSKU | null>(null)
  const [open, setOpen] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [form] = Form.useForm()

  // online purchase modal
  const [buySku, setBuySku] = useState<RechargeSKU | null>(null)
  const [buyForm] = Form.useForm()
  const [buyMethod, setBuyMethod] = useState('')
  const [buying, setBuying] = useState(false)

  // top-up
  const [amount, setAmount] = useState<number | null>(50)
  const [topupMethod, setTopupMethod] = useState('')
  const [creating, setCreating] = useState(false)

  // pay modal
  const [payOrder, setPayOrder] = useState<PaymentOrder | null>(null)

  const options = useMemo(() => flattenMethods(methods?.methods ?? []), [methods])
  const online = options.length > 0

  useEffect(() => {
    if (options.length === 0) return
    if (!options.some((o) => o.key === topupMethod)) setTopupMethod(options[0].key)
    if (!options.some((o) => o.key === buyMethod)) setBuyMethod(options[0].key)
  }, [options, topupMethod, buyMethod])

  const categories = useMemo(
    () => [
      { value: '', label: t('recharge.catAll') },
      { value: 'gpt_membership', label: t('recharge.catGpt') },
      { value: 'codex_pack', label: t('recharge.catCodex') },
      { value: 'grok', label: t('recharge.catGrok') },
      { value: 'finished_account', label: t('recharge.catAccounts') },
    ],
    [t],
  )

  const loadSkus = async () => {
    setLoading(true)
    try {
      const res = await rechargeApi.listSkus()
      setSkus(res.data || [])
    } finally {
      setLoading(false)
    }
  }
  const loadOrders = async () => {
    const res = await rechargeApi.listMine()
    setOrders(res.data || [])
  }
  const loadPayments = async () => {
    const res = await paymentApi.myOrders()
    setPayments(res.data || [])
  }
  const loadMethods = async () => {
    try {
      const res = await paymentApi.methods()
      setMethods(res.data)
    } catch {
      setMethods(null)
    }
  }
  const loadBalance = async () => {
    try {
      const res = await billingApi.balance()
      setBalance(res.data.balance)
      setBalanceHold({ held: res.data.held, available: res.data.availableBalance })
    } catch {
      setBalance(null)
    }
  }

  const refresh = async () => {
    await Promise.all([
      loadSkus(),
      loadOrders().catch(() => undefined),
      loadPayments().catch(() => undefined),
      loadMethods(),
      loadBalance(),
    ])
  }

  useEffect(() => {
    refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Returning from a hosted payment page: ?order=<orderNo>
  useEffect(() => {
    const no = searchParams.get('order')
    if (!no) return
    paymentApi
      .getOrder(no)
      .then((res) => setPayOrder(res.data))
      .catch(() => undefined)
      .finally(() => {
        const next = new URLSearchParams(searchParams)
        next.delete('order')
        setSearchParams(next, { replace: true })
      })
  }, [searchParams, setSearchParams])

  const onPayStatus = (o: PaymentOrder) => {
    loadPayments().catch(() => undefined)
    if (o.status === 'paid') {
      loadBalance()
      loadOrders().catch(() => undefined)
      fetchUserInfo().catch(() => undefined)
    }
  }

  const splitKey = (key: string) => {
    const [provider, channel = ''] = key.split('|')
    return { provider: provider as PaymentMethod['provider'], channel }
  }

  const startTopup = async () => {
    if (!amount || !topupMethod) return
    setCreating(true)
    try {
      const { provider, channel } = splitKey(topupMethod)
      const res = await paymentApi.createOrder({ provider, channel, purpose: 'balance_topup', amount })
      setPayOrder(res.data)
      loadPayments().catch(() => undefined)
    } catch {
      // toast shown by request interceptor
    } finally {
      setCreating(false)
    }
  }

  const startBuy = async () => {
    if (!buySku || !buyMethod) return
    const values = await buyForm.validateFields()
    setBuying(true)
    try {
      const { provider, channel } = splitKey(buyMethod)
      const res = await paymentApi.createOrder({
        provider,
        channel,
        purpose: 'sku_order',
        sku: buySku.sku,
        quantity: values.quantity,
        buyerPhone: values.buyerPhone,
        buyerMessage: values.buyerMessage,
      })
      setBuySku(null)
      setPayOrder(res.data)
      loadPayments().catch(() => undefined)
    } catch {
      // toast shown by request interceptor
    } finally {
      setBuying(false)
    }
  }

  const filtered = useMemo(
    () => skus.filter((s) => !filter || s.category === filter),
    [skus, filter],
  )

  const openApply = (sku: RechargeSKU) => {
    setCurrent(sku)
    form.setFieldsValue({ quantity: 1, buyerPhone: '', buyerMessage: '' })
    setOpen(true)
  }

  const openBuy = (sku: RechargeSKU) => {
    setBuySku(sku)
    buyForm.setFieldsValue({ quantity: 1, buyerPhone: '', buyerMessage: '' })
  }

  const rate = methods?.cnyPerUsd ?? 0
  const creditPreview = amount && rate ? amount / rate : 0
  const presets = useMemo(() => {
    const min = methods?.minAmountCny ?? 1
    const max = methods?.maxAmountCny ?? 10000
    return [10, 50, 100, 200, 500, 1000].filter((v) => v >= min && v <= max)
  }, [methods])

  return (
    <div className="resource-page recharge-page" data-testid="recharge-page">
      <div className="page-header">
        <div>
          <h1>{t('recharge.title')}</h1>
          <p className="subtitle">{online ? t('payment.subtitleOnline') : t('recharge.subtitle')}</p>
        </div>
        <Button icon={<ReloadOutlined />} onClick={() => refresh()}>
          {t('recharge.refresh')}
        </Button>
      </div>

      {online && methods && (
        <section className="topup-card" data-testid="topup-card">
          <div className="topup-card__head">
            <div>
              <h2>{t('payment.topupTitle')}</h2>
              <p className="subtitle">{t('payment.topupHint', { rate: methods.cnyPerUsd })}</p>
            </div>
            {balance != null && (
              <div className="topup-card__balance">
                <span>{t('payment.balance')}</span>
                <strong>${balance.toFixed(2)}</strong>
                <BalanceAvailable available={balanceHold.available} held={balanceHold.held} />
              </div>
            )}
          </div>

          <div className="topup-card__label">{t('payment.amountLabel')}</div>
          <div className="filter-row">
            {presets.map((v) => (
              <button
                key={v}
                type="button"
                className={`filter-chip${amount === v ? ' active' : ''}`}
                onClick={() => setAmount(v)}
              >
                ¥{v}
              </button>
            ))}
            <InputNumber
              min={methods.minAmountCny}
              max={methods.maxAmountCny}
              precision={2}
              value={amount}
              onChange={(v) => setAmount(v == null ? null : Number(v))}
              prefix="¥"
              style={{ width: 160 }}
              data-testid="topup-amount"
            />
          </div>
          <div className="topup-card__preview">
            {amount
              ? t('payment.creditPreview', { usd: creditPreview.toFixed(2) })
              : t('payment.rangeHint', { min: methods.minAmountCny, max: methods.maxAmountCny })}
          </div>

          <div className="topup-card__label">{t('payment.methodLabel')}</div>
          <MethodPicker options={options} value={topupMethod} onChange={setTopupMethod} />

          <Button
            type="primary"
            size="large"
            loading={creating}
            disabled={!amount || amount < methods.minAmountCny || amount > methods.maxAmountCny}
            onClick={startTopup}
            data-testid="topup-pay"
          >
            {amount ? t('payment.payNow', { amount: amount.toFixed(2) }) : t('payment.payNowEmpty')}
          </Button>
        </section>
      )}

      <div className="filter-row">
        {categories.map((c) => (
          <button
            key={c.value || 'all'}
            type="button"
            className={`filter-chip${filter === c.value ? ' active' : ''}`}
            onClick={() => setFilter(c.value)}
          >
            {c.label}
          </button>
        ))}
      </div>

      <Spin spinning={loading}>
        <div className="card-grid">
          {filtered.map((sku) => (
            <article key={sku.sku} className="resource-card" data-testid="recharge-sku-card">
              <div className="card-top">
                <div className="card-meta">
                  <h3 title={sku.name}>{sku.name}</h3>
                  <div className="tag-row">
                    {sku.badge ? <Tag color="orange">{sku.badge}</Tag> : null}
                    {sku.category ? <Tag>{sku.category}</Tag> : null}
                  </div>
                </div>
              </div>
              <p className="desc">{sku.description || t('recharge.noDesc')}</p>
              <code className="mono">
                ¥{Number(sku.priceCny).toFixed(2)}
                {sku.officialUsd != null
                  ? ` · ${t('recharge.official')} $${sku.officialUsd}`
                  : ''}
                {sku.sku ? ` · ${sku.sku}` : ''}
              </code>
              <div className="card-actions">
                {online ? (
                  <>
                    <Button type="primary" onClick={() => openBuy(sku)} data-testid="sku-buy">
                      {t('payment.buyNow')}
                    </Button>
                    <Button type="link" onClick={() => openApply(sku)}>
                      {t('payment.applyManual')}
                    </Button>
                  </>
                ) : (
                  <Button type="primary" onClick={() => openApply(sku)}>
                    {t('recharge.apply')}
                  </Button>
                )}
              </div>
            </article>
          ))}
          {!loading && filtered.length === 0 && <Empty description={t('recharge.noSkus')} />}
        </div>
      </Spin>

      {(online || payments.length > 0) && (
        <section className="orders-block">
          <div className="section-header">
            <div>
              <h2>{t('payment.myPayments')}</h2>
              <p className="subtitle">{t('payment.myPaymentsHint')}</p>
            </div>
            <Button type="link" onClick={() => loadPayments()}>
              {t('recharge.refresh')}
            </Button>
          </div>
          <Table
            rowKey="orderNo"
            dataSource={payments}
            data-testid="payment-orders"
            size="middle"
            scroll={{ x: 'max-content' }}
            pagination={{ pageSize: 8, hideOnSinglePage: true }}
            locale={{ emptyText: <EmptyState compact title={t('payment.noPayments')} /> }}
            columns={[
              { title: t('recharge.colOrder'), dataIndex: 'orderNo', ellipsis: true, width: 220 },
              {
                title: t('payment.colPurpose'),
                dataIndex: 'purpose',
                width: 130,
                render: (v: string, row: PaymentOrder) =>
                  v === 'sku_order' ? row.sku || t('payment.purposeSku') : t('payment.purposeTopup'),
              },
              {
                title: t('payment.colMethod'),
                dataIndex: 'provider',
                width: 150,
                render: (v: string, row: PaymentOrder) =>
                  row.channel ? t(`payment.channel.${row.channel}`) : t(`payment.provider.${v}`),
              },
              {
                title: t('recharge.colAmount'),
                dataIndex: 'amountCny',
                width: 100,
                render: (v: number) => `¥${Number(v).toFixed(2)}`,
              },
              {
                title: t('recharge.colStatus'),
                dataIndex: 'status',
                width: 110,
                render: (v: PaymentStatus) => <Tag color={paymentStatusColor(v)}>{t(`payment.status.${v}`)}</Tag>,
              },
              {
                title: t('recharge.colCreated'),
                dataIndex: 'createdAt',
                width: 150,
                render: (v: string) => (v ? dayjs(v).format('YYYY-MM-DD HH:mm') : '—'),
              },
              {
                title: '',
                key: 'action',
                width: 100,
                render: (_: unknown, row: PaymentOrder) =>
                  row.status === 'pending' && new Date(row.expiresAt).getTime() > Date.now() ? (
                    <Button size="small" type="link" onClick={() => setPayOrder(row)}>
                      {t('payment.continuePay')}
                    </Button>
                  ) : null,
              },
            ]}
          />
        </section>
      )}

      <section className="orders-block">
        <div className="section-header">
          <div>
            <h2>{t('recharge.myRequests')}</h2>
            <p className="subtitle">{t('recharge.myRequestsHint')}</p>
          </div>
          <Button type="link" onClick={() => loadOrders()}>
            {t('recharge.refresh')}
          </Button>
        </div>
        <Table
          rowKey="id"
          dataSource={orders}
          data-testid="recharge-orders"
          pagination={{ pageSize: 10, hideOnSinglePage: true }}
          locale={{ emptyText: <EmptyState compact title={t('recharge.noRequests')} /> }}
          columns={[
            { title: t('recharge.colOrder'), dataIndex: 'externalOrderId', ellipsis: true },
            { title: t('recharge.colSku'), dataIndex: 'sku', width: 140 },
            {
              title: t('recharge.colAmount'),
              dataIndex: 'amount',
              width: 100,
              render: (v: number) => `¥${Number(v).toFixed(2)}`,
            },
            {
              title: t('recharge.colStatus'),
              dataIndex: 'status',
              width: 120,
              render: (v: string) => <Tag color={statusColor(v)}>{v || '—'}</Tag>,
            },
            {
              title: t('recharge.colCreated'),
              dataIndex: 'createdAt',
              width: 150,
              render: (v: string) => (v ? dayjs(v).format('YYYY-MM-DD HH:mm') : '—'),
            },
            { title: t('recharge.colDelivery'), dataIndex: 'deliveryContent', ellipsis: true },
          ]}
        />
      </section>

      {/* Manual apply (fallback / no online provider) */}
      <Modal
        title={t('recharge.modalTitle')}
        open={open}
        confirmLoading={submitting}
        okText={t('recharge.submit')}
        cancelText={t('recharge.cancel')}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          if (!current) return
          const values = await form.validateFields()
          setSubmitting(true)
          try {
            await rechargeApi.createOrder({
              sku: current.sku,
              quantity: values.quantity,
              buyerPhone: values.buyerPhone,
              buyerMessage: values.buyerMessage,
            })
            message.success(t('recharge.submitted'))
            setOpen(false)
            loadOrders()
          } finally {
            setSubmitting(false)
          }
        }}
      >
        <Form form={form} layout="vertical">
          <Form.Item label={t('recharge.product')}>
            <Input
              disabled
              value={
                current ? `${current.name} (¥${Number(current.priceCny).toFixed(2)})` : ''
              }
            />
          </Form.Item>
          <Form.Item name="quantity" label={t('recharge.quantity')} rules={[{ required: true }]}>
            <InputNumber min={1} max={20} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="buyerPhone" label={t('recharge.phone')}>
            <Input placeholder={t('recharge.optional')} />
          </Form.Item>
          <Form.Item name="buyerMessage" label={t('recharge.notes')}>
            <Input.TextArea rows={3} placeholder={t('recharge.notesPlaceholder')} />
          </Form.Item>
        </Form>
      </Modal>

      {/* Online purchase of a SKU */}
      <Modal
        title={t('payment.buyTitle')}
        open={!!buySku}
        confirmLoading={buying}
        okText={t('payment.payBtn')}
        cancelText={t('recharge.cancel')}
        onCancel={() => setBuySku(null)}
        onOk={startBuy}
        okButtonProps={{ 'data-testid': 'sku-pay' } as never}
      >
        <Form form={buyForm} layout="vertical">
          <Form.Item label={t('recharge.product')}>
            <Input
              disabled
              value={buySku ? `${buySku.name} (¥${Number(buySku.priceCny).toFixed(2)})` : ''}
            />
          </Form.Item>
          <Form.Item name="quantity" label={t('recharge.quantity')} rules={[{ required: true }]}>
            <InputNumber min={1} max={20} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="buyerPhone" label={t('recharge.phone')}>
            <Input placeholder={t('recharge.optional')} />
          </Form.Item>
          <Form.Item name="buyerMessage" label={t('recharge.notes')}>
            <Input.TextArea rows={2} placeholder={t('recharge.notesPlaceholder')} />
          </Form.Item>
          <Form.Item label={t('payment.methodLabel')}>
            <MethodPicker options={options} value={buyMethod} onChange={setBuyMethod} />
          </Form.Item>
          <Form.Item noStyle shouldUpdate>
            {() => (
              <div className="topup-card__preview">
                {buySku
                  ? t('payment.total', {
                      amount: (Number(buySku.priceCny) * (Number(buyForm.getFieldValue('quantity')) || 1)).toFixed(2),
                    })
                  : ''}
              </div>
            )}
          </Form.Item>
        </Form>
      </Modal>

      <PayModal order={payOrder} onClose={() => setPayOrder(null)} onStatus={onPayStatus} />
    </div>
  )
}
