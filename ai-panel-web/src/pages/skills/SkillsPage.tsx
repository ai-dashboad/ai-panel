import { useEffect, useState } from 'react'
import { Button, Empty, Form, Input, Modal, Spin, Switch, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { skillsApi, type Skill } from '@/api/skills'
import '../../styles/resource-page.scss'

export default function SkillsPage() {
  const [items, setItems] = useState<Skill[]>([])
  const [loading, setLoading] = useState(false)
  const [dialogVisible, setDialogVisible] = useState(false)
  const [saving, setSaving] = useState(false)
  const [editing, setEditing] = useState<Skill | null>(null)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await skillsApi.list()
      setItems(res.data || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const preview = (content: string) => {
    return content.length > 140 ? content.slice(0, 140) + '…' : content
  }

  const openCreate = () => {
    setEditing(null)
    form.setFieldsValue({ name: '', content: '', tagsText: '' })
    setDialogVisible(true)
  }

  const openEdit = (item: Skill) => {
    setEditing(item)
    form.setFieldsValue({
      name: item.name,
      content: item.content,
      tagsText: (item.tags || []).join(', '),
    })
    setDialogVisible(true)
  }

  const save = async () => {
    try {
      const values = await form.validateFields()
      if (!values.name.trim() || !values.content.trim()) {
        message.warning('Name and content required')
        return
      }
      const tags = values.tagsText
        .split(',')
        .map((t: string) => t.trim())
        .filter(Boolean)
      const payload = { name: values.name.trim(), content: values.content, tags }
      setSaving(true)
      if (editing) {
        await skillsApi.update(editing.id, payload)
      } else {
        await skillsApi.create(payload)
      }
      setDialogVisible(false)
      await load()
    } finally {
      setSaving(false)
    }
  }

  const toggle = async (item: Skill) => {
    await skillsApi.toggle(item.id)
    await load()
  }

  const remove = async (item: Skill) => {
    Modal.confirm({
      title: 'Confirm',
      content: `Delete skill "${item.name}"?`,
      okText: 'Delete',
      okButtonProps: { danger: true },
      onOk: async () => {
        await skillsApi.remove(item.id)
        await load()
      },
    })
  }

  return (
    <div className="resource-page">
      <div className="page-header">
        <div>
          <h1>Skills</h1>
          <p className="subtitle">Reusable agent skills — import, enable, and ship to clients</p>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
          Add Skill
        </Button>
      </div>

      <Spin spinning={loading}>
        <div className="card-grid">
          {items.map((item) => (
            <div key={item.id} className={`resource-card ${!item.enabled ? 'off' : ''}`}>
              <div className="card-top">
                <div>
                  <h3>{item.name}</h3>
                  <div className="tags">
                    {(item.tags || []).map((tag) => (
                      <Tag key={tag}>{tag}</Tag>
                    ))}
                  </div>
                </div>
                <Switch checked={item.enabled} onChange={() => toggle(item)} />
              </div>
              <p className="desc">{preview(item.content)}</p>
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
          {!loading && items.length === 0 && <Empty description="No skills yet" />}
        </div>
      </Spin>

      <Modal
        title={editing ? 'Edit Skill' : 'Add Skill'}
        open={dialogVisible}
        onCancel={() => setDialogVisible(false)}
        onOk={save}
        confirmLoading={saving}
        okText="Save"
        cancelText="Cancel"
        width={640}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="Name" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="tagsText" label="Tags (comma separated)">
            <Input placeholder="code, review" />
          </Form.Item>
          <Form.Item name="content" label="Content" rules={[{ required: true }]}>
            <Input.TextArea rows={10} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
