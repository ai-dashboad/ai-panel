import { useEffect, useState } from 'react'
import { Card, Col, Row, Statistic, Table, Typography } from 'antd'
import dayjs from 'dayjs'
import { billingApi, type BillingMe, type BillingRecord } from '@/api/billing'

export default function UsagePage() {
  const [me, setMe] = useState<BillingMe | null>(null)
  const [records, setRecords] = useState<BillingRecord[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    setLoading(true)
    Promise.all([billingApi.me(), billingApi.records({ page: 1, size: 50 })])
      .then(([meRes, recRes]) => {
        setMe(meRes.data)
        setRecords(recRes.data.list || [])
      })
      .finally(() => setLoading(false))
  }, [])

  return (
    <div>
      <Typography.Title level={3} style={{ marginTop: 0 }}>
        My Quota
      </Typography.Title>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={24} md={8}>
          <Card>
            <Statistic title="Balance" prefix="$" value={me?.balance ?? 0} precision={4} />
          </Card>
        </Col>
        <Col xs={24} md={8}>
          <Card>
            <Statistic title="Granted" prefix="$" value={me?.totalGranted ?? 0} precision={4} />
          </Card>
        </Col>
        <Col xs={24} md={8}>
          <Card>
            <Statistic
              title="Spent"
              prefix="$"
              value={me?.summary?.totalCost ?? me?.totalSpent ?? 0}
              precision={6}
            />
          </Card>
        </Col>
      </Row>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={records}
        columns={[
          { title: 'Model', dataIndex: 'modelId' },
          { title: 'In', dataIndex: 'inputTokens', width: 100 },
          { title: 'Out', dataIndex: 'outputTokens', width: 100 },
          {
            title: 'Cost',
            dataIndex: 'cost',
            width: 120,
            render: (v: number) => `$${Number(v || 0).toFixed(6)}`,
          },
          {
            title: 'Time',
            dataIndex: 'createdAt',
            render: (v: string) => dayjs(v).format('YYYY-MM-DD HH:mm:ss'),
          },
        ]}
      />
    </div>
  )
}
