import BalanceAvailable from '@/components/BalanceAvailable'
import { useEffect, useState } from 'react'
import { Alert, Radio, Space, Table } from 'antd'
import type { RadioChangeEvent } from 'antd'
import { Link } from 'react-router-dom'
import dayjs from 'dayjs'
import { billingApi, type BillingMe, type BillingRecord, type UsageDaily } from '@/api/billing'
import { adminApi } from '@/api/admin'
import { apiKeyApi } from '@/api/apiKey'
import { providerApi } from '@/api/provider'
import { useUserStore } from '@/stores/user'
import EmptyState from '@/components/EmptyState'
import { useI18n } from '@/i18n/useI18n'
import '@/styles/discord-stats.scss'

interface ChartData {
  dailyLabels: string[]
  dailyRequests: number[]
  modelDistribution: Array<{ name: string; value: number }>
}

export default function DashboardPage() {
  const { t } = useI18n(['dashboard', 'common'])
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
  const [orgTotals, setOrgTotals] = useState<UsageDaily['totals'] | null>(null)
  const [upstreamKeys, setUpstreamKeys] = useState<number | null>(null)
  const isAdmin = user?.role === 'admin'

  useEffect(() => {
    billingApi
      .me()
      .then((res) => setMe(res.data))
      .catch(() => undefined)
    apiKeyApi
      .listKeys()
      .then((res) => setApiKeyCount(res.data.total || res.data.list?.length || 0))
      .catch(() => undefined)
    // Admins monitor the whole organisation; everyone else sees their own traffic.
    const recent = isAdmin
      ? adminApi.billingRecords({ page: 1, size: 5 })
      : billingApi.records({ page: 1, size: 5 })
    recent
      .then((res) => setRecentCalls(((res.data as { list?: BillingRecord[] })?.list as BillingRecord[]) || []))
      .catch(() => undefined)
    const days = chartPeriod === '7d' ? 7 : 30
    billingApi
      .daily({ days, scope: isAdmin ? 'all' : 'me' })
      .then((res) => {
        setChartData({
          dailyLabels: res.data.labels || [],
          dailyRequests: res.data.requests || [],
          modelDistribution: res.data.modelDistribution || [],
        })
        setOrgTotals(res.data.totals || null)
      })
      .catch(() => undefined)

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
  }, [isAdmin, chartPeriod])

  const handlePeriodChange = (e: RadioChangeEvent) => {
    setChartPeriod(e.target.value)
  }

  const formatNumber = (num: number): string => {
    if (num >= 1000000) return `${(num / 1000000).toFixed(1)}M`
    if (num >= 1000) return `${(num / 1000).toFixed(1)}K`
    return num.toString()
  }

  const needsUpstream = isAdmin && upstreamKeys === 0
  const needsBalance = !isAdmin && (me?.balance ?? 0) <= 0
  const money = (n: number | undefined) => `$${Number(n ?? 0).toFixed(2)}`
  const periodLabel = chartPeriod === '7d' ? t('dashboard.period7') : t('dashboard.period30')

  return (
    <div className="dc-stats">
      <div className="dc-stats__intro">
        <h2 style={{ margin: '0 0 4px', fontSize: 22, fontWeight: 700 }}>
          {t('dashboard.welcome', { name: user?.username || 'user' })}
        </h2>
        <div className="dc-stats__sub">
          {isAdmin ? t('dashboard.subtitleAdmin') : t('dashboard.subtitle')}
        </div>
      </div>

      {(needsUpstream || needsBalance) && (
        <Alert
          className="dc-alert-discord"
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={needsUpstream ? t('dashboard.goLiveWarn') : t('dashboard.lowBalanceWarn')}
          description={
            <Space direction="vertical" size={4}>
              {needsUpstream ? (
                <span>
                  {t('dashboard.noUpstream')}{' '}
                  <Link to="/providers">{t('dashboard.providersLink')}</Link>
                </span>
              ) : null}
              {needsBalance ? (
                <span>
                  {t('dashboard.noBalance')}{' '}
                  <Link to="/recharge">{t('dashboard.rechargeLink')}</Link>
                </span>
              ) : null}
            </Space>
          }
        />
      )}

      <div className="dc-stat-grid">
        {isAdmin ? (
          <>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.revenue')}</div>
              <div className="dc-stat-card__value">{money(orgTotals?.cost)}</div>
              <div className="dc-stat-card__hint">{periodLabel}</div>
            </div>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.margin')}</div>
              <div className="dc-stat-card__value">{money(orgTotals?.margin)}</div>
              <div className="dc-stat-card__hint">
                {t('dashboard.costBasisHint', { amount: money(orgTotals?.costBasis) })}
              </div>
            </div>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.customers')}</div>
              <div className="dc-stat-card__value">{orgTotals?.customers ?? '—'}</div>
              <div className="dc-stat-card__hint">
                {t('dashboard.activeUsers', { count: orgTotals?.activeUsers ?? 0, period: periodLabel })}
              </div>
            </div>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.requests')}</div>
              <div className="dc-stat-card__value">{formatNumber(orgTotals?.requests ?? 0)}</div>
              <div className="dc-stat-card__hint">
                {t('dashboard.tokens')}: {formatNumber(orgTotals?.tokens ?? 0)}
              </div>
            </div>
          </>
        ) : (
          <>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.apiKeys')}</div>
              <div className="dc-stat-card__value">{apiKeyCount}</div>
            </div>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.requests')}</div>
              <div className="dc-stat-card__value">
                {formatNumber(orgTotals?.requests ?? me?.summary?.totalRequests ?? 0)}
              </div>
            </div>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.spent')}</div>
              <div className="dc-stat-card__value">
                {money(orgTotals?.cost ?? me?.summary?.totalCost ?? me?.totalSpent)}
              </div>
              <div className="dc-stat-card__hint">{periodLabel}</div>
            </div>
            <div className="dc-stat-card">
              <div className="dc-stat-card__label">{t('dashboard.balance')}</div>
              <div className="dc-stat-card__value">
                {money(me?.balance ?? user?.balance)}
              </div>
              <div className="dc-stat-card__hint">
                <BalanceAvailable available={me?.availableBalance} held={me?.held} />
              </div>
            </div>
          </>
        )}
      </div>

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'minmax(0, 2fr) minmax(0, 1fr)',
          gap: 12,
          marginBottom: 16,
        }}
        className="dc-stats-charts"
      >
        <section className="dc-panel">
          <div className="dc-panel__head">
            <h3 className="dc-panel__title">
              <span className="dc-hash">#</span> {t('dashboard.traffic')}
            </h3>
            <Radio.Group value={chartPeriod} onChange={handlePeriodChange} size="small">
              <Radio.Button value="7d">{t('dashboard.period7')}</Radio.Button>
              <Radio.Button value="30d">{t('dashboard.period30')}</Radio.Button>
            </Radio.Group>
          </div>
          <div className="dc-panel__body">
            <UsageChart
              labels={chartData.dailyLabels}
              data={chartData.dailyRequests}
              emptyText={t('dashboard.noData')}
            />
          </div>
        </section>

        <section className="dc-panel">
          <div className="dc-panel__head">
            <h3 className="dc-panel__title">
              <span className="dc-hash">#</span> {t('dashboard.models')}
            </h3>
          </div>
          <div className="dc-panel__body">
            <ModelPieChart data={chartData.modelDistribution} emptyText={t('dashboard.noData')} />
          </div>
        </section>
      </div>

      <section className="dc-panel">
        <div className="dc-panel__head">
          <h3 className="dc-panel__title">
            <span className="dc-hash">#</span> {t('dashboard.recent')}
          </h3>
          <Link to="/usage">{t('dashboard.viewAll')}</Link>
        </div>
        <div className="dc-panel__body dc-table-wrap">
          <Table
            rowKey="id"
            dataSource={recentCalls}
            pagination={false}
            locale={{ emptyText: <EmptyState compact title={t('dashboard.noData')} /> }}
            columns={[
              {
                title: t('dashboard.colTime'),
                dataIndex: 'createdAt',
                width: 180,
                render: (v: string) => dayjs(v).format('YYYY-MM-DD HH:mm:ss'),
              },
              { title: t('dashboard.colModel'), dataIndex: 'modelId' },
              {
                title: t('dashboard.colTokens'),
                width: 100,
                render: (_: unknown, record: BillingRecord) =>
                  formatNumber((record.inputTokens || 0) + (record.outputTokens || 0)),
              },
              {
                title: t('dashboard.colCost'),
                dataIndex: 'cost',
                width: 120,
                render: (v: number) => `$${Number(v || 0).toFixed(6)}`,
              },
            ]}
          />
        </div>
      </section>

      <style>{`
        @media (max-width: 960px) {
          .dc-stats-charts { grid-template-columns: 1fr !important; }
        }
      `}</style>
    </div>
  )
}

