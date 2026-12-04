import { useEffect, useMemo, useState } from 'react'
import { Button, Card, Form, Input, InputNumber, Modal, Space, Table, Tag, Typography, message } from 'antd'
import dayjs from 'dayjs'
import { rechargeApi, type RechargeOrder, type RechargeSKU } from '@/api/recharge'
import './RechargePage.scss'

const categories = [
  { value: '', label: '全部' },
  { value: 'gpt_membership', label: 'GPT · Codex 会员' },
  { value: 'codex_pack', label: 'Codex 额度包' },
  { value: 'grok', label: 'Grok' },
  { value: 'finished_account', label: '成品号 / 增值' },
]

export default function RechargePage() {
  const [skus, setSkus] = useState<RechargeSKU[]>([])
  const [orders, setOrders] = useState<RechargeOrder[]>([])
  const [filter, setFilter] = useState('')
  const [loading, setLoading] = useState(true)
  const [current, setCurrent] = useState<RechargeSKU | null>(null)
  const [open, setOpen] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [form] = Form.useForm()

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

  useEffect(() => {
    loadSkus()
    loadOrders().catch(() => undefined)
  }, [])

  const filtered = useMemo(
    () => skus.filter((s) => !filter || s.category === filter),
    [skus, filter],
  )

  return (
    <div className="recharge-page" data-testid="recharge-page">
      <header className="hero">
        <Typography.Title level={2}>GPT · Codex · Grok 专业代充</Typography.Title>
        <Typography.Paragraph type="secondary">
          官方会员与额度代充 · 成品号核验 · 管理员履约交付（无需在线支付）
        </Typography.Paragraph>
      </header>

      <Space wrap style={{ marginBottom: 16 }}>
        {categories.map((c) => (
          <Button key={c.value || 'all'} type={filter === c.value ? 'primary' : 'default'} onClick={() => setFilter(c.value)}>
            {c.label}
          </Button>
        ))}
      </Space>

      <div className="grid">
        {filtered.map((sku) => (
          <Card key={sku.sku} className="sku-card" loading={loading} data-testid="recharge-sku-card">
            {sku.badge ? <Tag color="orange">{sku.badge}</Tag> : null}
            <Typography.Title level={4}>{sku.name}</Typography.Title>
            <Typography.Paragraph type="secondary">{sku.description}</Typography.Paragraph>
            <div className="price">
              <strong>¥{Number(sku.priceCny).toFixed(2)}</strong>
              {sku.officialUsd ? <span>官方 ${sku.officialUsd}</span> : null}
            </div>
            <Button
              type="primary"
              block
              onClick={() => {
                setCurrent(sku)
                form.setFieldsValue({ quantity: 1, buyerPhone: '', buyerMessage: '' })
                setOpen(true)
              }}
            >
              申请办理
            </Button>
          </Card>
        ))}
      </div>

      <section style={{ marginTop: 32 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 12 }}>
          <Typography.Title level={4} style={{ margin: 0 }}>
            我的申请
          </Typography.Title>
          <Button type="link" onClick={() => loadOrders()}>
            刷新
          </Button>
        </div>
        <Table
          rowKey="id"
          dataSource={orders}
          data-testid="recharge-orders"
          columns={[
            { title: '订单号', dataIndex: 'externalOrderId' },
            { title: 'SKU', dataIndex: 'sku', width: 140 },
            {
              title: '金额',
              dataIndex: 'amount',
              width: 100,
              render: (v: number) => `¥${Number(v).toFixed(2)}`,
            },
            { title: '状态', dataIndex: 'status', width: 110 },
            {
              title: '时间',
              dataIndex: 'createdAt',
              render: (v: string) => dayjs(v).format('YYYY-MM-DD HH:mm'),
            },
            { title: '交付信息', dataIndex: 'deliveryContent', ellipsis: true },
          ]}
        />
      </section>

      <Modal
        title="申请代充办理"
        open={open}
        confirmLoading={submitting}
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
            message.success('申请已提交')
            setOpen(false)
            loadOrders()
          } finally {
            setSubmitting(false)
          }
        }}
      >
        <Form form={form} layout="vertical">
          <Form.Item label="商品">
            <Input disabled value={current ? `${current.name}（¥${Number(current.priceCny).toFixed(2)}）` : ''} />
          </Form.Item>
          <Form.Item name="quantity" label="数量" rules={[{ required: true }]}>
            <InputNumber min={1} max={20} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="buyerPhone" label="联系电话">
            <Input placeholder="可选" />
          </Form.Item>
          <Form.Item name="buyerMessage" label="备注 / 账号信息">
            <Input.TextArea rows={3} placeholder="填写需要代充的账号或特殊要求" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
