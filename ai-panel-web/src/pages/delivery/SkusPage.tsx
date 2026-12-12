import { useEffect, useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Radio, Select, Space, Switch, Table, Tag, message } from 'antd'
import { PlusOutlined, EditOutlined, DeleteOutlined } from '@ant-design/icons'
import { deliveryApi } from '@/api/delivery'
import type { ProductSku, CreateProductSkuRequest, PlatformConfig } from '@/types/delivery'
import { useI18n } from '@/i18n/useI18n'

const { TextArea } = Input

export default function SkusPage() {
  const { t } = useI18n(['skus', 'common'])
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
        message.success(t('skus.updated'))
      } else {
        await deliveryApi.createSku(values)
        message.success(t('skus.created'))
      }
      setOpen(false)
      load(filterPlatform)
    } catch (error: any) {
      message.error(error.message || t('skus.saveFail'))
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = (row: ProductSku) => {
    Modal.confirm({
      title: t('skus.deleteConfirm'),
      content: t('skus.deleteContent'),
      okText: t('skus.delete'),
      okType: 'danger',
      cancelText: t('skus.cancel'),
      onOk: async () => {
        try {
          await deliveryApi.deleteSku(row.id)
          message.success(t('skus.deleted'))
          load(filterPlatform)
        } catch (error: any) {
          message.error(error.message || t('skus.saveFail'))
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
      message.success(
        t('skus.toggled', { state: enabled ? t('skus.stateOn') : t('skus.stateOff') }),
      )
      load(filterPlatform)
    } catch (error: any) {
      message.error(error.message || t('skus.saveFail'))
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
          <h1 style={{ margin: 0, fontSize: 24 }}>{t('skus.title')}</h1>
        </div>
        <Space>
          <Select
            placeholder={t('skus.filterPlatform')}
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
            {t('skus.add')}
          </Button>
        </Space>
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1200 }}
        locale={{ emptyText: t('common.noData') }}
        columns={[
          { title: t('skus.colSku'), dataIndex: 'sku', width: 150 },
          { title: t('skus.colName'), dataIndex: 'name', width: 180 },
          {
            title: t('skus.colPlatform'),
            dataIndex: 'platform',
            width: 100,
            render: (platform: string | null) =>
              platform ? <Tag>{platform}</Tag> : <Tag color="default">—</Tag>,
          },
          {
            title: t('skus.colPrice'),
            width: 150,
            render: (_, row) => {
              if (row.quotaType === 'tokens') {
                return t('skus.quotaTokensValue', { value: formatNumber(row.quotaTokens) })
              }
              return t('skus.quotaRequestsValue', { value: formatNumber(row.quotaRequests) })
            },
          },
          {
            title: t('skus.colDays'),
            dataIndex: 'validityDays',
            width: 100,
            render: (days: number) => `${days}`,
          },
          {
            title: t('skus.colRate'),
            dataIndex: 'rateLimit',
            width: 120,
            render: (limit: number | null) => (limit ? t('skus.ratePerMin', { value: limit }) : '—'),
          },
          {
            title: t('skus.colStatus'),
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
            title: t('skus.colActions'),
            width: 150,
            fixed: 'right',
            render: (_, row) => (
              <Space>
                <Button
                  type="link"
                  size="small"
                  icon={<EditOutlined />}
                  onClick={() => handleEdit(row)}
                  title={t('skus.edit')}
                />
                <Button
                  type="link"
                  size="small"
                  danger
                  icon={<DeleteOutlined />}
                  onClick={() => handleDelete(row)}
                  title={t('skus.delete')}
                />
              </Space>
            ),
          },
        ]}
      />

      <Modal
        title={isEditing ? t('skus.edit') : t('skus.add')}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={handleSave}
        confirmLoading={saving}
        width={600}
        okText={t('skus.confirm')}
        cancelText={t('skus.cancel')}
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
            label={t('skus.colSku')}
            rules={[
              { required: true, message: t('skus.fieldRequired', { field: t('skus.colSku') }) },
              { max: 100, message: t('skus.maxLength', { max: 100 }) },
            ]}
          >
            <Input placeholder="API-PRO-30D" disabled={isEditing} />
          </Form.Item>
          <Form.Item
            name="name"
            label={t('skus.colName')}
            rules={[
              { required: true, message: t('skus.fieldRequired', { field: t('skus.colName') }) },
              { max: 100, message: t('skus.maxLength', { max: 100 }) },
            ]}
          >
            <Input />
          </Form.Item>
          <Form.Item name="platform" label={t('skus.colPlatform')}>
            <Select placeholder={t('skus.filterPlatform')} allowClear>
              {platforms.map((p) => (
                <Select.Option key={p.platform} value={p.platform}>
                  {p.name}
                </Select.Option>
              ))}
            </Select>
          </Form.Item>
          <Form.Item name="description" label={t('skus.description')}>
            <TextArea rows={2} />
          </Form.Item>
          <Form.Item name="quotaType" label={t('skus.quota')}>
            <Radio.Group>
              <Radio value="tokens">{t('skus.tokens')}</Radio>
              <Radio value="requests">{t('skus.requests')}</Radio>
            </Radio.Group>
          </Form.Item>
          {quotaType === 'tokens' ? (
            <Form.Item name="quotaTokens" label={t('skus.tokenQuota')}>
              <InputNumber style={{ width: '100%' }} min={0} step={100000} />
            </Form.Item>
          ) : (
            <Form.Item name="quotaRequests" label={t('skus.requestQuota')}>
              <InputNumber style={{ width: '100%' }} min={0} step={1000} />
            </Form.Item>
          )}
          <Form.Item name="validityDays" label={t('skus.validityDays')}>
            <InputNumber style={{ width: '100%' }} min={1} max={365} />
          </Form.Item>
          <Form.Item name="allowedModels" label={t('skus.allowedModels')}>
            <Input />
          </Form.Item>
          <Form.Item name="rateLimit" label={t('skus.rateLimitPerMin')}>
            <InputNumber style={{ width: '100%' }} min={0} max={10000} />
          </Form.Item>
          <Form.Item name="enabled" label={t('skus.enabled')} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
