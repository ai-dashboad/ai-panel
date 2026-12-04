import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  Col,
  Form,
  Input,
  InputNumber,
  Modal,
  Row,
  Statistic,
  Table,
  Tag,
  Typography,
  message,
} from 'antd'
import dayjs from 'dayjs'
import { adminApi, type PoolInfo, type ProviderPoolRow } from '@/api/admin'

const { Text } = Typography

interface LedgerRecord {
  id: number
  createdAt: string
  kind: string
  userId?: number
  amount: number
  note: string
}

export default function PoolPage() {
  const [pool, setPool] = useState<PoolInfo | null>(null)
  const [providers, setProviders] = useState<ProviderPoolRow[]>([])
  const [ledger, setLedger] = useState<LedgerRecord[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [topupVisible, setTopupVisible] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const [p, prov, led] = await Promise.all([
        adminApi.pool(),
        adminApi.poolProviders(),
        adminApi.ledger(40),
      ])
      setPool(p.data)
      setProviders(prov.data || [])
      const ledgerData = (led.data as any) || []
      setLedger(Array.isArray(ledgerData) ? ledgerData : [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const handleTopup = () => {
    form.resetFields()
    form.setFieldsValue({
      amount: 500,
      note: '',
    })
    setTopupVisible(true)
  }

  const handleSaveTopup = async () => {
    try {
      const values = await form.validateFields()
      setSaving(true)
      const res = await adminApi.poolTopup(values.amount, values.note)
      setPool(res.data)
      message.success('模型池已充值')
      setTopupVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || '充值失败')
    } finally {
      setSaving(false)
    }
  }

  const formatTime = (time: string) => {
    return time ? dayjs(time).format('YYYY-MM-DD HH:mm:ss') : ''
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>模型池</h1>
          <Text type="secondary">管理员视图：池预算与上游渠道配额</Text>
        </div>
        <Button type="primary" onClick={handleTopup}>
          充值模型池
        </Button>
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 12, marginBottom: 24 }}>
        <Card loading={loading}>
          <Statistic title="总预算" prefix="$" value={pool?.totalBudget ?? 0} precision={2} />
        </Card>
        <Card loading={loading}>
          <Statistic title="已分配给员工" prefix="$" value={pool?.allocated ?? 0} precision={2} />
        </Card>
        <Card loading={loading}>
          <Statistic title="剩余可分配" prefix="$" value={pool?.remaining ?? 0} precision={2} />
        </Card>
        <Card loading={loading}>
          <Statistic title="已消费" prefix="$" value={pool?.consumed ?? 0} precision={2} />
        </Card>
      </div>

      <h3 style={{ margin: '8px 0 12px', fontSize: 16 }}>上游渠道</h3>
      <Table
        rowKey="id"
        dataSource={providers}
        loading={loading}
        pagination={false}
        columns={[
          { title: '提供商', dataIndex: 'providerName', width: 140 },
          { title: '代码', dataIndex: 'providerCode', width: 120 },
          {
            title: '密钥',
            width: 100,
            render: (_, row: ProviderPoolRow) => `${row.activeKeys}/${row.keyCount}`,
          },
          {
            title: '每日配额',
            render: (_, row: ProviderPoolRow) => {
              if (row.dailyQuota > 0) {
                return (
                  <span>
                    {row.usedQuotaToday} / {row.dailyQuota} (剩余 {row.remainingQuotaToday})
                  </span>
                )
              }
              return <Text type="secondary">未设置</Text>
            },
          },
          {
            title: '状态',
            dataIndex: 'enabled',
            width: 100,
            render: (enabled: boolean) => (
              <Tag color={enabled ? 'success' : 'default'}>{enabled ? '开启' : '关闭'}</Tag>
            ),
          },
        ]}
      />

      <h3 style={{ margin: '24px 0 12px', fontSize: 16 }}>分配账本</h3>
      <Table
        rowKey="id"
        dataSource={ledger}
        loading={loading}
        size="small"
        pagination={false}
        columns={[
          {
            title: '时间',
            dataIndex: 'createdAt',
            width: 170,
            render: (time: string) => formatTime(time),
          },
          { title: '类型', dataIndex: 'kind', width: 120 },
          { title: '用户', dataIndex: 'userId', width: 80 },
          {
            title: '金额',
            dataIndex: 'amount',
            width: 100,
            render: (amount: number) => Number(amount).toFixed(2),
          },
          { title: '备注', dataIndex: 'note' },
        ]}
      />

      <Modal
        title="充值模型池"
        open={topupVisible}
        onCancel={() => setTopupVisible(false)}
        onOk={handleSaveTopup}
        confirmLoading={saving}
        width={420}
        okText="确认"
        cancelText="取消"
      >
        <Form form={form} layout="vertical">
          <Form.Item name="amount" label="金额 (USD)" rules={[{ required: true, message: '请输入金额' }]}>
            <InputNumber min={1} step={100} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="note" label="备注">
            <Input />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
