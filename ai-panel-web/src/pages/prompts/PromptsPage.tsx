import { useEffect, useState } from 'react'
import { Button, Empty, Form, Input, Modal, Select, Spin, Switch, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { promptsApi, type Prompt } from '@/api/prompts'
import '../../styles/resource-page.scss'

export default function PromptsPage() {
  const [items, setItems] = useState<Prompt[]>([])
  const [loading, setLoading] = useState(false)
  const [dialogVisible, setDialogVisible] = useState(false)
  const [saving, setSaving] = useState(false)
  const [editing, setEditing] = useState<Prompt | null>(null)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await promptsApi.list()
      setItems(res.data || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const preview = (body: string) => {
    return body.length > 160 ? body.slice(0, 160) + '…' : body
  }

  const openCreate = () => {
    setEditing(null)
    form.setFieldsValue({ name: '', body: '', toolScope: 'all', variablesText: '' })
    setDialogVisible(true)
  }

  const openEdit = (item: Prompt) => {
    setEditing(item)
    form.setFieldsValue({
      name: item.name,
      body: item.body,
      toolScope: item.toolScope || 'all',
      variablesText: (item.variables || []).join(', '),
    })
    setDialogVisible(true)
  }

  const save = async () => {
    try {
      const values = await form.validateFields()
      if (!values.name.trim() || !values.body.trim()) {
        message.warning('Name and body required')
        return
      }
      const variables = values.variablesText
        .split(',')
        .map((t: string) => t.trim())
        .filter(Boolean)
      const payload = {
        name: values.name.trim(),
        body: values.body,
        toolScope: values.toolScope,
        variables,
      }
      setSaving(true)
      if (editing) {
        await promptsApi.update(editing.id, payload)
      } else {
        await promptsApi.create(payload)
      }
      setDialogVisible(false)
      await load()
    } finally {
      setSaving(false)
    }
  }

  const toggle = async (item: Prompt) => {
    await promptsApi.toggle(item.id)
    await load()
  }

  const remove = async (item: Prompt) => {
    Modal.confirm({
      title: 'Confirm',
      content: `Delete prompt "${item.name}"?`,
      okText: 'Delete',
      okButtonProps: { danger: true },
      onOk: async () => {
        await promptsApi.remove(item.id)
        await load()
      },
    })
  }

  return (
    <div className="resource-page">
      <div className="page-header">
        <div>
          <h1>Prompts</h1>
          <p className="subtitle">Prompt library with variables and tool scope</p>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
          Add Prompt
        </Button>
      </div>

      <Spin spinning={loading}>
        <div className="card-grid">
          {items.map((item) => (
            <div key={item.id} className={`resource-card ${!item.enabled ? 'off' : ''}`}>
              <div className="card-top">
                <div>
                  <h3>{item.name}</h3>
                  <Tag>{item.toolScope || 'all'}</Tag>
                </div>
                <Switch checked={item.enabled} onChange={() => toggle(item)} />
              </div>
              <p className="desc">{preview(item.body)}</p>
              {item.variables && item.variables.length > 0 && (
                <div className="tags" style={{ display: 'flex', gap: 4, flexWrap: 'wrap' }}>
                  {item.variables.map((v) => (
                    <Tag key={v} color="warning">
                      {v}
                    </Tag>
                  ))}
                </div>
              )}
              <div className="card-actions">
                <Button size="small" onClick={() => openEdit(item)}>
                  Edit
                </Button>
                <Button size="small" type="primary" danger onClick={() => remove(item)}>
                  Delete
                </Button>
              </div>
            </div>
          ))}
          {!loading && items.length === 0 && <Empty description="No prompts yet" />}
        </div>
      </Spin>

      <Modal
        title={editing ? 'Edit Prompt' : 'Add Prompt'}
        open={dialogVisible}
        onCancel={() => setDialogVisible(false)}
        onOk={save}
        confirmLoading={saving}
        okText="Save"
        cancelText="Cancel"
        width={680}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="Name" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="toolScope" label="Tool scope">
            <Select>
              <Select.Option value="all">all</Select.Option>
              <Select.Option value="read">read</Select.Option>
              <Select.Option value="write">write</Select.Option>
              <Select.Option value="none">none</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item name="variablesText" label="Variables (comma separated)">
            <Input placeholder="topic, tone" />
          </Form.Item>
          <Form.Item name="body" label="Body" rules={[{ required: true }]}>
            <Input.TextArea rows={12} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
