import { useEffect, useState } from 'react'
import {
  Button,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  message,
} from 'antd'
import { sysdictApi, type DictItem, type DictType, type UpstreamCap } from '@/api/sysdict'
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'

export default function DictPage() {
  const { t } = useI18n(['dict'])
  const [types, setTypes] = useState<DictType[]>([])
  const [items, setItems] = useState<DictItem[]>([])
  const [typeFilter, setTypeFilter] = useState<string>()
  const [caps, setCaps] = useState<UpstreamCap[]>([])
  const [capTotal, setCapTotal] = useState(0)
  const [capPage, setCapPage] = useState(1)
  const [capQ, setCapQ] = useState({ provider: '', model: '' })
  const [loading, setLoading] = useState(false)
  const [itemForm] = Form.useForm()
  const [capForm] = Form.useForm()
  const [editingItem, setEditingItem] = useState<DictItem | null>(null)
  const [itemModalOpen, setItemModalOpen] = useState(false)
  const [editingCap, setEditingCap] = useState<UpstreamCap | null>(null)

  const loadTypes = async () => {
    const res = await sysdictApi.listTypes()
    setTypes(res.data || [])
  }
  const loadItems = async (tc?: string) => {
    const res = await sysdictApi.listItems(tc)
    setItems(res.data || [])
  }
  const loadCaps = async (page = 1) => {
    setLoading(true)
    try {
      const res = await sysdictApi.listCaps({
        provider: capQ.provider || undefined,
        model: capQ.model || undefined,
        page,
        pageSize: 50,
      })
      setCaps(res.data?.items || [])
      setCapTotal(res.data?.total || 0)
      setCapPage(page)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadTypes()
    loadItems()
    loadCaps(1)
  }, [])

  const saveItem = async () => {
    const v = await itemForm.validateFields()
    if (editingItem) {
      await sysdictApi.updateItem(editingItem.id, v)
    } else {
      await sysdictApi.createItem(v)
    }
    message.success(t('dict.saved'))
    setEditingItem(null)
    setItemModalOpen(false)
    itemForm.resetFields()
    loadItems(typeFilter)
  }

  const saveCap = async () => {
    if (!editingCap) return
    const v = await capForm.validateFields()
    const features = String(v.features || '')
      .split(',')
      .map((s: string) => s.trim())
      .filter(Boolean)
    const allowedParams = String(v.allowedParams || '')
      .split(',')
      .map((s: string) => s.trim())
      .filter(Boolean)
    await sysdictApi.updateCap(editingCap.id, {
      maxInputTokens: v.maxInputTokens,
      maxOutputTokens: v.maxOutputTokens,
      mode: v.mode,
      enabled: v.enabled,
      features,
      allowedParams,
      source: 'custom',
    })
    message.success(t('dict.saved'))
    setEditingCap(null)
    loadCaps(capPage)
  }

  return (
    <div className="resource-page">
      <div className="resource-page__header">
        <h1>{t('dict.title')}</h1>
        <p className="resource-page__desc">{t('dict.subtitle')}</p>
      </div>
      <Tabs
        items={[
          {
            key: 'items',
            label: t('dict.tabItems'),
            children: (
              <>
                <Space style={{ marginBottom: 16 }} wrap>
                  <Select
                    allowClear
                    placeholder={t('dict.filterType')}
                    style={{ minWidth: 220 }}
                    value={typeFilter}
                    onChange={(v) => {
                      setTypeFilter(v)
                      loadItems(v)
                    }}
                    options={types.map((x) => ({ value: x.typeCode, label: `${x.typeCode} — ${x.name}` }))}
                  />
                  <Button
                    type="primary"
                    onClick={() => {
                      setEditingItem(null)
                      itemForm.resetFields()
                      itemForm.setFieldsValue({ enabled: true, sort: 0, typeCode: typeFilter })
                      setItemModalOpen(true)
                    }}
                  >
                    {t('dict.addItem')}
                  </Button>
                </Space>
                <Table
                  rowKey="id"
                  size="small"
                  dataSource={items}
                  columns={[
                    { title: t('dict.colType'), dataIndex: 'typeCode', width: 140 },
                    { title: t('dict.colCode'), dataIndex: 'itemCode', width: 160 },
                    { title: t('dict.colLabel'), dataIndex: 'label', width: 160 },
                    {
                      title: t('dict.colValue'),
                      dataIndex: 'value',
                      ellipsis: true,
                      render: (v: string) => <code>{v}</code>,
                    },
                    {
                      title: t('dict.colEnabled'),
                      dataIndex: 'enabled',
                      width: 90,
                      render: (v: boolean) => (v ? <Tag color="green">on</Tag> : <Tag>off</Tag>),
                    },
                    {
                      title: t('dict.actions'),
                      width: 140,
                      render: (_, row) => (
                        <Space>
                          <Button
                            size="small"
                            onClick={() => {
                              setEditingItem(row)
                              itemForm.setFieldsValue(row)
                              setItemModalOpen(true)
                            }}
                          >
                            {t('dict.edit')}
                          </Button>
                          <Button
                            size="small"
                            danger
                            onClick={async () => {
                              await sysdictApi.deleteItem(row.id)
                              loadItems(typeFilter)
                            }}
                          >
                            {t('dict.delete')}
                          </Button>
                        </Space>
                      ),
                    },
                  ]}
                />
              </>
            ),
          },
          {
            key: 'caps',
            label: t('dict.tabCaps'),
            children: (
              <>
                <Space style={{ marginBottom: 16 }} wrap>
                  <Input
                    placeholder={t('dict.filterProvider')}
                    value={capQ.provider}
                    onChange={(e) => setCapQ((q) => ({ ...q, provider: e.target.value }))}
                    style={{ width: 160 }}
                  />
                  <Input
                    placeholder={t('dict.filterModel')}
                    value={capQ.model}
                    onChange={(e) => setCapQ((q) => ({ ...q, model: e.target.value }))}
                    style={{ width: 200 }}
                  />
                  <Button onClick={() => loadCaps(1)}>{t('dict.search')}</Button>
                  <Button
                    onClick={async () => {
                      setLoading(true)
                      try {
                        const res = await sysdictApi.resyncCaps()
                        message.success(t('dict.resyncDone', { count: res.data?.count ?? 0 }))
                        loadCaps(1)
                      } finally {
                        setLoading(false)
                      }
                    }}
                  >
                    {t('dict.resync')}
                  </Button>
                </Space>
                <Table
                  rowKey="id"
                  size="small"
                  loading={loading}
                  dataSource={caps}
                  pagination={{
                    current: capPage,
                    total: capTotal,
                    pageSize: 50,
                    onChange: (p) => loadCaps(p),
                  }}
                  columns={[
                    { title: t('dict.colProvider'), dataIndex: 'providerCode', width: 140 },
                    { title: t('dict.colModel'), dataIndex: 'modelId', ellipsis: true },
                    { title: 'MaxIn', dataIndex: 'maxInputTokens', width: 90 },
                    { title: 'MaxOut', dataIndex: 'maxOutputTokens', width: 90 },
                    {
                      title: t('dict.colSource'),
                      dataIndex: 'source',
                      width: 90,
                      render: (v: string) => <Tag>{v}</Tag>,
                    },
                    {
                      title: t('dict.actions'),
                      width: 100,
                      render: (_, row) => (
                        <Button
                          size="small"
                          onClick={() => {
                            setEditingCap(row)
                            capForm.setFieldsValue({
                              ...row,
                              features: (row.features || []).join(','),
                              allowedParams: (row.allowedParams || []).join(','),
                            })
                          }}
                        >
                          {t('dict.edit')}
                        </Button>
                      ),
                    },
                  ]}
                />
              </>
            ),
          },
        ]}
      />

      <Modal
        open={itemModalOpen}
        title={editingItem ? t('dict.editItem') : t('dict.addItem')}
        onCancel={() => {
          setEditingItem(null)
          setItemModalOpen(false)
          itemForm.resetFields()
        }}
        onOk={saveItem}
        destroyOnClose
      >
        <Form form={itemForm} layout="vertical">
          <Form.Item name="typeCode" label={t('dict.colType')} rules={[{ required: true }]}>
            <Select
              disabled={!!editingItem}
              options={types.map((x) => ({ value: x.typeCode, label: x.typeCode }))}
            />
          </Form.Item>
          <Form.Item name="itemCode" label={t('dict.colCode')} rules={[{ required: true }]}>
            <Input disabled={!!editingItem} />
          </Form.Item>
          <Form.Item name="label" label={t('dict.colLabel')} rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="value" label={t('dict.colValue')}>
            <Input.TextArea rows={3} />
          </Form.Item>
          <Form.Item name="sort" label={t('dict.colSort')}>
            <InputNumber style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="enabled" label={t('dict.colEnabled')} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        open={!!editingCap}
        title={t('dict.editCap')}
        onCancel={() => setEditingCap(null)}
        onOk={saveCap}
        destroyOnClose
        width={640}
      >
        <Form form={capForm} layout="vertical">
          <Form.Item name="maxInputTokens" label="Max input tokens">
            <InputNumber style={{ width: '100%' }} min={0} />
          </Form.Item>
          <Form.Item name="maxOutputTokens" label="Max output tokens">
            <InputNumber style={{ width: '100%' }} min={0} />
          </Form.Item>
          <Form.Item name="mode" label="Mode">
            <Input />
          </Form.Item>
          <Form.Item name="features" label={t('dict.featuresHint')}>
            <Input placeholder="vision,function_calling,json_mode" />
          </Form.Item>
          <Form.Item name="allowedParams" label={t('dict.paramsHint')}>
            <Input.TextArea rows={2} placeholder="temperature,top_p,..." />
          </Form.Item>
          <Form.Item name="enabled" label={t('dict.colEnabled')} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