function UsageChart({
  labels,
  data,
  emptyText,
}: {
  labels: string[]
  data: number[]
  emptyText: string
}) {
  if (!data.length) {
    return (
      <div className="dc-empty">
        <EmptyState title={emptyText} />
      </div>
    )
  }

  const width = 800
  const height = 300
  const padding = { top: 24, right: 20, bottom: 40, left: 48 }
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
    <svg className="dc-chart" width="100%" height={height} viewBox={`0 0 ${width} ${height}`}>
      <defs>
        <linearGradient id="dcAreaGlow" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#5865f2" stopOpacity="0.35" />
          <stop offset="100%" stopColor="#5865f2" stopOpacity="0" />
        </linearGradient>
        <filter id="dcLineGlow" x="-20%" y="-20%" width="140%" height="140%">
          <feGaussianBlur stdDeviation="2.5" result="blur" />
          <feMerge>
            <feMergeNode in="blur" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
      </defs>
      <path className="dc-chart__area" d={areaD} />
      <path className="dc-chart__line" d={pathD} pathLength={1} />
      {points.map((p, i) => (
        <circle key={i} className="dc-chart__dot" cx={p.x} cy={p.y} r="3.5" />
      ))}
      {labels.map((label, i) =>
        labels.length > 10 && i % Math.ceil(labels.length / 8) !== 0 && i !== labels.length - 1 ? null : (
        <text
          key={i}
          className="dc-chart__label"
          x={padding.left + (i / (data.length - 1 || 1)) * chartWidth}
          y={height - 14}
          textAnchor="middle"
        >
          {label.slice(5)}
        </text>
        ),
      )}
      <line
        className="dc-chart__axis"
        x1={padding.left}
        y1={padding.top}
        x2={padding.left}
        y2={height - padding.bottom}
      />
      <line
        className="dc-chart__axis"
        x1={padding.left}
        y1={height - padding.bottom}
        x2={width - padding.right}
        y2={height - padding.bottom}
      />
    </svg>
  )
}

