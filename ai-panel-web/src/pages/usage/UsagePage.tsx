import { useEffect, useState } from 'react'
import { DatePicker, Pagination, Table } from 'antd'
import dayjs, { type Dayjs } from 'dayjs'
import { billingApi, type BillingMe, type BillingRecord } from '@/api/billing'
import { useI18n } from '@/i18n/useI18n'
import '@/styles/discord-stats.scss'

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
    <div className="dc-stats">
      <div
        className="dc-stats__intro"
        style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'flex-start' }}
      >
        <div>
          <h2 style={{ margin: '0 0 4px', fontSize: 22, fontWeight: 700 }}>{t('usage.title')}</h2>
          <div className="dc-stats__sub">
            {isZh ? '已分配额度与调用记录' : 'Your allocated quota and call history'}
            {me?.billingRate && me.billingRate !== 1
              ? ` · billing rate ${Number(me.billingRate).toFixed(2)}×`
              : ''}
          </div>
        </div>
        <RangePicker onChange={handleDateChange} format="YYYY-MM-DD" />
      </div>

      <div className="dc-stat-grid dc-stat-grid--3" style={{ marginBottom: 12 }}>
        <div className="dc-stat-card">
          <div className="dc-stat-card__label">Allocated Balance</div>
          <div className="dc-stat-card__value">${Number(me?.balance ?? 0).toFixed(2)}</div>
        </div>
        <div className="dc-stat-card">
          <div className="dc-stat-card__label">Total Granted</div>
          <div className="dc-stat-card__value">${Number(me?.totalGranted ?? 0).toFixed(2)}</div>
        </div>
        <div className="dc-stat-card">
          <div className="dc-stat-card__label">Spent (range)</div>
          <div className="dc-stat-card__value">${Number(me?.summary?.totalCost ?? 0).toFixed(2)}</div>
        </div>
      </div>

      <div className="dc-stat-grid dc-stat-grid--3">
        <div className="dc-stat-card">
          <div className="dc-stat-card__label">Requests</div>
          <div className="dc-stat-card__value">{formatNumber(me?.summary?.totalRequests ?? 0)}</div>
        </div>
        <div className="dc-stat-card">
          <div className="dc-stat-card__label">Tokens</div>
          <div className="dc-stat-card__value">{formatNumber(me?.summary?.totalTokens ?? 0)}</div>
        </div>
        <div className="dc-stat-card">
          <div className="dc-stat-card__label">Lifetime Spent</div>
          <div className="dc-stat-card__value">${Number(me?.totalSpent ?? 0).toFixed(2)}</div>
        </div>
      </div>

      <section className="dc-panel" style={{ marginTop: 4 }}>
        <div className="dc-panel__head">
          <h3 className="dc-panel__title">
            <span className="dc-hash">#</span> call-records
          </h3>
        </div>
        <div className="dc-panel__body dc-table-wrap">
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
                render: (v: string) => (v ? dayjs(v).format('YYYY-MM-DD HH:mm:ss') : ''),
              },
              { title: 'Model', dataIndex: 'modelId', width: 140 },
              { title: 'Provider', dataIndex: 'providerCode', width: 110 },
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
        </div>
      </section>
    </div>
  )
}
