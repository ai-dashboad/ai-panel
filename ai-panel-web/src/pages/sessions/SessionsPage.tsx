import { useEffect, useState } from 'react'
import { Button, Empty, Form, Input, Modal, Spin, message } from 'antd'
import { sessionsApi, type SessionDetail, type SessionSummary } from '@/api/sessions'
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'

export default function SessionsPage() {
  const { t } = useI18n(['sessions', 'common'])
  const [items, setItems] = useState<SessionSummary[]>([])
  const [loading, setLoading] = useState(false)
  const [selected, setSelected] = useState<SessionSummary | null>(null)
  const [detail, setDetail] = useState<SessionDetail | null>(null)
  const [showCreate, setShowCreate] = useState(false)
  const [showImport, setShowImport] = useState(false)
  const [importing, setImporting] = useState(false)
  const [saving, setSaving] = useState(false)
  const [importText, setImportText] = useState('')
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await sessionsApi.list()
      setItems(res.data || [])
      if (selected) {
        const still = res.data.find((i) => i.id === selected.id)
        if (still) {
          await select(still.id)
        } else {
          setSelected(null)
          setDetail(null)
        }
      }
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const select = async (id: number) => {
    const res = await sessionsApi.get(id)
    setDetail(res.data)
    setSelected(items.find((i) => i.id === id) || null)
  }

  const openCreate = () => {
    form.setFieldsValue({ title: '', modelId: '', content: '' })
    setShowCreate(true)
  }

  const create = async () => {
    try {
      const values = await form.validateFields()
      if (!values.title.trim()) {
        message.warning(t('sessions.titleRequired'))
        return
      }
      setSaving(true)
      const turns = values.content.trim()
        ? [{ role: 'user', content: values.content.trim() }]
        : []
      const res = await sessionsApi.create({
        title: values.title.trim(),
        modelId: values.modelId,
        source: 'manual',
        turns,
      })
      setShowCreate(false)
      await load()
      if (res.data?.id) await select(res.data.id)
    } finally {
      setSaving(false)
    }
  }

  const fromLogs = async () => {
    setImporting(true)
    try {
      const res = await sessionsApi.fromLogs(20)
      message.success(t('sessions.built'))
      await load()
      if (res.data?.id) await select(res.data.id)
    } finally {
      setImporting(false)
    }
  }

  const importJSON = async () => {
    let payload: unknown
    try {
      payload = JSON.parse(importText)
    } catch {
      message.error(t('sessions.invalidJson'))
      return
    }
    setImporting(true)
    try {
      const res = await sessionsApi.importJSON(payload)
      setShowImport(false)
      setImportText('')
      await load()
      if (res.data?.id) await select(res.data.id)
    } finally {
      setImporting(false)
    }
  }

  const remove = async (id: number) => {
    Modal.confirm({
      title: t('sessions.confirm'),
      content: t('sessions.deleteContent'),
      okText: t('sessions.delete'),
      okButtonProps: { danger: true },
      cancelText: t('sessions.cancel'),
      onOk: async () => {
        await sessionsApi.remove(id)
        setDetail(null)
        setSelected(null)
        await load()
      },
    })
  }

  const formatTools = (tools: unknown) => {
    try {
      return JSON.stringify(tools, null, 2)
    } catch {
      return String(tools)
    }
  }

  return (
    <div className="resource-page">
      <div className="page-header">
        <div>
          <h1>{t('sessions.title')}</h1>
          <p className="subtitle">{t('sessions.subtitle')}</p>
        </div>
        <div className="header-actions" style={{ display: 'flex', gap: 8 }}>
          <Button loading={importing} onClick={fromLogs}>
            {t('sessions.fromLogs')}
          </Button>
          <Button onClick={() => setShowImport(true)}>{t('sessions.importJson')}</Button>
          <Button type="primary" onClick={openCreate}>
            {t('sessions.newSession')}
          </Button>
        </div>
      </div>

      <Spin spinning={loading}>
        <div className="split-layout">
          <div className="list-pane">
            {items.map((item) => (
              <div
                key={item.id}
                className={`list-item ${selected?.id === item.id ? 'active' : ''}`}
                onClick={() => select(item.id)}
              >
                <h4>{item.title}</h4>
                <div className="meta">
                  {item.source} · {item.turnCount} turns · {item.modelId || '—'}
                </div>
              </div>
            ))}
            {items.length === 0 && <Empty description={t('sessions.empty')} imageStyle={{ height: 64 }} />}
          </div>

          <div className="detail-pane">
            {detail ? (
              <>
                <div className="detail-header">
                  <div>
                    <h2>{detail.title}</h2>
                    <p className="meta">
                      {detail.source} · {detail.modelId || '—'}
                    </p>
                  </div>
                  <Button type="primary" danger size="small" onClick={() => remove(detail.id)}>
                    {t('sessions.delete')}
                  </Button>
                </div>
                {detail.turns?.map((turn) => (
                  <div key={turn.id} className="turn">
                    <div className="role">{turn.role}</div>
                    <div className="content">{turn.content}</div>
                    {turn.tools ? <pre className="tools">{formatTools(turn.tools)}</pre> : null}
                  </div>
                ))}
                {!detail.turns?.length && <Empty description={t('sessions.noTurns')} />}
              </>
            ) : (
              <Empty description={t('sessions.select')} />
            )}
          </div>
        </div>
      </Spin>

      <Modal
        title={t('sessions.newSession')}
        open={showCreate}
        onCancel={() => setShowCreate(false)}
        onOk={create}
        confirmLoading={saving}
        okText={t('sessions.save')}
        cancelText={t('sessions.cancel')}
        width={560}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="title" label={t('sessions.titleLabel')} rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="modelId" label={t('sessions.modelId')}>
            <Input />
          </Form.Item>
          <Form.Item name="content" label={t('sessions.content')}>
            <Input.TextArea rows={4} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('sessions.importJson')}
        open={showImport}
        onCancel={() => setShowImport(false)}
        onOk={importJSON}
        confirmLoading={importing}
        okText={t('sessions.importJson')}
        cancelText={t('sessions.cancel')}
        width={640}
      >
        <Input.TextArea
          value={importText}
          onChange={(e) => setImportText(e.target.value)}
          rows={12}
          placeholder='{"title":"...","turns":[{"role":"user","content":"..."}]}'
        />
      </Modal>
    </div>
  )
}
