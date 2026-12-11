import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Space, Switch, Table, Tag, Typography, message } from 'antd'
import { PlusOutlined, EditOutlined, DeleteOutlined, CopyOutlined } from '@ant-design/icons'
import { deliveryApi } from '@/api/delivery'
import type { PlatformConfig, CreatePlatformConfigRequest } from '@/types/delivery'
import { useI18n } from '@/i18n/useI18n'

const { TextArea } = Input

export default function PlatformsPage() {
  const { t } = useI18n(['platforms', 'common'])
  const [rows, setRows] = useState<PlatformConfig[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [open, setOpen] = useState(false)
  const [isEditing, setIsEditing] = useState(false)
  const [editingId, setEditingId] = useState<number | null>(null)
  const [form] = Form.useForm<CreatePlatformConfigRequest>()

  const load = async () => {
    setLoading(true)
    try {
      const res = await deliveryApi.listPlatforms()
      setRows(res.data || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const handleAdd = () => {
    setIsEditing(false)
    setEditingId(null)
    form.resetFields()
    form.setFieldsValue({
      platform: '',
      name: '',
      appKey: '',
      appSecret: '',
      webhookSecret: '',
      deliveryTemplate: '',
      autoCreateUser: true,
      autoDelivery: true,
      enabled: true,
    })
    setOpen(true)
  }

  const handleEdit = (row: PlatformConfig) => {
    setIsEditing(true)
    setEditingId(row.id)
    form.setFieldsValue({
      platform: row.platform,
      name: row.name,
      appKey: '',
      appSecret: '',
      webhookSecret: '',
      deliveryTemplate: row.deliveryTemplate || '',
      autoCreateUser: row.autoCreateUser,
      autoDelivery: row.autoDelivery,
      enabled: row.enabled,
    })
    setOpen(true)
  }

  const handleSave = async () => {
    try {
      const values = await form.validateFields()
      setSaving(true)
      if (isEditing && editingId) {
        await deliveryApi.updatePlatform(editingId, values)
        message.success(t('platforms.updated'))
      } else {
        await deliveryApi.createPlatform(values)
        message.success(t('platforms.created'))
      }
      setOpen(false)
      load()
    } catch (error: any) {
      message.error(error.message || t('platforms.saveFail'))
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = (row: PlatformConfig) => {
    Modal.confirm({
      title: t('platforms.deleteConfirm'),
      content: t('platforms.deleteContent'),
      okText: t('platforms.delete'),
      okType: 'danger',
      cancelText: t('platforms.cancel'),
      onOk: async () => {
        try {
          await deliveryApi.deletePlatform(row.id)
          message.success(t('platforms.deleted'))
          load()
        } catch (error: any) {
          message.error(error.message || t('platforms.saveFail'))
        }
      },
    })
  }

  const handleToggleEnabled = async (row: PlatformConfig, enabled: boolean) => {
    try {
      await deliveryApi.updatePlatform(row.id, {
        platform: row.platform,
        name: row.name,
        enabled,
      })
      message.success(
        t('platforms.toggled', { state: enabled ? t('platforms.stateOn') : t('platforms.stateOff') }),
      )
      load()
    } catch (error: any) {
      message.error(error.message || t('platforms.saveFail'))
    }
  }

  const copyWebhookUrl = (url: string) => {
    navigator.clipboard.writeText(url)
    message.success(t('platforms.copied'))
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>{t('platforms.title')}</h1>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={handleAdd}>
          {t('platforms.add')}
        </Button>
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1200 }}
        locale={{ emptyText: t('common.noData') }}
        columns={[
          { title: t('platforms.colCode'), dataIndex: 'platform', width: 120 },
          { title: t('platforms.colName'), dataIndex: 'name', width: 150 },
          {
            title: t('platforms.colWebhook'),
            dataIndex: 'webhookUrl',
            ellipsis: true,
            render: (url: string) => (
              <Space>
                <Typography.Text code ellipsis style={{ maxWidth: 300 }}>
                  {url}
                </Typography.Text>
                <Button
                  type="link"
                  size="small"
                  icon={<CopyOutlined />}
                  onClick={() => copyWebhookUrl(url)}
                />
              </Space>
            ),
          },
          {
            title: t('platforms.colAutoUser'),
            dataIndex: 'autoCreateUser',
            width: 130,
            align: 'center',
            render: (v: boolean) => (
              <Tag color={v ? 'success' : 'default'}>{v ? t('platforms.stateOn') : t('platforms.stateOff')}</Tag>
            ),
          },
          {
            title: t('platforms.colAutoDelivery'),
            dataIndex: 'autoDelivery',
            width: 120,
            align: 'center',
            render: (v: boolean) => (
              <Tag color={v ? 'success' : 'default'}>{v ? t('platforms.stateOn') : t('platforms.stateOff')}</Tag>
            ),
          },
          {
            title: t('platforms.colStatus'),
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
            title: t('platforms.colActions'),
            width: 150,
            fixed: 'right',
            render: (_, row) => (
              <Space>
                <Button
                  type="link"
                  size="small"
                  icon={<EditOutlined />}
                  onClick={() => handleEdit(row)}
                  title={t('platforms.edit')}
                />
                <Button
                  type="link"
                  size="small"
                  danger
                  icon={<DeleteOutlined />}
                  onClick={() => handleDelete(row)}
                  title={t('platforms.delete')}
                />
              </Space>
            ),
          },
        ]}
      />

      <Modal
        title={isEditing ? t('platforms.edit') : t('platforms.add')}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={handleSave}
        confirmLoading={saving}
        width={600}
        okText={t('platforms.confirm')}
        cancelText={t('platforms.cancel')}
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="platform"
            label={t('platforms.colCode')}
            rules={[
              { required: true },
              { max: 30 },
            ]}
          >
            <Input placeholder={t('platforms.codePh')} disabled={isEditing} />
          </Form.Item>
          <Form.Item
            name="name"
            label={t('platforms.colName')}
            rules={[
              { required: true },
              { max: 50 },
            ]}
          >
            <Input placeholder={t('platforms.namePh')} />
          </Form.Item>
          <Form.Item name="appKey" label="App Key">
            <Input />
          </Form.Item>
          <Form.Item name="appSecret" label="App Secret">
            <Input.Password />
          </Form.Item>
          <Form.Item name="webhookSecret" label="Webhook Secret">
            <Input.Password />
          </Form.Item>
          <Form.Item name="deliveryTemplate" label="Delivery template">
            <TextArea rows={6} />
          </Form.Item>
          <Form.Item name="autoCreateUser" label={t('platforms.colAutoUser')} valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="autoDelivery" label={t('platforms.colAutoDelivery')} valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="enabled" label={t('platforms.stateOn')} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
