import { useEffect, useState } from 'react'
import { Button, Empty, Form, Input, Modal, Select, Spin, Switch, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { promptsApi, type Prompt } from '@/api/prompts'
import { useI18n } from '@/i18n/useI18n'
import { useUserStore } from '@/stores/user'
import '../../styles/resource-page.scss'

export default function PromptsPage() {
  const { t } = useI18n(['prompts', 'common'])
  const isAdmin = useUserStore((s) => s.userInfo?.role === 'admin')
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

  const copyPrompt = async (item: Prompt) => {
    try {
      await navigator.clipboard.writeText(item.body)
      message.success(t('common.copyOk', { defaultValue: 'Copied' }))
    } catch {
      message.error(t('common.copyFail', { defaultValue: 'Copy failed' }))
    }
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
        message.warning(t('prompts.nameBodyRequired'))
        return
      }
      const variables = values.variablesText
        .split(',')
        .map((v: string) => v.trim())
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
      title: t('prompts.confirm'),
      content: t('prompts.deleteContent', { name: item.name }),
      okText: t('prompts.delete'),
      okButtonProps: { danger: true },
      cancelText: t('prompts.cancel'),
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
          <h1>{t('prompts.title')}</h1>
          <p className="subtitle">{t('prompts.subtitle')}</p>
        </div>
        {isAdmin ? (
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            {t('prompts.add')}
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
                  <Tag>{item.toolScope || 'all'}</Tag>
                </div>
                {isAdmin ? <Switch checked={item.enabled} onChange={() => toggle(item)} /> : null}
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
                <Button size="small" onClick={() => void copyPrompt(item)}>
                  {t('prompts.copy', { defaultValue: 'Copy' })}
                </Button>
                {isAdmin ? (
                  <>
                    <Button size="small" onClick={() => openEdit(item)}>
                      {t('prompts.edit')}
                    </Button>
                    <Button size="small" type="primary" danger onClick={() => remove(item)}>
                      {t('prompts.delete')}
                    </Button>
                  </>
                ) : null}
              </div>
            </div>
          ))}
          {!loading && items.length === 0 && <Empty description={t('prompts.empty')} />}
        </div>
      </Spin>

      <Modal
        title={editing ? t('prompts.modalEdit') : t('prompts.modalAdd')}
        open={dialogVisible}
        onCancel={() => setDialogVisible(false)}
        onOk={save}
        confirmLoading={saving}
        okText={t('prompts.save')}
        cancelText={t('prompts.cancel')}
        width={680}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label={t('prompts.name')} rules={[{ required: true }]}>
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
          <Form.Item name="variablesText" label={t('prompts.variables')}>
            <Input placeholder={t('prompts.variablesPh')} />
          </Form.Item>
          <Form.Item name="body" label={t('prompts.body')} rules={[{ required: true }]}>
            <Input.TextArea rows={12} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
