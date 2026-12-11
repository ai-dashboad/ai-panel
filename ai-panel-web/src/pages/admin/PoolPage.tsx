import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  Form,
  Input,
  InputNumber,
  Modal,
  Statistic,
  Table,
  Tag,
  Typography,
  message,
} from 'antd'
import dayjs from 'dayjs'
import { adminApi, type PoolInfo, type ProviderPoolRow } from '@/api/admin'
import { useI18n } from '@/i18n/useI18n'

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
  const { t } = useI18n(['pool', 'common'])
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
      message.success(t('pool.topupOk'))
      setTopupVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || t('pool.topupFail'))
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
          <h1 style={{ margin: 0, fontSize: 24 }}>{t('pool.title')}</h1>
          <Text type="secondary">{t('pool.subtitle')}</Text>
        </div>
        <Button type="primary" onClick={handleTopup}>
          {t('pool.topup')}
        </Button>
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 12, marginBottom: 24 }}>
        <Card loading={loading}>
          <Statistic title={t('pool.totalBudget')} prefix="$" value={pool?.totalBudget ?? 0} precision={2} />
        </Card>
        <Card loading={loading}>
          <Statistic title={t('pool.allocated')} prefix="$" value={pool?.allocated ?? 0} precision={2} />
        </Card>
        <Card loading={loading}>
          <Statistic title={t('pool.remaining')} prefix="$" value={pool?.remaining ?? 0} precision={2} />
        </Card>
        <Card loading={loading}>
          <Statistic title={t('pool.consumed')} prefix="$" value={pool?.consumed ?? 0} precision={2} />
        </Card>
      </div>

      <h3 style={{ margin: '8px 0 12px', fontSize: 16 }}>{t('pool.upstream')}</h3>
      <Table
        rowKey="id"
        dataSource={providers}
        loading={loading}
        pagination={false}
        locale={{ emptyText: t('common.noData') }}
        columns={[
          { title: t('pool.provider'), dataIndex: 'providerName', width: 140 },
          { title: t('pool.code'), dataIndex: 'providerCode', width: 120 },
          {
            title: t('pool.secretKey'),
            width: 100,
            render: (_, row: ProviderPoolRow) => `${row.activeKeys}/${row.keyCount}`,
          },
          {
            title: t('pool.dailyQuota'),
            render: (_, row: ProviderPoolRow) => {
              if (row.dailyQuota > 0) {
                return (
                  <span>
                    {row.usedQuotaToday} / {row.dailyQuota} (
                    {t('pool.remainingToday', { n: row.remainingQuotaToday })})
                  </span>
                )
              }
              return <Text type="secondary">{t('pool.notSet')}</Text>
            },
          },
          {
            title: t('pool.status'),
            dataIndex: 'enabled',
            width: 100,
            render: (enabled: boolean) => (
              <Tag color={enabled ? 'success' : 'default'}>
                {enabled ? t('pool.enabled') : t('pool.disabled')}
              </Tag>
            ),
          },
        ]}
      />

      <h3 style={{ margin: '24px 0 12px', fontSize: 16 }}>{t('pool.ledger')}</h3>
      <Table
        rowKey="id"
        dataSource={ledger}
        loading={loading}
        size="small"
        pagination={false}
        locale={{ emptyText: t('common.noData') }}
        columns={[
          {
            title: t('pool.time'),
            dataIndex: 'createdAt',
            width: 170,
            render: (time: string) => formatTime(time),
          },
          { title: t('pool.kind'), dataIndex: 'kind', width: 120 },
          { title: t('pool.user'), dataIndex: 'userId', width: 80 },
          {
            title: t('pool.amount'),
            dataIndex: 'amount',
            width: 100,
            render: (amount: number) => Number(amount).toFixed(2),
          },
          { title: t('pool.note'), dataIndex: 'note' },
        ]}
      />

      <Modal
        title={t('pool.modalTitle')}
        open={topupVisible}
        onCancel={() => setTopupVisible(false)}
        onOk={handleSaveTopup}
        confirmLoading={saving}
        width={420}
        okText={t('pool.confirm')}
        cancelText={t('pool.cancel')}
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="amount"
            label={t('pool.amountUsd')}
            rules={[{ required: true, message: t('pool.amountRequired') }]}
          >
            <InputNumber min={1} step={100} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="note" label={t('pool.note')}>
            <Input />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
