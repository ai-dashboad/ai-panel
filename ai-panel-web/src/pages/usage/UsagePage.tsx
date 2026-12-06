import { useEffect, useState } from 'react'
import { Card, Col, DatePicker, Pagination, Row, Statistic, Table, Typography } from 'antd'
import dayjs, { type Dayjs } from 'dayjs'
import { billingApi, type BillingMe, type BillingRecord } from '@/api/billing'
import { useI18n } from '@/i18n/useI18n'

const { RangePicker } = DatePicker

export default function UsagePage() {
  const { t, isZh } = useI18n()
  const [me, setMe] = useState<BillingMe | null>(null)
  const [records, setRecords] = useState<BillingRecord[]>([])
  const [loading, setLoading] = useState(false)
  const [currentPage, setCurrentPage] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [total, setTotal] = useState(0)
  const [dateRange, setDateRange] = useState<[string, string] | null>(null)

  const loadMe = async () => {
    const params = dateRange ? { startDate: dateRange[0], endDate: dateRange[1] } : undefined
    const res = await billingApi.me(params)
    setMe(res.data)
  }

  const loadRecords = async () => {
    const res = await billingApi.records({ page: currentPage, size: pageSize })
    setRecords(res.data.list || [])
    setTotal(res.data.total || 0)
  }

  const load = async () => {
    setLoading(true)
    try {
      await Promise.all([loadMe(), loadRecords()])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [currentPage, pageSize])

  useEffect(() => {
    loadMe()
  }, [dateRange])

  const handleDateChange = (dates: [Dayjs | null, Dayjs | null] | null) => {
    if (dates?.[0] && dates?.[1]) {
      setDateRange([dates[0].format('YYYY-MM-DD'), dates[1].format('YYYY-MM-DD')])
    } else {
      setDateRange(null)
    }
  }

  const formatNumber = (num: number): string => {
    if (num >= 1000000) return `${(num / 1000000).toFixed(1)}M`
    if (num >= 1000) return `${(num / 1000).toFixed(1)}K`
    return String(num || 0)
  }

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', marginBottom: 20, gap: 12 }}>
        <div>
          <Typography.Title level={3} style={{ margin: '0 0 4px' }}>
            {t('usage.title')}
          </Typography.Title>
          <Typography.Text type="secondary" style={{ fontSize: 13 }}>
            {isZh ? '已分配额度与调用记录' : 'Your allocated quota and call history'}
            {me?.billingRate && me.billingRate !== 1
              ? ` · billing rate ${Number(me.billingRate).toFixed(2)}×`
              : ''}
          </Typography.Text>
        </div>
        <RangePicker
          onChange={handleDateChange}
          format="YYYY-MM-DD"
        />
      </div>

      {/* Summary Cards Row 1 */}
      <Row gutter={[16, 16]} style={{ marginBottom: 12 }}>
        <Col xs={24} sm={8}>
          <Card style={{ background: 'linear-gradient(135deg, #fb923c, #ea580c)', border: 'none' }}>
            <Statistic 
              title={<span style={{ color: 'rgba(255,255,255,0.9)' }}>Allocated Balance</span>}
              prefix="$" 
              value={me?.balance ?? 0} 
              precision={2}
              valueStyle={{ color: '#fff', fontWeight: 700 }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic 
              title="Total Granted" 
              prefix="$" 
              value={me?.totalGranted ?? 0} 
              precision={2} 
            />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic
              title="Spent (range)"
              prefix="$"
              value={me?.summary?.totalCost ?? 0}
              precision={2}
            />
          </Card>
        </Col>
      </Row>

      {/* Summary Cards Row 2 */}
      <Row gutter={[16, 16]} style={{ marginBottom: 20 }}>
        <Col xs={24} sm={8}>
          <Card style={{ background: '#f9fafb' }}>
            <Statistic 
              title="Requests"
              value={me?.summary?.totalRequests ?? 0}
              formatter={(v) => formatNumber(Number(v))}
            />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card style={{ background: '#f9fafb' }}>
            <Statistic 
              title="Tokens"
              value={me?.summary?.totalTokens ?? 0}
              formatter={(v) => formatNumber(Number(v))}
            />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card style={{ background: '#f9fafb' }}>
            <Statistic
              title="Lifetime Spent"
              prefix="$"
              value={me?.totalSpent ?? 0}
              precision={2}
            />
          </Card>
        </Col>
      </Row>

      {/* Records Table */}
      <Card title="Call Records">
        <Table
          rowKey="id"
          loading={loading}
          dataSource={records}
          pagination={false}
          columns={[
            {
              title: 'Time',
              dataIndex: 'createdAt',
              width: 170,
              render: (v: string) => v ? dayjs(v).format('YYYY-MM-DD HH:mm:ss') : '',
            },
            {
              title: 'Model',
              dataIndex: 'modelId',
              width: 140,
            },
            {
              title: 'Provider',
              dataIndex: 'providerCode',
              width: 110,
            },
            {
              title: 'Input',
              dataIndex: 'inputTokens',
              width: 90,
              render: (v: number) => formatNumber(v || 0),
            },
            {
              title: 'Output',
              dataIndex: 'outputTokens',
              width: 90,
              render: (v: number) => formatNumber(v || 0),
            },
            {
              title: 'Cost',
              dataIndex: 'cost',
              width: 100,
              render: (v: number) => `$${Number(v || 0).toFixed(4)}`,
            },
          ]}
        />
        <div style={{ marginTop: 16, display: 'flex', justifyContent: 'flex-end' }}>
          <Pagination
            current={currentPage}
            pageSize={pageSize}
            total={total}
            pageSizeOptions={[10, 20, 50]}
            showSizeChanger
            showTotal={(t) => `Total ${t} records`}
            onChange={(page, size) => {
              setCurrentPage(page)
              if (size !== pageSize) {
                setPageSize(size)
                setCurrentPage(1)
              }
            }}
          />
        </div>
      </Card>
    </div>
  )
}
