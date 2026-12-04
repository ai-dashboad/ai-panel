import { useEffect, useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Radio, Select, Space, Switch, Table, Tag, message } from 'antd'
import { PlusOutlined, EditOutlined, DeleteOutlined } from '@ant-design/icons'
import { deliveryApi } from '@/api/delivery'
import type { ProductSku, CreateProductSkuRequest, PlatformConfig } from '@/types/delivery'

const { TextArea } = Input

export default function SkusPage() {
  const [rows, setRows] = useState<ProductSku[]>([])
  const [platforms, setPlatforms] = useState<PlatformConfig[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [open, setOpen] = useState(false)
  const [isEditing, setIsEditing] = useState(false)
  const [editingId, setEditingId] = useState<number | null>(null)
  const [filterPlatform, setFilterPlatform] = useState<string | undefined>(undefined)
  const [form] = Form.useForm<CreateProductSkuRequest>()
  const [quotaType, setQuotaType] = useState<'tokens' | 'requests'>('tokens')

  const load = async (platform?: string) => {
    setLoading(true)
    try {
      const res = await deliveryApi.listSkus(platform)
      setRows(res.data || [])
    } finally {
      setLoading(false)
    }
  }

  const loadPlatforms = async () => {
    try {
      const res = await deliveryApi.listPlatforms()
      setPlatforms(res.data || [])
    } catch (error) {
      console.error('Failed to load platforms:', error)
    }
  }

  useEffect(() => {
    loadPlatforms()
    load()
  }, [])

  const handleFilterChange = (value: string | undefined) => {
    setFilterPlatform(value)
    load(value)
  }

  const handleAdd = () => {
    setIsEditing(false)
    setEditingId(null)
    setQuotaType('tokens')
    form.resetFields()
    form.setFieldsValue({
      platform: undefined,
      sku: '',
      name: '',
      description: '',
      quotaType: 'tokens',
      quotaTokens: 1000000,
      quotaRequests: undefined,
      validityDays: 30,
      allowedModels: '',
      rateLimit: undefined,
      enabled: true,
    })
    setOpen(true)
  }

  const handleEdit = (row: ProductSku) => {
    setIsEditing(true)
    setEditingId(row.id)
    setQuotaType(row.quotaType === 'requests' ? 'requests' : 'tokens')
    form.setFieldsValue({
      platform: row.platform || undefined,
      sku: row.sku,
      name: row.name,
      description: row.description || '',
      quotaType: row.quotaType,
      quotaTokens: row.quotaTokens ?? undefined,
      quotaRequests: row.quotaRequests ?? undefined,
      validityDays: row.validityDays,
      allowedModels: row.allowedModels || '',
      rateLimit: row.rateLimit ?? undefined,
      enabled: row.enabled,
    })
    setOpen(true)
  }

  const handleSave = async () => {
    try {
      const values = await form.validateFields()
      setSaving(true)
      if (isEditing && editingId) {
        await deliveryApi.updateSku(editingId, values)
        message.success('SKU 已更新')
      } else {
        await deliveryApi.createSku(values)
        message.success('SKU 已创建')
      }
      setOpen(false)
      load(filterPlatform)
    } catch (error: any) {
      message.error(error.message || '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = (row: ProductSku) => {
    Modal.confirm({
      title: '确认删除',
      content: `确定要删除 SKU "${row.name}"吗？`,
      okText: '删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          await deliveryApi.deleteSku(row.id)
          message.success('SKU 已删除')
          load(filterPlatform)
        } catch (error: any) {
          message.error(error.message || '删除失败')
        }
      },
    })
  }

  const handleToggleEnabled = async (row: ProductSku, enabled: boolean) => {
    try {
      await deliveryApi.updateSku(row.id, {
        sku: row.sku,
        name: row.name,
        enabled,
      })
      message.success(`SKU 已${enabled ? '启用' : '禁用'}`)
      load(filterPlatform)
    } catch (error: any) {
      message.error(error.message || '更新失败')
    }
  }

  const formatNumber = (num: number | null): string => {
    if (num === null) return '-'
    if (num >= 1000000) return `${(num / 1000000).toFixed(1)}M`
    if (num >= 1000) return `${(num / 1000).toFixed(1)}K`
    return String(num)
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>产品 SKU</h1>
        </div>
        <Space>
          <Select
            placeholder="筛选平台"
            allowClear
            style={{ width: 150 }}
            value={filterPlatform}
            onChange={handleFilterChange}
          >
            {platforms.map((p) => (
              <Select.Option key={p.platform} value={p.platform}>
                {p.name}
              </Select.Option>
            ))}
          </Select>
          <Button type="primary" icon={<PlusOutlined />} onClick={handleAdd}>
            添加 SKU
          </Button>
        </Space>
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1200 }}
        columns={[
          { title: 'SKU 代码', dataIndex: 'sku', width: 150 },
          { title: '名称', dataIndex: 'name', width: 180 },
          {
            title: '平台',
            dataIndex: 'platform',
            width: 100,
            render: (platform: string | null) =>
              platform ? <Tag>{platform}</Tag> : <Tag color="default">全部</Tag>,
          },
          {
            title: '配额',
            width: 150,
            render: (_, row) => {
              if (row.quotaType === 'tokens') {
                return `${formatNumber(row.quotaTokens)} tokens`
              }
              return `${formatNumber(row.quotaRequests)} 请求`
            },
          },
          {
            title: '有效期',
            dataIndex: 'validityDays',
            width: 100,
            render: (days: number) => `${days} 天`,
          },
          {
            title: '限流',
            dataIndex: 'rateLimit',
            width: 120,
            render: (limit: number | null) => (limit ? `${limit}/分钟` : '默认'),
          },
          {
            title: '状态',
            dataIndex: 'enabled',
            width: 100,
            align: 'center',
            render: (enabled: boolean, row) => (
              <Switch
                checked={enabled}
                onChange={(checked) => handleToggleEnabled(row, checked)}
              />
            ),
          },
          {
            title: '操作',
            width: 150,
            fixed: 'right',
            render: (_, row) => (
              <Space>
                <Button
                  type="link"
                  size="small"
                  icon={<EditOutlined />}
                  onClick={() => handleEdit(row)}
                />
                <Button
                  type="link"
                  size="small"
                  danger
                  icon={<DeleteOutlined />}
                  onClick={() => handleDelete(row)}
                />
              </Space>
            ),
          },
        ]}
      />

      <Modal
        title={isEditing ? '编辑 SKU' : '添加 SKU'}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={handleSave}
        confirmLoading={saving}
        width={600}
        okText={isEditing ? '更新' : '创建'}
        cancelText="取消"
      >
        <Form
          form={form}
          layout="vertical"
          onValuesChange={(changedValues) => {
            if (changedValues.quotaType === 'tokens' || changedValues.quotaType === 'requests') {
              setQuotaType(changedValues.quotaType)
            }
          }}
        >
          <Form.Item
            name="sku"
            label="SKU 代码"
            rules={[
              { required: true, message: '请输入 SKU 代码' },
              { max: 100, message: '最多 100 个字符' },
            ]}
          >
            <Input placeholder="例如：API-PRO-30D" disabled={isEditing} />
          </Form.Item>
          <Form.Item
            name="name"
            label="产品名称"
            rules={[
              { required: true, message: '请输入产品名称' },
              { max: 100, message: '最多 100 个字符' },
            ]}
          >
            <Input placeholder="产品名称" />
          </Form.Item>
          <Form.Item name="platform" label="平台">
            <Select placeholder="全部平台" allowClear>
              {platforms.map((p) => (
                <Select.Option key={p.platform} value={p.platform}>
                  {p.name}
                </Select.Option>
              ))}
            </Select>
          </Form.Item>
          <Form.Item name="description" label="描述">
            <TextArea rows={2} />
          </Form.Item>
          <Form.Item name="quotaType" label="配额类型">
            <Radio.Group>
              <Radio value="tokens">Tokens</Radio>
              <Radio value="requests">请求数</Radio>
            </Radio.Group>
          </Form.Item>
          {quotaType === 'tokens' ? (
            <Form.Item name="quotaTokens" label="Token 配额">
              <InputNumber style={{ width: '100%' }} min={0} step={100000} />
            </Form.Item>
          ) : (
            <Form.Item name="quotaRequests" label="请求配额">
              <InputNumber style={{ width: '100%' }} min={0} step={1000} />
            </Form.Item>
          )}
          <Form.Item name="validityDays" label="有效天数">
            <InputNumber style={{ width: '100%' }} min={1} max={365} />
          </Form.Item>
          <Form.Item name="allowedModels" label="允许的模型">
            <Input placeholder="逗号分隔，留空表示全部" />
          </Form.Item>
          <Form.Item name="rateLimit" label="限流（请求/分钟）">
            <InputNumber style={{ width: '100%' }} min={0} max={10000} />
          </Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
