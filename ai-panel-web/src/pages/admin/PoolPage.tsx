import { useEffect, useState } from 'react'
import { Button, Card, Col, Form, InputNumber, Modal, Row, Statistic, Table, message } from 'antd'
import { adminApi, type PoolInfo, type ProviderPoolRow } from '@/api/admin'

export default function PoolPage() {
  const [pool, setPool] = useState<PoolInfo | null>(null)
  const [providers, setProviders] = useState<ProviderPoolRow[]>([])
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    const [p, pr] = await Promise.all([adminApi.pool(), adminApi.poolProviders()])
    setPool(p.data)
    setProviders(pr.data || [])
  }

  useEffect(() => {
    load().catch(() => undefined)
  }, [])

  return (
    <div>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={24} md={6}>
          <Card>
            <Statistic title="Total budget" prefix="$" value={pool?.totalBudget ?? 0} precision={2} />
          </Card>
        </Col>
        <Col xs={24} md={6}>
          <Card>
            <Statistic title="Allocated" prefix="$" value={pool?.allocated ?? 0} precision={2} />
          </Card>
        </Col>
        <Col xs={24} md={6}>
          <Card>
            <Statistic title="Consumed" prefix="$" value={pool?.consumed ?? 0} precision={2} />
          </Card>
        </Col>
        <Col xs={24} md={6}>
          <Card>
            <Statistic title="Remaining" prefix="$" value={pool?.remaining ?? 0} precision={2} />
          </Card>
        </Col>
      </Row>
      <Button type="primary" style={{ marginBottom: 16 }} onClick={() => setOpen(true)}>
        Top up pool
      </Button>
      <Table
        rowKey="id"
        dataSource={providers}
        columns={[
          { title: 'Provider', dataIndex: 'providerCode' },
          { title: 'Name', dataIndex: 'providerName' },
          { title: 'Keys', dataIndex: 'keyCount' },
          { title: 'Active', dataIndex: 'activeKeys' },
          { title: 'Daily quota', dataIndex: 'dailyQuota' },
          { title: 'Used today', dataIndex: 'usedQuotaToday' },
        ]}
      />
      <Modal
        title="Top up model pool"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const { amount } = await form.validateFields()
          await adminApi.poolTopup(amount)
          message.success('Pool topped up')
          setOpen(false)
          load()
        }}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="amount" label="Amount" rules={[{ required: true }]}>
            <InputNumber min={1} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
