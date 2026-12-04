import { useEffect, useMemo, useState } from 'react'
import { Button, Input, Segmented, Space, Spin, Typography, message } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { modelApi } from '@/api/model'
import type { CatalogModel, ModelGroup, PriceUnit } from '@/types/model'
import { FALLBACK_GROUPS, FALLBACK_MODELS, PROVIDER_META } from '@/data/catalogFallback'
import ModelCard from '@/components/ModelCard'
import './ModelsPage.scss'

export default function ModelsPage() {
  const [loading, setLoading] = useState(true)
  const [models, setModels] = useState<CatalogModel[]>([])
  const [groups, setGroups] = useState<ModelGroup[]>([])
  const [filterGroup, setFilterGroup] = useState('')
  const [filterProvider, setFilterProvider] = useState('')
  const [keyword, setKeyword] = useState('')
  const [priceUnit, setPriceUnit] = useState<PriceUnit>('1M')

  const load = async () => {
    setLoading(true)
    try {
      const [mRes, gRes] = await Promise.all([modelApi.list(), modelApi.listGroups(false)])
      setModels(mRes.data?.length ? mRes.data : FALLBACK_MODELS)
      setGroups(gRes.data?.length ? gRes.data : FALLBACK_GROUPS)
    } catch {
      setModels(FALLBACK_MODELS)
      setGroups(FALLBACK_GROUPS)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const providerCounts = useMemo(() => {
    const map = new Map<string, number>()
    models.forEach((m) => map.set(m.provider, (map.get(m.provider) || 0) + 1))
    return [...map.entries()].map(([code, count]) => ({
      code,
      name: PROVIDER_META[code]?.name || code,
      count,
    }))
  }, [models])

  const filtered = useMemo(() => {
    return models.filter((m) => {
      if (filterGroup && m.groupCode !== filterGroup) return false
      if (filterProvider && m.provider !== filterProvider) return false
      if (keyword && !`${m.id} ${m.displayName}`.toLowerCase().includes(keyword.toLowerCase())) return false
      return true
    })
  }, [models, filterGroup, filterProvider, keyword])

  return (
    <div className="models-page" data-testid="models-ops">
      <aside className="ops-sidebar">
        <section>
          <h3>Groups</h3>
          <button type="button" className={!filterGroup ? 'active' : ''} onClick={() => setFilterGroup('')}>
            All groups <span>{groups.length}</span>
          </button>
          {groups.map((g) => (
            <button
              key={g.code}
              type="button"
              className={filterGroup === g.code ? 'active' : ''}
              onClick={() => setFilterGroup(g.code)}
            >
              {g.name} <span>{g.modelCount ?? models.filter((m) => m.groupCode === g.code).length}</span>
            </button>
          ))}
        </section>
        <section>
          <h3>Providers</h3>
          <button type="button" className={!filterProvider ? 'active' : ''} onClick={() => setFilterProvider('')}>
            All providers <span>{models.length}</span>
          </button>
          {providerCounts.map((p) => (
            <button
              key={p.code}
              type="button"
              className={filterProvider === p.code ? 'active' : ''}
              onClick={() => setFilterProvider(p.code)}
            >
              {p.name} <span>{p.count}</span>
            </button>
          ))}
        </section>
      </aside>
      <div className="ops-main">
        <div className="toolbar">
          <Typography.Title level={4} style={{ margin: 0 }}>
            Models ({filtered.length})
          </Typography.Title>
          <Space>
            <Input.Search allowClear placeholder="Search model" onSearch={setKeyword} style={{ width: 220 }} />
            <Segmented
              value={priceUnit}
              onChange={(v) => setPriceUnit(v as PriceUnit)}
              options={[
                { label: '/1M', value: '1M' },
                { label: '/1K', value: '1K' },
              ]}
            />
            <Button
              icon={<ReloadOutlined />}
              onClick={async () => {
                await modelApi.refreshCache().catch(() => undefined)
                message.success('Catalog refreshed')
                load()
              }}
            />
          </Space>
        </div>
        <Spin spinning={loading}>
          <div className="grid">
            {filtered.map((m) => (
              <ModelCard key={m.id} model={m} priceUnit={priceUnit} />
            ))}
          </div>
        </Spin>
      </div>
    </div>
  )
}
