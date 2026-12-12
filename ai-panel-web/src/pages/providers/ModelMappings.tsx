import { useEffect, useState } from 'react'
import { Alert, Button, Form, Input, Modal, Select, Space, Switch, Table, Tag, message } from 'antd'
import { DeleteOutlined, EditOutlined, PlusOutlined } from '@ant-design/icons'
import { modelMappingApi } from '@/api/modelMapping'
import type { ModelMapping, ModelMappingInput } from '@/types/modelMapping'
import type { Provider } from '@/types/provider'
import { useI18n } from '@/i18n/useI18n'

interface Props {
  providers: Provider[]
}

/** Admin CRUD for public → upstream model name mappings (GET/POST/PUT/DELETE /admin/model-mappings). */
export default function ModelMappings({ providers }: Props) {
  const { t } = useI18n(['providers', 'common'])
  const [rows, setRows] = useState<ModelMapping[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [saving, setSaving] = useState(false)
  const [editing, setEditing] = useState<ModelMapping | null>(null)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await modelMappingApi.list()
      setRows(res.data || [])
    } catch (err: any) {
      message.error(err?.message || t('providers.loadMappingsFail'))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const openCreate = () => {
    setEditing(null)
    form.resetFields()
    form.setFieldsValue({ enabled: true, providerCode: '', groupCodes: [] })
    setOpen(true)
  }

  const openEdit = (row: ModelMapping) => {
    setEditing(row)
    form.setFieldsValue({
      publicModel: row.publicModel,
      upstreamModel: row.upstreamModel,
      providerCode: row.providerCode || '',
      groupCodes: row.groupCodes || [],
      enabled: row.enabled,
      description: row.description,
    })
    setOpen(true)
  }

  const save = async () => {
    try {
      const v = await form.validateFields()
      setSaving(true)
      const body: ModelMappingInput = {
        publicModel: String(v.publicModel).trim(),
        upstreamModel: String(v.upstreamModel).trim(),
        providerCode: v.providerCode || '',
        groupCodes: v.groupCodes || [],
        enabled: v.enabled,
        description: v.description || '',
      }
      if (editing) await modelMappingApi.update(editing.id, body)
      else await modelMappingApi.create(body)
      message.success(t('providers.mappingSaved'))
      setOpen(false)
      await load()
    } catch (err: any) {
      if (err?.errorFields) return
      message.error(err?.message || t('providers.saveMappingFail'))
    } finally {
      setSaving(false)
    }
  }

  const toggle = async (row: ModelMapping, enabled: boolean) => {
    try {
      await modelMappingApi.update(row.id, { enabled })
      await load()
    } catch (err: any) {
      message.error(err?.message || t('providers.saveMappingFail'))
    }
  }

  const remove = (row: ModelMapping) => {
    Modal.confirm({
      title: t('providers.deleteMappingTitle'),
      content: t('providers.deleteMappingContent', { name: row.publicModel }),
      okText: t('providers.delete'),
      cancelText: t('common.cancel'),
      okType: 'danger',
      onOk: async () => {
        try {
          await modelMappingApi.remove(row.id)
          message.success(t('providers.mappingDeleted'))
          await load()
        } catch (err: any) {
          message.error(err?.message || t('providers.deleteMappingFail'))
        }
      },
    })
  }

  return (
    <div className="mappings-section" data-testid="model-mappings">
      <div className="section-header">
        <h2>{t('providers.mappingsTitle')}</h2>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate} data-testid="add-mapping">
          {t('providers.addMapping')}
        </Button>
      </div>
      <p className="section-hint">{t('providers.mappingsHint')}</p>

      <Table
        rowKey="id"
        size="middle"
        loading={loading}
        dataSource={rows}
        pagination={{ pageSize: 10, hideOnSinglePage: true }}
        columns={[
          {
            title: t('providers.colPublicModel'),
            render: (_, row) => (
              <Space size={6}>
                <code className="key-display">{row.publicModel}</code>
                {row.wildcard && <Tag color="purple">{t('providers.wildcardTag')}</Tag>}
              </Space>
            ),
          },
          {
            title: t('providers.colUpstreamModel'),
            render: (_, row) => <code className="key-display">{row.upstreamModel}</code>,
          },
          {
            title: t('providers.colProviderScope'),
            width: 150,
            render: (_, row) =>
              row.providerCode ? <Tag>{row.providerCode}</Tag> : <span className="muted">{t('providers.allProviders')}</span>,
          },
          {
            title: t('providers.colGroups'),
            width: 160,
            render: (_, row) =>
              row.groupCodes?.length ? (
                <Space size={4} wrap>
                  {row.groupCodes.map((g) => (
                    <Tag key={g}>{g}</Tag>
                  ))}
                </Space>
              ) : (
                <span className="muted">{t('providers.everyone')}</span>
              ),
          },
          {
            title: t('providers.enabled'),
            width: 90,
            align: 'center',
            render: (_, row) => (
              <Switch size="small" checked={row.enabled} onChange={(v) => toggle(row, v)} aria-label={t('providers.enabled')} />
            ),
          },
          {
            title: t('providers.colActions'),
            width: 110,
            render: (_, row) => (
              <Space size="small">
                <Button size="small" icon={<EditOutlined />} onClick={() => openEdit(row)} aria-label={t('providers.edit')} />
                <Button size="small" danger icon={<DeleteOutlined />} onClick={() => remove(row)} aria-label={t('providers.delete')} />
              </Space>
            ),
          },
        ]}
      />

      <Modal
        title={editing ? t('providers.editMapping') : t('providers.addMapping')}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={save}
        confirmLoading={saving}
        okText={t('providers.save')}
        cancelText={t('common.cancel')}
        destroyOnHidden
      >
        <Alert type="info" showIcon style={{ marginBottom: 16 }} message={t('providers.wildcardHint')} />
        <Form form={form} layout="vertical">
          <Form.Item
            name="publicModel"
            label={t('providers.publicModel')}
            rules={[{ required: true, message: t('providers.fieldRequired', { field: t('providers.publicModel') }) }]}
          >
            <Input placeholder="claude-*" />
          </Form.Item>
          <Form.Item
            name="upstreamModel"
            label={t('providers.upstreamModel')}
            rules={[{ required: true, message: t('providers.fieldRequired', { field: t('providers.upstreamModel') }) }]}
          >
            <Input placeholder="anthropic/claude-*" />
          </Form.Item>
          <Form.Item name="providerCode" label={t('providers.providerScope')}>
            <Select
              allowClear
              options={[
                { value: '', label: t('providers.allProviders') },
                ...providers.map((p) => ({ value: p.type, label: `${p.name} (${p.type})` })),
              ]}
            />
          </Form.Item>
          <Form.Item name="groupCodes" label={t('providers.groupsField')} extra={t('providers.groupsHint')}>
            <Select mode="tags" tokenSeparators={[',']} options={[{ value: 'admin' }, { value: 'employee' }]} />
          </Form.Item>
          <Form.Item name="description" label={t('providers.description')}>
            <Input maxLength={255} />
          </Form.Item>
          <Form.Item name="enabled" label={t('providers.enabled')} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
