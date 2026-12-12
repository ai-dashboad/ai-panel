import { useEffect, useMemo, useState } from 'react'
import { Button, Input, Select, Table, Tag, Typography, message } from 'antd'
import { CopyOutlined } from '@ant-design/icons'
import { fetchPublicModels } from '@/api/publicCatalog'
import type { CatalogModel } from '@/types/model'
import { useI18n } from '@/i18n/useI18n'
import './public.scss'

function protocolLabel(p: string, openai: string, anthropic: string) {
  if (p === 'anthropic') return anthropic
  if (p === 'wand') return 'WAND'
  return openai
}

function money(currency: string | undefined, value?: number) {
  if (value == null || Number.isNaN(value)) return '—'
  const sym = currency === 'CNY' ? '¥' : '$'
  return `${sym}${Number(value).toFixed(value >= 10 ? 2 : 3)}`
}

export default function PricingPage() {
  const { t } = useI18n(['pricing', 'common'])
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
        if (!cancelled) message.error(t('pricing.loadFail'))
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [t])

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
      <Typography.Title level={1}>{t('pricing.title')}</Typography.Title>
      <p className="lead">{t('pricing.subtitle')}</p>

      <div className="endpoint-grid">
        <div className="endpoint-card">
          <div className="label">{t('pricing.openaiCompat')}</div>
          <code>{origin}/v1</code>
        </div>
        <div className="endpoint-card">
          <div className="label">{t('pricing.anthropicCompat')}</div>
          <code>{origin}</code>
        </div>
      </div>

      <div className="public-callouts">
        <div className="public-callout">{t('pricing.peakNote')}</div>
        <div className="public-callout">{t('pricing.currencyNote')}</div>
      </div>

      <div className="pricing-toolbar">
        <Select
          allowClear
          placeholder={t('pricing.allProviders')}
          style={{ minWidth: 160 }}
          value={provider}
          onChange={setProvider}
          options={providers.map((p) => ({ value: p, label: p }))}
        />
        <Input.Search
          allowClear
          placeholder={t('pricing.searchPh')}
          style={{ maxWidth: 280 }}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
        />
        <Typography.Text type="secondary">{t('pricing.count', { n: filtered.length })}</Typography.Text>
      </div>

      <div className="pricing-table-wrap">
        <Table
          rowKey="id"
          loading={loading}
          dataSource={filtered}
          pagination={{ pageSize: 20, showSizeChanger: false }}
          scroll={{ x: 1100 }}
          locale={{ emptyText: t('common.noData') }}
          columns={[
            {
              title: t('pricing.colModel'),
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
                      message.success(t('pricing.copied'))
                    }}
                  />
                </div>
              ),
            },
            {
              title: t('pricing.colProvider'),
              dataIndex: 'provider',
              width: 110,
            },
            {
              title: t('pricing.colApi'),
              width: 160,
              render: (_, m) => (
                <div className="protocol-tags">
                  {(m.protocols?.length ? m.protocols : ['openai']).map((p) => (
                    <Tag key={p} color={p === 'anthropic' ? 'purple' : p === 'wand' ? 'geekblue' : 'orange'}>
                      {protocolLabel(p, t('pricing.openaiCompat'), t('pricing.anthropicCompat'))}
                    </Tag>
                  ))}
                  {m.peakEnabled ? <Tag color="volcano">{t('pricing.peak')}</Tag> : null}
                </div>
              ),
            },
            {
              title: t('pricing.colInput'),
              width: 110,
              render: (_, m) => money(m.currency, m.sellInputPricePerMillion),
            },
            {
              title: t('pricing.colOutput'),
              width: 110,
              render: (_, m) => money(m.currency, m.sellOutputPricePerMillion),
            },
            {
              title: t('pricing.colCacheRead'),
              width: 120,
              render: (_, m) =>
                m.sellCacheReadPricePerMillion
                  ? money(m.currency, m.sellCacheReadPricePerMillion)
                  : '—',
            },
            {
              title: t('pricing.colCacheWrite'),
              width: 120,
              render: (_, m) =>
                m.sellCacheWritePricePerMillion
                  ? money(m.currency, m.sellCacheWritePricePerMillion)
                  : '—',
            },
            {
              title: t('pricing.colOffPeakIn'),
              width: 110,
              render: (_, m) =>
                m.peakEnabled && m.sellOffPeakInputPricePerMillion
                  ? money(m.currency, m.sellOffPeakInputPricePerMillion)
                  : '—',
            },
            {
              title: t('pricing.colOffPeakOut'),
              width: 110,
              render: (_, m) =>
                m.peakEnabled && m.sellOffPeakOutputPricePerMillion
                  ? money(m.currency, m.sellOffPeakOutputPricePerMillion)
                  : '—',
            },
            {
              title: t('pricing.colContext'),
              width: 90,
              render: (_, m) => {
                if (!m.contextWindow) return '—'
                if (m.contextWindow >= 1_000_000) return `${(m.contextWindow / 1_000_000).toFixed(2)}M`
                return `${Math.round(m.contextWindow / 1000)}K`
              },
            },
            {
              title: t('pricing.colNotes'),
              dataIndex: 'description',
              ellipsis: true,
            },
          ]}
        />
      </div>
    </div>
  )
}