function ModelPieChart({
  data,
  emptyText,
}: {
  data: Array<{ name: string; value: number }>
  emptyText: string
}) {
  if (!data.length) {
    return (
      <div className="dc-empty" style={{ height: 260 }}>
        <EmptyState title={emptyText} />
      </div>
    )
  }

  const size = 220
  const centerX = size / 2
  const centerY = size / 2
  const radius = 78
  const innerRadius = 48
  const total = data.reduce((sum, item) => sum + item.value, 0)
  const colors = ['#5865f2', '#23a559', '#f0b232', '#f23f43', '#00a8fc', '#eb459e']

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
    <div style={{ display: 'flex', alignItems: 'center', gap: 16, flexWrap: 'wrap' }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        <defs>
          <filter id="dcDonutGlow" x="-30%" y="-30%" width="160%" height="160%">
            <feGaussianBlur stdDeviation="3" result="b" />
            <feMerge>
              <feMergeNode in="b" />
              <feMergeNode in="SourceGraphic" />
            </feMerge>
          </filter>
        </defs>
        {slices.map((slice, i) => (
          <path key={i} d={slice.path} fill={slice.color} filter="url(#dcDonutGlow)" opacity={0.95} />
        ))}
        <circle cx={centerX} cy={centerY} r={innerRadius - 2} style={{ fill: 'var(--dc-bg-secondary)' }} />
        <text
          x={centerX}
          y={centerY - 4}
          textAnchor="middle"
          style={{ fill: 'var(--dc-header)' }}
          fontSize="18"
          fontWeight="700"
        >
          {total}
        </text>
      </svg>
      <div className="dc-donut-legend">
        {slices.map((slice, i) => (
          <div key={i} className="row">
            <span className="swatch" style={{ background: slice.color, color: slice.color }} />
            <span>{slice.name}</span>
            <span className="val">{slice.value}</span>
          </div>
        ))}
      </div>
    </div>
  )
}
