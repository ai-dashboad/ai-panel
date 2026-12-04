import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Space, Switch, Table, Tag, Typography, message } from 'antd'
import { PlusOutlined, EditOutlined, DeleteOutlined, CopyOutlined } from '@ant-design/icons'
import { deliveryApi } from '@/api/delivery'
import type { PlatformConfig, CreatePlatformConfigRequest } from '@/types/delivery'

const { TextArea } = Input

export default function PlatformsPage() {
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
        message.success('平台配置已更新')
      } else {
        await deliveryApi.createPlatform(values)
        message.success('平台配置已创建')
      }
      setOpen(false)
      load()
    } catch (error: any) {
      message.error(error.message || '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = (row: PlatformConfig) => {
    Modal.confirm({
      title: '确认删除',
      content: `确定要删除平台"${row.name}"吗？`,
      okText: '删除',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        try {
          await deliveryApi.deletePlatform(row.id)
          message.success('平台已删除')
          load()
        } catch (error: any) {
          message.error(error.message || '删除失败')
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
      message.success(`平台已${enabled ? '启用' : '禁用'}`)
      load()
    } catch (error: any) {
      message.error(error.message || '更新失败')
    }
  }

  const copyWebhookUrl = (url: string) => {
    navigator.clipboard.writeText(url)
    message.success('Webhook URL 已复制')
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>平台配置</h1>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={handleAdd}>
          添加平台
        </Button>
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1200 }}
        columns={[
          { title: '平台代码', dataIndex: 'platform', width: 120 },
          { title: '名称', dataIndex: 'name', width: 150 },
          {
            title: 'Webhook URL',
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
            title: '自动创建用户',
            dataIndex: 'autoCreateUser',
            width: 130,
            align: 'center',
            render: (v: boolean) => <Tag color={v ? 'success' : 'default'}>{v ? '是' : '否'}</Tag>,
          },
          {
            title: '自动交付',
            dataIndex: 'autoDelivery',
            width: 120,
            align: 'center',
            render: (v: boolean) => <Tag color={v ? 'success' : 'default'}>{v ? '是' : '否'}</Tag>,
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
        title={isEditing ? '编辑平台' : '添加平台'}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={handleSave}
        confirmLoading={saving}
        width={600}
        okText={isEditing ? '更新' : '创建'}
        cancelText="取消"
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="platform"
            label="平台代码"
            rules={[
              { required: true, message: '请输入平台代码' },
              { max: 30, message: '最多 30 个字符' },
            ]}
          >
            <Input placeholder="例如：taobao" disabled={isEditing} />
          </Form.Item>
          <Form.Item
            name="name"
            label="平台名称"
            rules={[
              { required: true, message: '请输入平台名称' },
              { max: 50, message: '最多 50 个字符' },
            ]}
          >
            <Input placeholder="显示名称" />
          </Form.Item>
          <Form.Item name="appKey" label="App Key">
            <Input placeholder="平台应用 Key（可选）" />
          </Form.Item>
          <Form.Item name="appSecret" label="App Secret">
            <Input.Password placeholder="平台应用 Secret（可选）" />
          </Form.Item>
          <Form.Item name="webhookSecret" label="Webhook Secret">
            <Input.Password placeholder="用于签名验证" />
          </Form.Item>
          <Form.Item name="deliveryTemplate" label="交付模板">
            <TextArea
              rows={6}
              placeholder="使用 ${apiKey}, ${productName}, ${expiresAt} 等变量"
            />
          </Form.Item>
          <Form.Item name="autoCreateUser" label="自动创建用户" valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="autoDelivery" label="自动交付" valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
