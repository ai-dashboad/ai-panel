import { useEffect, useMemo, useState } from 'react'
import { Button, Input, Select, Table, Tag, Typography, message } from 'antd'
import { CopyOutlined } from '@ant-design/icons'
import { fetchPublicModels } from '@/api/publicCatalog'
import type { CatalogModel } from '@/types/model'
import './public.scss'

function protocolLabel(p: string) {
  if (p === 'anthropic') return 'Anthropic'
  if (p === 'wand') return '图像/视频'
  return 'OpenAI'
}

function money(currency: string | undefined, value?: number) {
  if (value == null || Number.isNaN(value)) return '—'
  const sym = currency === 'CNY' ? '¥' : '$'
  return `${sym}${Number(value).toFixed(value >= 10 ? 2 : 3)}`
}

export default function PricingPage() {
  const [rows, setRows] = useState<CatalogModel[]>([])
  const [loading, setLoading] = useState(true)
  const [provider, setProvider] = useState<string>()
  const [keyword, setKeyword] = useState('')
  const origin = typeof window !== 'undefined' ? window.location.origin : ''

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    fetchPublicModels()
      .then((list) => {
        if (!cancelled) setRows(list.filter((m) => m.enabled !== false))
      })
      .catch(() => {
        if (!cancelled) message.error('加载模型价格失败')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [])

  const providers = useMemo(() => {
    const set = new Set(rows.map((r) => r.provider).filter(Boolean))
    return [...set].sort()
  }, [rows])

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase()
    return rows.filter((m) => {
      if (provider && m.provider !== provider) return false
      if (!q) return true
      return (
        m.id.toLowerCase().includes(q) ||
        m.displayName.toLowerCase().includes(q) ||
        (m.provider || '').toLowerCase().includes(q)
      )
    })
  }, [rows, provider, keyword])

  return (
    <div className="public-page">
      <Typography.Title level={1}>模型价格</Typography.Title>
      <p className="lead">
        统一网关售价（每百万 tokens）；峰谷与缓存价按模型配置。员工用本站 Key 调用；上游厂商 Key
        由运营在 Providers 自备。实际扣费 = 成本 × 分组倍率 × 用户计费倍率，以调用日志为准。
        OpenAI 兼容适用于多数 SDK；Anthropic 可用于 Claude Code；图像/视频走 WAND。
      </p>

      <div className="endpoint-grid">
        <div className="endpoint-card">
          <div className="label">OpenAI 兼容</div>
          <code>{origin}/v1</code>
        </div>
        <div className="endpoint-card">
          <div className="label">Anthropic 兼容</div>
          <code>{origin}</code>
        </div>
      </div>

      <div className="public-callouts">
        <div className="public-callout">
          <strong>峰谷价：</strong>
          标「峰谷」的模型按北京时间工作日（周一至周五）09:00–12:00、14:00–18:00 计高峰价，
          其余时间（含周末）计闲时价，以请求到达时间为准。
        </div>
        <div className="public-callout">
          <strong>币种：</strong>
          标「$」的海外模型按美元计价；标「¥」的模型按人民币计价。余额扣费以账户币种与日志为准。
        </div>
      </div>

      <div className="pricing-toolbar">
        <Select
          allowClear
          placeholder="全部厂商"
          style={{ minWidth: 160 }}
          value={provider}
          onChange={setProvider}
          options={providers.map((p) => ({ value: p, label: p }))}
        />
        <Input.Search
          allowClear
          placeholder="搜索模型 ID / 名称"
          style={{ maxWidth: 280 }}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
        />
        <Typography.Text type="secondary">{filtered.length} 个模型</Typography.Text>
      </div>

      <div className="pricing-table-wrap">
        <Table
          rowKey="id"
          loading={loading}
          dataSource={filtered}
          pagination={{ pageSize: 20, showSizeChanger: false }}
          scroll={{ x: 1100 }}
          columns={[
            {
              title: '模型',
              fixed: 'left',
              width: 260,
              render: (_, m) => (
                <div className="model-id-cell">
                  <div>
                    <div className="name">{m.displayName}</div>
                    <div className="id">{m.id}</div>
                  </div>
                  <Button
                    size="small"
                    type="text"
                    icon={<CopyOutlined />}
                    onClick={async () => {
                      await navigator.clipboard.writeText(m.id)
                      message.success('模型 ID 已复制')
                    }}
                  />
                </div>
              ),
            },
            {
              title: '厂商',
              dataIndex: 'provider',
              width: 110,
            },
            {
              title: '接口',
              width: 160,
              render: (_, m) => (
                <div className="protocol-tags">
                  {(m.protocols?.length ? m.protocols : ['openai']).map((p) => (
                    <Tag key={p} color={p === 'anthropic' ? 'purple' : p === 'wand' ? 'geekblue' : 'orange'}>
                      {protocolLabel(p)}
                    </Tag>
                  ))}
                  {m.peakEnabled ? <Tag color="volcano">峰谷</Tag> : null}
                </div>
              ),
            },
            {
              title: '输入 / 1M',
              width: 110,
              render: (_, m) => money(m.currency, m.sellInputPricePerMillion),
            },
            {
              title: '输出 / 1M',
              width: 110,
              render: (_, m) => money(m.currency, m.sellOutputPricePerMillion),
            },
            {
              title: '缓存读 / 1M',
              width: 120,
              render: (_, m) =>
                m.sellCacheReadPricePerMillion
                  ? money(m.currency, m.sellCacheReadPricePerMillion)
                  : '—',
            },
            {
              title: '缓存写 / 1M',
              width: 120,
              render: (_, m) =>
                m.sellCacheWritePricePerMillion
                  ? money(m.currency, m.sellCacheWritePricePerMillion)
                  : '—',
            },
            {
              title: '闲时输入',
              width: 110,
              render: (_, m) =>
                m.peakEnabled && m.sellOffPeakInputPricePerMillion
                  ? money(m.currency, m.sellOffPeakInputPricePerMillion)
                  : '—',
            },
            {
              title: '闲时输出',
              width: 110,
              render: (_, m) =>
                m.peakEnabled && m.sellOffPeakOutputPricePerMillion
                  ? money(m.currency, m.sellOffPeakOutputPricePerMillion)
                  : '—',
            },
            {
              title: '上下文',
              width: 90,
              render: (_, m) => {
                if (!m.contextWindow) return '—'
                if (m.contextWindow >= 1_000_000) return `${(m.contextWindow / 1_000_000).toFixed(2)}M`
                return `${Math.round(m.contextWindow / 1000)}K`
              },
            },
            {
              title: '说明',
              dataIndex: 'description',
              ellipsis: true,
            },
          ]}
        />
      </div>
    </div>
  )
}
