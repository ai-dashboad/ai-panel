import { useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Button,
  Col,
  Drawer,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Row,
  Segmented,
  Select,
  Skeleton,
  Space,
  Switch,
  Table,
  Typography,
  message,
} from 'antd'
import { ReloadOutlined, SearchOutlined } from '@ant-design/icons'
import { modelApi } from '@/api/model'
import { sysdictApi } from '@/api/sysdict'
import type { CatalogModel, ModelGroup, PriceUnit } from '@/types/model'
import { FALLBACK_GROUPS, FALLBACK_MODELS, PROVIDER_META } from '@/data/catalogFallback'
import ModelCard from '@/components/ModelCard'
import { useI18n } from '@/i18n/useI18n'
import './ModelsPage.scss'

export default function ModelsPage() {
  const { t } = useI18n(['models', 'providers', 'common'])
  const [loading, setLoading] = useState(true)
  const [models, setModels] = useState<CatalogModel[]>([])
  const [groups, setGroups] = useState<ModelGroup[]>([])
  const [allGroups, setAllGroups] = useState<ModelGroup[]>([])

  const [filterGroup, setFilterGroup] = useState('')
  const [filterProvider, setFilterProvider] = useState('')
  const [filterPricing, setFilterPricing] = useState('')
  const [searchQuery, setSearchQuery] = useState('')
  const [priceUnit, setPriceUnit] = useState<PriceUnit>('1M')
  const [sortBy, setSortBy] = useState<'name' | 'provider' | 'price'>('name')
  const [viewMode, setViewMode] = useState<'grid' | 'list'>('grid')

  const [groupsDrawer, setGroupsDrawer] = useState(false)
  const [savingGroup, setSavingGroup] = useState(false)
  const [editingGroupCode, setEditingGroupCode] = useState('')
  const [groupForm] = Form.useForm()

  const [modelDialog, setModelDialog] = useState(false)
  const [savingModel, setSavingModel] = useState(false)
  const [upstreamTip, setUpstreamTip] = useState<number | null>(null)
  const [editingModelId, setEditingModelId] = useState('')
  const [modelForm] = Form.useForm()

  const loadCatalog = async () => {
    setLoading(true)
    try {
      const [modelsRes, groupsRes, healthRes] = await Promise.allSettled([
        modelApi.list(),
        modelApi.listGroups(true),
        modelApi.healthMetrics(24, 24),
      ])

      const apiModels =
        modelsRes.status === 'fulfilled' && Array.isArray(modelsRes.value.data)
          ? modelsRes.value.data
          : []

      let modelsList = apiModels.length ? apiModels : FALLBACK_MODELS

      const apiGroups =
        groupsRes.status === 'fulfilled' && Array.isArray(groupsRes.value.data)
          ? groupsRes.value.data
          : []
      setGroups(apiGroups.length ? apiGroups : FALLBACK_GROUPS)

      if (healthRes.status === 'fulfilled' && healthRes.value.data) {
        const health = healthRes.value.data
        modelsList = modelsList.map((m) => ({
          ...m,
          metrics: health[m.id] || m.metrics,
        }))
      }

      // Enrich sell price if API omitted group pricing
      modelsList = modelsList.map((m) => {
        if (m.sellInputPricePerMillion != null) return m
        const g = groups.find((x) => x.code === m.groupCode)
        const mult = g?.priceMultiplier ?? m.priceMultiplier ?? 1
        return {
          ...m,
          priceMultiplier: mult,
          groupName: m.groupName || g?.name,
          sellInputPricePerMillion: +((m.inputPrice || 0) * mult * 1000).toFixed(4),
          sellOutputPricePerMillion: +((m.outputPrice || 0) * mult * 1000).toFixed(4),
          pricingType: m.pricingType || 'usage',
          labels: m.labels?.length ? m.labels : ['chat', m.provider],
        }
      })

      setModels(modelsList)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadCatalog()
  }, [])

  const usageCount = useMemo(
    () => models.filter((m) => (m.pricingType || 'usage') === 'usage').length,
    [models]
  )

  const providerCounts = useMemo(() => {
    const map = new Map<string, number>()
    for (const m of models) {
      map.set(m.provider, (map.get(m.provider) || 0) + 1)
    }
    return [...map.entries()]
      .map(([code, count]) => ({
        code,
        name: PROVIDER_META[code]?.name || code,
        count,
      }))
      .sort((a, b) => b.count - a.count)
  }, [models])

  const filteredModels = useMemo(() => {
    let list = models.filter((model) => {
      const q = searchQuery.trim().toLowerCase()
      if (
        q &&
        !model.displayName.toLowerCase().includes(q) &&
        !model.id.toLowerCase().includes(q)
      ) {
        return false
      }
      if (filterGroup && model.groupCode !== filterGroup) return false
      if (filterProvider && model.provider !== filterProvider) return false
      if (filterPricing && (model.pricingType || 'usage') !== filterPricing) return false
      return true
    })

    list = [...list].sort((a, b) => {
      if (sortBy === 'provider') return a.provider.localeCompare(b.provider)
      if (sortBy === 'price') {
        return (a.sellInputPricePerMillion || 0) - (b.sellInputPricePerMillion || 0)
      }
      return a.id.localeCompare(b.id)
    })
    return list
  }, [models, searchQuery, filterGroup, filterProvider, filterPricing, sortBy])

  const formatMult = (v: number) => {
    return Number.isInteger(v) ? String(v) : String(v)
  }

  const countByGroup = (code: string) => {
    return models.filter((m) => m.groupCode === code).length
  }

  const handleOpenGroupsDrawer = async () => {
    setGroupsDrawer(true)
    resetGroupForm()
    try {
      const res = await modelApi.listGroups(false)
      setAllGroups(res.data || [])
    } catch {
      setAllGroups(groups)
    }
  }

  const resetGroupForm = () => {
    setEditingGroupCode('')
    groupForm.resetFields()
    groupForm.setFieldsValue({
      enabled: true,
      priceMultiplier: 1,
      modelIds: [],
    })
  }

  const handleEditGroup = async (row: ModelGroup) => {
    setEditingGroupCode(row.code)
    groupForm.setFieldsValue({
      code: row.code,
      name: row.name,
      priceMultiplier: row.priceMultiplier,
      enabled: row.enabled !== false,
    })
    try {
      const res = await modelApi.getGroup(row.code)
      groupForm.setFieldsValue({
        modelIds: res.data.modelIds || [],
      })
    } catch {
      groupForm.setFieldsValue({ modelIds: [] })
    }
  }

  const handleSaveGroup = async () => {
    try {
      const values = await groupForm.validateFields()
      if (!values.code || !values.name) {
        message.warning(t('models.codeNameRequired'))
        return
      }
      setSavingGroup(true)
      const payload = {
        code: values.code,
        name: values.name,
        priceMultiplier: values.priceMultiplier,
        enabled: values.enabled,
        modelIds: values.modelIds,
      }
      if (editingGroupCode) {
        await modelApi.updateGroup(editingGroupCode, payload)
      } else {
        await modelApi.saveGroup(payload)
      }
      message.success(t('models.groupSaved'))
      await handleOpenGroupsDrawer()
      await loadCatalog()
    } catch (err: any) {
      if (err?.errorFields) return
      message.error(err?.message || t('models.saveFailed'))
    } finally {
      setSavingGroup(false)
    }
  }

  const handleRemoveGroup = async (row: ModelGroup) => {
    Modal.confirm({
      title: t('models.deleteGroup'),
      content: t('models.deleteGroupContent', { code: row.code }),
      onOk: async () => {
        try {
          await modelApi.deleteGroup(row.code)
          message.success(t('models.deleted'))
          await handleOpenGroupsDrawer()
          await loadCatalog()
        } catch (err: any) {
          message.error(err?.message || t('models.deleteFailed'))
        }
      },
    })
  }

  const handleOpenModelDialog = (m?: CatalogModel) => {
    setEditingModelId(m?.id || '')
    setUpstreamTip(null)
    modelForm.setFieldsValue({
      id: m?.id || '',
      displayName: m?.displayName || '',
      provider: m?.provider || '',
      groupCode: m?.groupCode || '',
      inputPrice: m?.inputPrice || 0,
      outputPrice: m?.outputPrice || 0,
      enabled: m?.enabled !== false,
    })
    setModelDialog(true)
    if (m?.id && m?.provider) {
      void sysdictApi
        .lookupCap(m.provider, m.id)
        .then((res) => {
          if (res.data?.found && res.data.maxOutputTokens > 0) setUpstreamTip(res.data.maxOutputTokens)
        })
        .catch(() => undefined)
    }
  }

  const handleSaveModel = async () => {
    try {
      const values = await modelForm.validateFields()
      if (!values.id || !values.displayName || !values.provider) {
        message.warning(t('models.modelFieldsRequired'))
        return
      }
      setSavingModel(true)
      const payload = {
        id: values.id,
        displayName: values.displayName,
        provider: values.provider,
        groupCode: values.groupCode,
        inputPrice: values.inputPrice,
        outputPrice: values.outputPrice,
        enabled: values.enabled,
      }
      if (editingModelId) {
        await modelApi.update(editingModelId, payload)
      } else {
        await modelApi.create(payload)
      }
      message.success(t('models.modelSaved'))
      setModelDialog(false)
      await loadCatalog()
    } catch (err: any) {
      if (err?.errorFields) return
      message.error(err?.message || t('models.saveFailed'))
    } finally {
      setSavingModel(false)
    }
  }

  return (
    <div className="models-ops" data-testid="models-ops">
      <aside className="ops-sidebar">
        <section className="filter-block">
          <h3>{t('models.groups')}</h3>
          <button
            type="button"
            className={`filter-item ${!filterGroup ? 'active' : ''}`}
            onClick={() => setFilterGroup('')}
          >
            <span>{t('models.allGroups')}</span>
            <span className="count">{groups.length}</span>
          </button>
          {groups.map((g) => (
            <button
              key={g.code}
              type="button"
              className={`filter-item ${filterGroup === g.code ? 'active' : ''}`}
              onClick={() => setFilterGroup(g.code)}
            >
              <span>
                {g.name} <em>x{formatMult(g.priceMultiplier)}</em>
              </span>
              <span className="count">{g.modelCount ?? countByGroup(g.code)}</span>
            </button>
          ))}
        </section>

        <section className="filter-block">
          <h3>{t('models.providers')}</h3>
          <button
            type="button"
            className={`filter-item ${!filterProvider ? 'active' : ''}`}
            onClick={() => setFilterProvider('')}
          >
            <span>{t('models.allProviders')}</span>
            <span className="count">{models.length}</span>
          </button>
          {providerCounts.map((p) => (
            <button
              key={p.code}
              type="button"
              className={`filter-item ${filterProvider === p.code ? 'active' : ''}`}
              onClick={() => setFilterProvider(p.code)}
            >
              <span>{p.name}</span>
              <span className="count">{p.count}</span>
            </button>
          ))}
        </section>

        <section className="filter-block">
          <h3>{t('models.pricingType')}</h3>
          <button
            type="button"
            className={`filter-item ${!filterPricing ? 'active' : ''}`}
            onClick={() => setFilterPricing('')}
          >
            <span>{t('models.all')}</span>
            <span className="count">{models.length}</span>
          </button>
          <button
            type="button"
            className={`filter-item ${filterPricing === 'usage' ? 'active' : ''}`}
            onClick={() => setFilterPricing('usage')}
          >
            <span>{t('models.payAsYouGo')}</span>
            <span className="count">{usageCount}</span>
          </button>
        </section>

        <section className="filter-block">
          <h3>{t('models.endpointType')}</h3>
          <button type="button" className="filter-item active">
            <span>{t('models.chat')}</span>
            <span className="count">{models.length}</span>
          </button>
        </section>
      </aside>

      <main className="ops-main">
        <header className="ops-toolbar">
          <div className="toolbar-left">
            <h1>{t('models.title')}</h1>
            <span className="result-count" data-testid="result-count">
              {filteredModels.length} / {models.length}
            </span>
          </div>
          <div className="toolbar-right">
            <Button size="small" onClick={handleOpenGroupsDrawer} data-testid="manage-groups-btn">
              {t('models.manageGroups')}
            </Button>
            <Button size="small" onClick={() => handleOpenModelDialog()}>
              {t('models.addModel')}
            </Button>
            <Input
              placeholder={t('models.search')}
              allowClear
              prefix={<SearchOutlined />}
              style={{ width: 220 }}
              onChange={(e) => setSearchQuery(e.target.value)}
              data-testid="model-search"
            />
            <Segmented
              value={priceUnit}
              onChange={(v) => setPriceUnit(v as PriceUnit)}
              options={[
                { label: '/1M', value: '1M' },
                { label: '/1K', value: '1K' },
              ]}
            />
            <Select value={sortBy} style={{ width: 130 }} onChange={(v) => setSortBy(v)}>
              <Select.Option value="name">{t('models.sortName')}</Select.Option>
              <Select.Option value="provider">{t('models.sortProvider')}</Select.Option>
              <Select.Option value="price">{t('models.sortPrice')}</Select.Option>
            </Select>
            <Segmented
              value={viewMode}
              onChange={(v) => setViewMode(v as 'grid' | 'list')}
              options={[
                { label: t('models.viewGrid'), value: 'grid' },
                { label: t('models.viewList'), value: 'list' },
              ]}
            />
          </div>
        </header>

        {loading ? (
          <Skeleton active paragraph={{ rows: 6 }} />
        ) : filteredModels.length === 0 ? (
          <Empty description={t('models.noMatch')} />
        ) : (
          <div className={`card-grid ${viewMode}`}>
            {filteredModels.map((model) => (
              <ModelCard key={model.id} model={model} priceUnit={priceUnit} />
            ))}
          </div>
        )}
      </main>

      {/* Manage Groups Drawer */}
      <Drawer
        title={t('models.manageGroupsTitle')}
        open={groupsDrawer}
        onClose={() => setGroupsDrawer(false)}
        width={480}
        data-testid="groups-drawer"
      >
        <div className="group-ops">
          <Form form={groupForm} layout="vertical" className="group-form">
            <Form.Item
              name="code"
              label={t('models.fieldCode')}
              rules={[{ required: true, message: t('models.fieldRequired', { field: t('models.fieldCode') }) }]}
            >
              <Input disabled={!!editingGroupCode} placeholder={t('models.codePlaceholder')} />
            </Form.Item>
            <Form.Item
              name="name"
              label={t('models.fieldName')}
              rules={[{ required: true, message: t('models.fieldRequired', { field: t('models.fieldName') }) }]}
            >
              <Input placeholder={t('models.displayNamePlaceholder')} />
            </Form.Item>
            <Form.Item name="priceMultiplier" label={t('models.priceMultiplier')} initialValue={1}>
              <InputNumber min={0.01} step={0.1} precision={4} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="modelIds" label={t('models.fieldModels')}>
              <Select
                mode="multiple"
                showSearch
                placeholder={t('models.assignModels')}
                style={{ width: '100%' }}
                options={models.map((m) => ({ label: m.id, value: m.id }))}
              />
            </Form.Item>
            <Form.Item name="enabled" label={t('models.fieldEnabled')} valuePropName="checked" initialValue={true}>
              <Switch />
            </Form.Item>
            <Form.Item>
              <Space>
                <Button type="primary" loading={savingGroup} onClick={handleSaveGroup}>
                  {t('models.saveGroup')}
                </Button>
                <Button onClick={resetGroupForm}>{t('models.reset')}</Button>
              </Space>
            </Form.Item>
          </Form>

          <Table
            rowKey="code"
            dataSource={allGroups}
            size="small"
            pagination={false}
            data-testid="groups-table"
            columns={[
              { title: t('models.fieldCode'), dataIndex: 'code', width: 120 },
              { title: t('models.fieldName'), dataIndex: 'name' },
              { title: '×', dataIndex: 'priceMultiplier', width: 70 },
              { title: '#', dataIndex: 'modelCount', width: 50 },
              {
                title: '',
                width: 120,
                render: (_, row) => (
                  <Space size="small">
                    <Button type="link" onClick={() => handleEditGroup(row)}>
                      {t('models.edit')}
                    </Button>
                    <Button type="link" danger onClick={() => handleRemoveGroup(row)}>
                      {t('models.del')}
                    </Button>
                  </Space>
                ),
              },
            ]}
          />
        </div>
      </Drawer>

      {/* Add/Edit Model Modal */}
      <Modal
        title={editingModelId ? t('models.editModel') : t('models.addModel')}
        open={modelDialog}
        onCancel={() => setModelDialog(false)}
        onOk={handleSaveModel}
        confirmLoading={savingModel}
        width={520}
      >
        <Form form={modelForm} layout="vertical">
          <Form.Item name="id" label={t('models.fieldModelId')}
            rules={[{ required: true, message: t('models.fieldRequired', { field: t('models.fieldModelId') }) }]}
          >
            <Input disabled={!!editingModelId} placeholder="gpt-4o" />
          </Form.Item>
          <Form.Item name="displayName" label={t('models.displayName')}
            rules={[{ required: true, message: t('models.fieldRequired', { field: t('models.displayName') }) }]}
          >
            <Input />
          </Form.Item>
          <Form.Item name="provider" label={t('models.fieldProvider')}
            rules={[{ required: true, message: t('models.fieldRequired', { field: t('models.fieldProvider') }) }]}
          >
            <Input placeholder="openai" />
          </Form.Item>
          <Form.Item name="groupCode" label={t('models.fieldGroup')}>
            <Select allowClear style={{ width: '100%' }} options={groups.map((g) => ({ label: g.name, value: g.code }))} />
          </Form.Item>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item name="inputPrice" label={t('models.inputPer1k')} initialValue={0}>
                <InputNumber min={0} step={0.0001} precision={6} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="outputPrice" label={t('models.outputPer1k')} initialValue={0}>
                <InputNumber min={0} step={0.0001} precision={6} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="enabled" label={t('models.fieldEnabled')} valuePropName="checked" initialValue={true}>
            <Switch />
          </Form.Item>
          {upstreamTip != null && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 8 }}
              message={t('providers.upstreamSuggestedMaxOut', { n: upstreamTip, defaultValue: `Upstream suggested MaxOut: ${upstreamTip}` })}
              data-testid="model-upstream-maxout"
            />
          )}
        </Form>
      </Modal>
    </div>
  )
}
