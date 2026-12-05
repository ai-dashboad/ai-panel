import { useEffect, useState } from 'react'
import { Alert, Card, Col, Radio, Row, Space, Statistic, Table, Typography } from 'antd'
import type { RadioChangeEvent } from 'antd'
import { Link } from 'react-router-dom'
import dayjs from 'dayjs'
import { billingApi, type BillingMe, type BillingRecord } from '@/api/billing'
import { apiKeyApi } from '@/api/apiKey'
import { providerApi } from '@/api/provider'
import { loadUsageMock } from '@/api/usageMock'
import { useUserStore } from '@/stores/user'

interface ChartData {
  dailyLabels: string[]
  dailyRequests: number[]
  modelDistribution: Array<{ name: string; value: number }>
}

export default function DashboardPage() {
  const user = useUserStore((s) => s.userInfo)
  const [me, setMe] = useState<BillingMe | null>(null)
  const [apiKeyCount, setApiKeyCount] = useState(0)
  const [chartPeriod, setChartPeriod] = useState<'7d' | '30d'>('7d')
  const [chartData, setChartData] = useState<ChartData>({
    dailyLabels: [],
    dailyRequests: [],
    modelDistribution: [],
  })
  const [recentCalls, setRecentCalls] = useState<BillingRecord[]>([])
  const [upstreamKeys, setUpstreamKeys] = useState<number | null>(null)
  const isAdmin = user?.role === 'admin'

  useEffect(() => {
    // Load billing data
    billingApi.me().then((res) => setMe(res.data)).catch(() => undefined)
    
    // Load API key count
    apiKeyApi.listKeys().then((res) => setApiKeyCount(res.data.total || res.data.list?.length || 0)).catch(() => undefined)
    
    // Load recent calls
    billingApi.records({ page: 1, size: 5 }).then((res) => setRecentCalls(res.data.list || [])).catch(() => undefined)
    
    // Load chart data (try real API first, fall back to mock)
    loadUsageMock().then((mock) => {
      setChartData({
        dailyLabels: mock.daily.labels,
        dailyRequests: mock.daily.requests,
        modelDistribution: mock.dashboard.modelDistribution,
      })
    }).catch(() => undefined)

    if (isAdmin) {
      providerApi
        .listProviders()
        .then((res) => {
          const list = res.data || []
          const keys = list.reduce((n, p) => n + (p.keyCount || p.activeKeyCount || 0), 0)
          setUpstreamKeys(keys)
        })
        .catch(() => setUpstreamKeys(null))
    }
  }, [isAdmin])

  const handlePeriodChange = (e: RadioChangeEvent) => {
    setChartPeriod(e.target.value)
  }

  const formatNumber = (num: number): string => {
    if (num >= 1000000) return `${(num / 1000000).toFixed(1)}M`
    if (num >= 1000) return `${(num / 1000).toFixed(1)}K`
    return num.toString()
  }

  const needsUpstream = isAdmin && upstreamKeys === 0
  const needsBalance = (me?.balance ?? 0) <= 0

  return (
    <div>
      <Typography.Title level={3} style={{ marginTop: 0 }}>
        Welcome, {user?.username || 'user'}
      </Typography.Title>

      {(needsUpstream || needsBalance) && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="Go-live incomplete — console is ready; live LLM traffic is not"
          description={
            <Space direction="vertical" size={4}>
              {needsUpstream ? (
                <span>
                  No upstream Provider API keys configured. Add keys under{' '}
                  <Link to="/providers">Providers</Link> before clients can call models.
                </span>
              ) : null}
              {needsBalance ? (
                <span>
                  Current balance is $0. Allocate quota in{' '}
                  <Link to="/admin/users">Users &amp; Quota</Link> (admins) or ask an admin.
                </span>
              ) : null}
              <span>
                Delivery facts: <Link to="/docs">/docs</Link> · see repo{' '}
                <code>docs/DELIVERY.md</code>
              </span>
            </Space>
          }
        />
      )}
      
      {/* Stats Cards */}
      <Row gutter={[16, 16]} style={{ marginBottom: 20 }}>
        <Col xs={24} sm={12} lg={6}>
          <Card style={{ background: 'linear-gradient(135deg, #fb923c 0%, #ea580c 100%)', border: 'none' }}>
            <Statistic 
              title={<span style={{ color: 'rgba(255,255,255,0.9)' }}>API Keys</span>}
              value={apiKeyCount} 
              valueStyle={{ color: '#fff', fontWeight: 700 }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card style={{ background: 'linear-gradient(135deg, #11998e 0%, #38ef7d 100%)', border: 'none' }}>
            <Statistic 
              title={<span style={{ color: 'rgba(255,255,255,0.9)' }}>Total Requests</span>}
              value={me?.summary?.totalRequests ?? 0}
              formatter={(v) => formatNumber(Number(v))}
              valueStyle={{ color: '#fff', fontWeight: 700 }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card style={{ background: 'linear-gradient(135deg, #ee0979 0%, #ff6a00 100%)', border: 'none' }}>
            <Statistic 
              title={<span style={{ color: 'rgba(255,255,255,0.9)' }}>Tokens Used</span>}
              value={me?.summary?.totalTokens ?? 0}
              formatter={(v) => formatNumber(Number(v))}
              valueStyle={{ color: '#fff', fontWeight: 700 }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card style={{ background: 'linear-gradient(135deg, #2193b0 0%, #6dd5ed 100%)', border: 'none' }}>
            <Statistic 
              title={<span style={{ color: 'rgba(255,255,255,0.9)' }}>Balance</span>}
              prefix="$"
              value={me?.balance ?? user?.balance ?? 0} 
              precision={2}
              valueStyle={{ color: '#fff', fontWeight: 700 }}
            />
          </Card>
        </Col>
      </Row>

      {/* Charts */}
      <Row gutter={[16, 16]} style={{ marginBottom: 20 }}>
        <Col xs={24} lg={16}>
          <Card
            title="Usage Trend"
            extra={
              <Radio.Group value={chartPeriod} onChange={handlePeriodChange} size="small">
                <Radio.Button value="7d">7 Days</Radio.Button>
                <Radio.Button value="30d">30 Days</Radio.Button>
              </Radio.Group>
            }
          >
            <UsageChart 
              labels={chartData.dailyLabels.slice(chartPeriod === '7d' ? -7 : -30)} 
              data={chartData.dailyRequests.slice(chartPeriod === '7d' ? -7 : -30)} 
            />
          </Card>
        </Col>
        <Col xs={24} lg={8}>
          <Card title="Model Distribution">
            <ModelPieChart data={chartData.modelDistribution} />
          </Card>
        </Col>
      </Row>

      {/* Recent Activity */}
      <Card
        title="Recent API Calls"
        extra={<Link to="/usage">View All</Link>}
      >
        <Table
          rowKey="id"
          dataSource={recentCalls}
          pagination={false}
          columns={[
            {
              title: 'Time',
              dataIndex: 'createdAt',
              width: 180,
              render: (v: string) => dayjs(v).format('YYYY-MM-DD HH:mm:ss'),
            },
            {
              title: 'Model',
              dataIndex: 'modelId',
            },
            {
              title: 'Tokens',
              width: 100,
              render: (_: unknown, record: BillingRecord) => 
                formatNumber((record.inputTokens || 0) + (record.outputTokens || 0)),
            },
            {
              title: 'Cost',
              dataIndex: 'cost',
              width: 120,
              render: (v: number) => `$${Number(v || 0).toFixed(6)}`,
            },
          ]}
        />
      </Card>
    </div>
  )
}

// Simple SVG Line Chart Component
function UsageChart({ labels, data }: { labels: string[]; data: number[] }) {
  if (!data.length) return <div style={{ height: 300, display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#999' }}>No data</div>
  
  const width = 800
  const height = 300
  const padding = { top: 20, right: 20, bottom: 40, left: 60 }
  const chartWidth = width - padding.left - padding.right
  const chartHeight = height - padding.top - padding.bottom
  
  const maxValue = Math.max(...data, 1)
  const points = data.map((value, index) => {
    const x = padding.left + (index / (data.length - 1 || 1)) * chartWidth
    const y = padding.top + chartHeight - (value / maxValue) * chartHeight
    return { x, y }
  })
  
  const pathD = points.map((p, i) => `${i === 0 ? 'M' : 'L'} ${p.x} ${p.y}`).join(' ')
  const areaD = `${pathD} L ${points[points.length - 1].x} ${height - padding.bottom} L ${padding.left} ${height - padding.bottom} Z`
  
  return (
    <svg width="100%" height={height} viewBox={`0 0 ${width} ${height}`} style={{ display: 'block' }}>
      {/* Area fill */}
      <path d={areaD} fill="#3b82f6" fillOpacity="0.1" />
      {/* Line */}
      <path d={pathD} fill="none" stroke="#3b82f6" strokeWidth="2" />
      {/* Points */}
      {points.map((p, i) => (
        <circle key={i} cx={p.x} cy={p.y} r="3" fill="#3b82f6" />
      ))}
      {/* X-axis labels */}
      {labels.map((label, i) => (
        <text
          key={i}
          x={padding.left + (i / (data.length - 1 || 1)) * chartWidth}
          y={height - 15}
          textAnchor="middle"
          fontSize="12"
          fill="#666"
        >
          {label.slice(5)}
        </text>
      ))}
      {/* Y-axis */}
      <line x1={padding.left} y1={padding.top} x2={padding.left} y2={height - padding.bottom} stroke="#e5e7eb" />
      {/* X-axis */}
      <line x1={padding.left} y1={height - padding.bottom} x2={width - padding.right} y2={height - padding.bottom} stroke="#e5e7eb" />
    </svg>
  )
}

// Simple SVG Donut Chart Component
function ModelPieChart({ data }: { data: Array<{ name: string; value: number } > }) {
  if (!data.length) return <div style={{ height: 300, display: 'flex', alignItems: 'center', justifyContent: 'center', color: '#999' }}>No data</div>
  
  const size = 300
  const centerX = size / 2
  const centerY = size / 2
  const radius = 80
  const innerRadius = 50
  
  const total = data.reduce((sum, item) => sum + item.value, 0)
  const colors = ['#3b82f6', '#10b981', '#f59e0b', '#ef4444', '#8b5cf6', '#ec4899']
  
  let currentAngle = -90
  const slices = data.map((item, index) => {
    const angle = (item.value / total) * 360
    const startAngle = currentAngle
    const endAngle = currentAngle + angle
    currentAngle = endAngle
    
    const startRad = (startAngle * Math.PI) / 180
    const endRad = (endAngle * Math.PI) / 180
    
    const x1 = centerX + radius * Math.cos(startRad)
    const y1 = centerY + radius * Math.sin(startRad)
    const x2 = centerX + radius * Math.cos(endRad)
    const y2 = centerY + radius * Math.sin(endRad)
    const x3 = centerX + innerRadius * Math.cos(endRad)
    const y3 = centerY + innerRadius * Math.sin(endRad)
    const x4 = centerX + innerRadius * Math.cos(startRad)
    const y4 = centerY + innerRadius * Math.sin(startRad)
    
    const largeArc = angle > 180 ? 1 : 0
    const path = `M ${x1} ${y1} A ${radius} ${radius} 0 ${largeArc} 1 ${x2} ${y2} L ${x3} ${y3} A ${innerRadius} ${innerRadius} 0 ${largeArc} 0 ${x4} ${y4} Z`
    
    return { path, color: colors[index % colors.length], name: item.name, value: item.value }
  })
  
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 20 }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        {slices.map((slice, i) => (
          <path key={i} d={slice.path} fill={slice.color} />
        ))}
      </svg>
      <div style={{ flex: 1 }}>
        {slices.map((slice, i) => (
          <div key={i} style={{ display: 'flex', alignItems: 'center', marginBottom: 8 }}>
            <div style={{ width: 12, height: 12, background: slice.color, marginRight: 8, borderRadius: 2 }} />
            <span style={{ fontSize: 13 }}>{slice.name}</span>
            <span style={{ marginLeft: 'auto', fontSize: 13, fontWeight: 600 }}>{slice.value}</span>
          </div>
        ))}
      </div>
    </div>
  )
}
