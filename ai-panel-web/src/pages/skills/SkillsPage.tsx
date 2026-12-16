import { useEffect, useState } from 'react'
import { Button, Empty, Form, Input, Modal, Spin, Switch, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { skillsApi, type Skill } from '@/api/skills'
import { useI18n } from '@/i18n/useI18n'
import { useUserStore } from '@/stores/user'
import '../../styles/resource-page.scss'

export default function SkillsPage() {
  const { t } = useI18n(['skills', 'common'])
  const isAdmin = useUserStore((s) => s.userInfo?.role === 'admin')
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

  const copySkill = async (item: Skill) => {
    try {
      await navigator.clipboard.writeText(`# ${item.name}\n\n${item.content}`)
      message.success(t('common.copyOk', { defaultValue: 'Copied' }))
    } catch {
      message.error(t('common.copyFail', { defaultValue: 'Copy failed' }))
    }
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
        message.warning(t('skills.nameContentRequired'))
        return
      }
      const tags = values.tagsText
        .split(',')
        .map((tag: string) => tag.trim())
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
      title: t('skills.confirm'),
      content: t('skills.deleteContent', { name: item.name }),
      okText: t('skills.delete'),
      okButtonProps: { danger: true },
      cancelText: t('skills.cancel'),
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
          <h1>{t('skills.title')}</h1>
          <p className="subtitle">{t('skills.subtitle')}</p>
        </div>
        {isAdmin ? (
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            {t('skills.add')}
          </Button>
        ) : null}
      </div>

      <Spin spinning={loading}>
        <div className="card-grid">
          {items.map((item) => (
            <div key={item.id} className={`resource-card ${!item.enabled ? 'off' : ''}`}>
              <div className="card-top">
                <div className="card-meta">
                  <h3 title={item.name}>{item.name}</h3>
                  <div className="tags">
                    {(item.tags || []).map((tag) => (
                      <Tag key={tag}>{tag}</Tag>
                    ))}
                  </div>
                </div>
                {isAdmin ? <Switch checked={item.enabled} onChange={() => toggle(item)} /> : null}
              </div>
              <p className="desc">{preview(item.content)}</p>
              <div className="card-actions">
                <Button size="small" onClick={() => void copySkill(item)}>
                  {t('skills.copy', { defaultValue: 'Copy' })}
                </Button>
                {isAdmin ? (
                  <>
                    <Button size="small" onClick={() => openEdit(item)}>
                      {t('skills.edit')}
                    </Button>
                    <Button size="small" type="primary" danger onClick={() => remove(item)}>
                      {t('skills.delete')}
                    </Button>
                  </>
                ) : null}
              </div>
            </div>
          ))}
          {!loading && items.length === 0 && <Empty description={t('skills.empty')} />}
        </div>
      </Spin>

      <Modal
        title={editing ? t('skills.modalEdit') : t('skills.modalAdd')}
        open={dialogVisible}
        onCancel={() => setDialogVisible(false)}
        onOk={save}
        confirmLoading={saving}
        okText={t('skills.save')}
        cancelText={t('skills.cancel')}
        width={640}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label={t('skills.name')} rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="tagsText" label={t('skills.tags')}>
            <Input placeholder={t('skills.tagsPh')} />
          </Form.Item>
          <Form.Item name="content" label={t('skills.content')} rules={[{ required: true }]}>
            <Input.TextArea rows={10} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
