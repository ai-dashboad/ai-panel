import { useEffect, useState } from 'react'
import { Button, Empty, Form, Input, Modal, Select, Spin, Switch, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { mcpApi, type MCPServer } from '@/api/mcp'
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'

export default function McpPage() {
  const { t } = useI18n(['mcp', 'common'])
  const [items, setItems] = useState<MCPServer[]>([])
  const [loading, setLoading] = useState(false)
  const [dialogVisible, setDialogVisible] = useState(false)
  const [saving, setSaving] = useState(false)
  const [editing, setEditing] = useState<MCPServer | null>(null)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await mcpApi.list()
      setItems(res.data || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const formatArgs = (args: unknown) => {
    if (Array.isArray(args)) return args.join(' ')
    return ''
  }

  const openCreate = () => {
    setEditing(null)
    form.setFieldsValue({
      name: '',
      transport: 'stdio',
      command: '',
      argsText: '[]',
      url: '',
      description: '',
    })
    setDialogVisible(true)
  }

  const openEdit = (item: MCPServer) => {
    setEditing(item)
    form.setFieldsValue({
      name: item.name,
      transport: item.transport || 'stdio',
      command: item.command || '',
      argsText: JSON.stringify(item.args ?? [], null, 0),
      url: item.url || '',
      description: item.description || '',
    })
    setDialogVisible(true)
  }

  const save = async () => {
    try {
      const values = await form.validateFields()
      if (!values.name.trim()) {
        message.warning(t('mcp.nameRequired'))
        return
      }
      let args: unknown = []
      try {
        args = JSON.parse(values.argsText || '[]')
      } catch {
        message.error(t('mcp.argsJson'))
        return
      }
      const payload = {
        name: values.name.trim(),
        transport: values.transport,
        command: values.command,
        args,
        url: values.url,
        description: values.description,
      }
      setSaving(true)
      if (editing) {
        await mcpApi.update(editing.id, payload)
      } else {
        await mcpApi.create(payload)
      }
      setDialogVisible(false)
      await load()
    } finally {
      setSaving(false)
    }
  }

  const toggle = async (item: MCPServer) => {
    await mcpApi.toggle(item.id)
    await load()
  }

  const remove = async (item: MCPServer) => {
    Modal.confirm({
      title: t('mcp.confirm'),
      content: t('mcp.deleteContent', { name: item.name }),
      okText: t('mcp.delete'),
      okButtonProps: { danger: true },
      cancelText: t('mcp.cancel'),
      onOk: async () => {
        await mcpApi.remove(item.id)
        await load()
      },
    })
  }

  return (
    <div className="resource-page">
      <div className="page-header">
        <div>
          <h1>{t('mcp.title')}</h1>
          <p className="subtitle">{t('mcp.subtitle')}</p>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
          {t('mcp.add')}
        </Button>
      </div>

      <Spin spinning={loading}>
        <div className="card-grid">
          {items.map((item) => (
            <div key={item.id} className={`resource-card ${!item.enabled ? 'off' : ''}`}>
              <div className="card-top">
                <div className="card-meta">
                  <h3 title={item.name}>{item.name}</h3>
                  <Tag>{item.transport}</Tag>
                </div>
                <Switch checked={item.enabled} onChange={() => toggle(item)} />
              </div>
              <p className="desc">{item.description || t('mcp.noDesc')}</p>
              {item.transport === 'stdio' ? (
                <code className="mono">
                  {item.command} {formatArgs(item.args)}
                </code>
              ) : (
                <code className="mono">{item.url}</code>
              )}
              <div className="card-actions">
                <Button size="small" onClick={() => openEdit(item)}>
                  {t('mcp.edit')}
                </Button>
                <Button size="small" type="primary" danger onClick={() => remove(item)}>
                  {t('mcp.delete')}
                </Button>
              </div>
            </div>
          ))}
          {!loading && items.length === 0 && <Empty description={t('mcp.empty')} />}
        </div>
      </Spin>

      <Modal
        title={editing ? t('mcp.modalEdit') : t('mcp.modalAdd')}
        open={dialogVisible}
        onCancel={() => setDialogVisible(false)}
        onOk={save}
        confirmLoading={saving}
        okText={t('mcp.save')}
        cancelText={t('mcp.cancel')}
        width={520}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label={t('mcp.name')} rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="transport" label={t('mcp.transport')}>
            <Select>
              <Select.Option value="stdio">stdio</Select.Option>
              <Select.Option value="sse">sse</Select.Option>
              <Select.Option value="http">http</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item
            noStyle
            shouldUpdate={(prevValues, currentValues) =>
              prevValues.transport !== currentValues.transport
            }
          >
            {({ getFieldValue }) =>
              getFieldValue('transport') === 'stdio' ? (
                <>
                  <Form.Item name="command" label={t('mcp.command')}>
                    <Input placeholder="npx / uvx / binary" />
                  </Form.Item>
                  <Form.Item name="argsText" label={t('mcp.args')}>
                    <Input.TextArea rows={2} placeholder='["-y","pkg"]' />
                  </Form.Item>
                </>
              ) : (
                <Form.Item name="url" label={t('mcp.url')}>
                  <Input placeholder="https://..." />
                </Form.Item>
              )
            }
          </Form.Item>
          <Form.Item name="description" label={t('mcp.description')}>
            <Input.TextArea rows={2} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
