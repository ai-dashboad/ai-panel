import { useEffect, useMemo, useState } from 'react'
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
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'
import './RechargePage.scss'

function statusColor(status: string) {
  const s = (status || '').toLowerCase()
  if (s.includes('deliver') || s === 'done' || s === 'completed' || s === 'success') return 'success'
  if (s.includes('cancel') || s.includes('fail') || s.includes('reject')) return 'error'
  if (s.includes('pending') || s.includes('process') || s.includes('wait')) return 'processing'
  return 'default'
}

export default function RechargePage() {
  const { t } = useI18n(['recharge', 'common'])
  const [skus, setSkus] = useState<RechargeSKU[]>([])
  const [orders, setOrders] = useState<RechargeOrder[]>([])
  const [filter, setFilter] = useState('')
  const [loading, setLoading] = useState(true)
  const [current, setCurrent] = useState<RechargeSKU | null>(null)
  const [open, setOpen] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [form] = Form.useForm()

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

  const refresh = async () => {
    await Promise.all([loadSkus(), loadOrders().catch(() => undefined)])
  }

  useEffect(() => {
    refresh()
  }, [])

  const filtered = useMemo(
    () => skus.filter((s) => !filter || s.category === filter),
    [skus, filter],
  )

  const openApply = (sku: RechargeSKU) => {
    setCurrent(sku)
    form.setFieldsValue({ quantity: 1, buyerPhone: '', buyerMessage: '' })
    setOpen(true)
  }

  return (
    <div className="resource-page recharge-page" data-testid="recharge-page">
      <div className="page-header">
        <div>
          <h1>{t('recharge.title')}</h1>
          <p className="subtitle">{t('recharge.subtitle')}</p>
        </div>
        <Button icon={<ReloadOutlined />} onClick={() => refresh()}>
          {t('recharge.refresh')}
        </Button>
      </div>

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
                <div>
                  <h3>{sku.name}</h3>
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
                <Button type="primary" onClick={() => openApply(sku)}>
                  {t('recharge.apply')}
                </Button>
              </div>
            </article>
          ))}
          {!loading && filtered.length === 0 && <Empty description={t('recharge.noSkus')} />}
        </div>
      </Spin>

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
          locale={{ emptyText: <Empty description={t('recharge.noRequests')} /> }}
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
    </div>
  )
}
