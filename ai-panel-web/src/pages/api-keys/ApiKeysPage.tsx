import { useEffect, useState } from 'react'
import {
  Button,
  Col,
  DatePicker,
  Form,
  Input,
  InputNumber,
  Modal,
  Row,
  Space,
  Spin,
  Tooltip,
  message,
} from 'antd'
import {
  CopyOutlined,
  DeleteOutlined,
  DownloadOutlined,
  EditOutlined,
  PlusOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons'
import dayjs from 'dayjs'
import { useNavigate } from 'react-router-dom'
import ClientOnboardPanel from '@/components/ClientOnboardPanel'
import { useApiKeyStore } from '@/stores/apiKeys'
import type { ApiKey, CreateApiKeyResponse } from '@/types/apiKey'
import { useI18n } from '@/i18n/useI18n'
import './ApiKeysPage.scss'

const baseUrl = typeof window !== 'undefined' ? `${window.location.origin}/v1` : '/v1'

// Plaintext keys are only known right after creation. Keep them in module memory (lost on reload)
// instead of sessionStorage so they are not readable by injected scripts or leftover browser state.
let memoryCache: Record<string, string> = {}

const loadCache = (): Record<string, string> => ({ ...memoryCache })

const saveCache = (cache: Record<string, string>) => {
  memoryCache = { ...cache }
}

export default function ApiKeysPage() {
  const { t } = useI18n(['keys', 'common'])
  const navigate = useNavigate()
  const { keys, loading, fetchKeys, createKey, updateKey, deleteKey, regenerateKey } = useApiKeyStore()
  const [createOpen, setCreateOpen] = useState(false)
  const [editing, setEditing] = useState<ApiKey | null>(null)
  const [saving, setSaving] = useState(false)
  const [keyDialogOpen, setKeyDialogOpen] = useState(false)
  const [onboardOpen, setOnboardOpen] = useState(false)
  const [onboardKey, setOnboardKey] = useState('')
  const [newApiKey, setNewApiKey] = useState('')
  const [newKeyId, setNewKeyId] = useState('')
  const [keyDialogTitle, setKeyDialogTitle] = useState('')
  const [autoCopied, setAutoCopied] = useState(false)
  const [creating, setCreating] = useState(false)
  const [regenerating, setRegenerating] = useState(false)
  const [form] = Form.useForm()
  const [fullKeyCache, setFullKeyCache] = useState<Record<string, string>>(loadCache())

  const openOnboard = (full: string) => {
    if (!full) {
      message.warning(t('keys.fullUnavailable'))
      return
    }
    setOnboardKey(full)
    setOnboardOpen(true)
  }

  useEffect(() => {
    fetchKeys()
    // live usage next to the limits: quiet background refresh while the page is open
    const timer = window.setInterval(() => {
      if (!document.hidden) void fetchKeys(true)
    }, 8000)
    return () => window.clearInterval(timer)
  }, [fetchKeys])

  const rememberFullKey = (id: string, full: string) => {
    if (!id || !full) return
    const newCache = { ...fullKeyCache, [id]: full }
    setFullKeyCache(newCache)
    saveCache(newCache)
  }

  const canCopyFull = (row: ApiKey) => !!fullKeyCache[row.id]

  const displayKey = (row: ApiKey) => {
    const full = fullKeyCache[row.id]
    if (!full) return row.keyPrefix
    if (full.length <= 18) return full
    return `${full.slice(0, 10)}…${full.slice(-4)}`
  }

  const copyText = async (text: string, ok?: string) => {
    if (!text) {
      message.warning(t('keys.nothingToCopy'))
      return false
    }
    try {
      await navigator.clipboard.writeText(text)
      message.success(ok || t('keys.copied'))
      return true
    } catch {
      message.error(t('keys.copyFailed'))
      return false
    }
  }

  // Hand the plaintext key to /connect via in-memory router state only (never storage / server).
  const goConnect = (full?: string, id?: string) => {
    navigate('/connect', { state: full ? { apiKey: full, keyId: id } : undefined })
  }

  const revealKey = async (full: string, title: string, id = '') => {
    setNewApiKey(full)
    setNewKeyId(id)
    setKeyDialogTitle(title)
    const copied = await copyText(full, t('keys.copiedFull'))
    setAutoCopied(copied)
    setKeyDialogOpen(true)
  }

  const handleCreate = async () => {
    try {
      const values = await form.validateFields()
      setCreating(true)
      const requestData: Record<string, unknown> = {
        name: values.name,
        description: values.description || undefined,
      }
      if (values.rateLimitPerMinute) requestData.rateLimitPerMinute = values.rateLimitPerMinute
      if (values.tokenLimitPerMinute) requestData.tokenLimitPerMinute = values.tokenLimitPerMinute
      if (values.maxConcurrency) requestData.maxConcurrency = values.maxConcurrency
      if (values.expiresAt) {
        requestData.expiresAt = dayjs(values.expiresAt).toISOString().slice(0, 19)
      }

      const result = (await createKey(requestData as any)) as CreateApiKeyResponse
      const full = result.fullKey || ''
      rememberFullKey(result.id, full)
      setCreateOpen(false)
      form.resetFields()
      await revealKey(full, t('keys.createdTitle'), result.id)
    } catch (error: any) {
      if (error?.errorFields) return
      message.error(error.message || 'Create failed')
    } finally {
      setCreating(false)
    }
  }

  const openEdit = (row: ApiKey) => {
    setEditing(row)
    form.setFieldsValue({
      name: row.name,
      description: row.description,
      rateLimitPerMinute: row.rateLimitPerMinute ?? undefined,
      tokenLimitPerMinute: row.tokenLimitPerMinute ?? undefined,
      maxConcurrency: row.maxConcurrency ?? undefined,
    })
  }

  const closeForm = () => {
    setCreateOpen(false)
    setEditing(null)
    form.resetFields()
  }

  // PUT replaces the three limit overrides: empty = null = back to the gateway default.
  const handleSave = async () => {
    if (!editing) return
    try {
      const values = await form.validateFields()
      setSaving(true)
      await updateKey(editing.id, {
        name: values.name,
        description: values.description || undefined,
        rateLimitPerMinute: values.rateLimitPerMinute || null,
        tokenLimitPerMinute: values.tokenLimitPerMinute || null,
        maxConcurrency: values.maxConcurrency || null,
      })
      message.success(t('keys.updated'))
      closeForm()
    } catch (error: any) {
      if (error?.errorFields) return
      message.error(error.message || 'Update failed')
    } finally {
      setSaving(false)
    }
  }

  const limitText = (limit: number | undefined, isDefault: boolean | undefined) => {
    if (limit == null) return '—'
    const v = limit > 0 ? limit.toLocaleString() : t('keys.limitUnlimited')
    return isDefault ? `${v} (${t('keys.limitDefault')})` : v
  }

  const copyRowKey = async (row: ApiKey) => {
    const full = fullKeyCache[row.id]
    if (full) {
      await copyText(full, t('keys.copiedFull'))
      return
    }
    await copyText(row.keyPrefix, t('keys.copiedPrefix'))
  }

  const confirmRegenerate = (row: ApiKey) => {
    Modal.confirm({
      title: t('keys.regenTitle'),
      content: t('keys.regenContent', { name: row.name }),
      okText: t('keys.regenOk'),
      cancelText: t('keys.cancel'),
      onOk: async () => {
        setRegenerating(true)
        try {
          const res = (await regenerateKey(row.id)) as CreateApiKeyResponse
          const full = res.fullKey || ''
          rememberFullKey(res.id, full)
          const newCache = { ...fullKeyCache }
          delete newCache[row.id]
          setFullKeyCache(newCache)
          saveCache(newCache)
          await fetchKeys()
          await revealKey(full, t('keys.regeneratedTitle'), res.id)
        } catch (error: any) {
          message.error(error.message || 'Regenerate failed')
        } finally {
          setRegenerating(false)
        }
      },
    })
  }

  const confirmDelete = (key: ApiKey) => {
    Modal.confirm({
      title: t('keys.deleteTitle'),
      content: t('keys.deleteContent', { name: key.name }),
      okText: t('keys.deleteOk'),
      cancelText: t('keys.cancel'),
      okButtonProps: { danger: true },
      onOk: async () => {
        await deleteKey(key.id)
        const newCache = { ...fullKeyCache }
        delete newCache[key.id]
        setFullKeyCache(newCache)
        saveCache(newCache)
        message.success(t('keys.deleted'))
      },
    })
  }

  const disabledDate = (current: dayjs.Dayjs) => {
    return current && current.isBefore(dayjs().startOf('day'))
  }

  return (
    <div className="keys-page">
      <header className="hero">
        <div className="hero-copy">
          <p className="eyebrow">{t('keys.eyebrow')}</p>
          <h1>{t('keys.title')}</h1>
          <p className="lede">
            {t('keys.lede')}
            <button
              type="button"
              className="inline-copy"
              onClick={() => copyText(baseUrl, t('keys.copiedBase'))}
            >
              <code>{baseUrl}</code>
              <CopyOutlined style={{ fontSize: 12 }} />
            </button>
          </p>
        </div>
        <Space>
          <Button icon={<ThunderboltOutlined />} onClick={() => goConnect()}>
            {t('keys.oneClickConnect')}
          </Button>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>
            {t('keys.create')}
          </Button>
        </Space>
      </header>

      <Spin spinning={loading}>
        <div className="keys-list">
          {keys.map((row, index) => (
            <article
              key={row.id}
              className="key-card"
              style={{ animationDelay: `${index * 40}ms` }}
            >
              <div className="key-main">
                <div className="key-title-row">
                  <h2>{row.name}</h2>
                  <span className={`status ${row.status === 1 ? 'on' : 'off'}`}>
                    {row.status === 1 ? t('keys.active') : t('keys.disabled')}
                  </span>
                </div>
                {row.description && <p className="desc">{row.description}</p>}

                <div className="key-chip-row">
                  <code className="key-chip">{displayKey(row)}</code>
                  <button
                    type="button"
                    className="chip-copy"
                    aria-label={canCopyFull(row) ? t('keys.copyFull') : t('keys.copy')}
                    onClick={() => copyRowKey(row)}
                  >
                    <CopyOutlined />
                    <span>{canCopyFull(row) ? t('keys.copyFull') : t('keys.copy')}</span>
                  </button>
                </div>

                <div className="meta limits" data-testid={`key-limits-${row.id}`} title={t('keys.liveUsageHint')}>
                  <span data-testid="limit-rpm">
                    RPM {row.usage?.rpmUsed ?? 0} / {limitText(row.effectiveLimits?.rpm ?? row.rateLimitPerMinute ?? undefined, row.effectiveLimits?.rpmIsDefault)}
                  </span>
                  <span>·</span>
                  <span data-testid="limit-tpm">
                    TPM {(row.usage?.tpmUsed ?? 0).toLocaleString()} / {limitText(row.effectiveLimits?.tpm, row.effectiveLimits?.tpmIsDefault)}
                  </span>
                  <span>·</span>
                  <span data-testid="limit-conc">
                    {t('keys.liveInFlight')} {row.usage?.inFlight ?? 0} / {limitText(row.effectiveLimits?.maxConcurrency, row.effectiveLimits?.concIsDefault)}
                  </span>
                </div>
                <div className="meta">
                  <span>
                    {t('keys.lastUsed')}{' '}
                    {row.lastUsedAt ? dayjs(row.lastUsedAt).format('YYYY-MM-DD HH:mm') : t('keys.never')}
                  </span>
                  <span>·</span>
                  <span>
                    {t('keys.createdAt')} {dayjs(row.createdAt).format('YYYY-MM-DD HH:mm')}
                  </span>
                </div>
              </div>

              <div className="key-actions">
                {canCopyFull(row) && (
                  <Tooltip title={t('keys.oneClickConnect')} placement="top">
                    <button
                      type="button"
                      className="icon-action"
                      aria-label={t('keys.oneClickConnect')}
                      onClick={() => goConnect(fullKeyCache[row.id], row.id)}
                    >
                      <ThunderboltOutlined />
                    </button>
                  </Tooltip>
                )}
                {canCopyFull(row) && (
                  <Tooltip title={t('keys.downloadConfig')} placement="top">
                    <button
                      type="button"
                      className="icon-action"
                      aria-label={t('keys.clientConfig')}
                      onClick={() => openOnboard(fullKeyCache[row.id])}
                    >
                      <DownloadOutlined />
                    </button>
                  </Tooltip>
                )}
                <Tooltip title={t('keys.copy')} placement="top">
                  <button
                    type="button"
                    className="icon-action"
                    aria-label={t('keys.copy')}
                    onClick={() => copyRowKey(row)}
                  >
                    <CopyOutlined />
                  </button>
                </Tooltip>
                <Tooltip title={t('keys.editTooltip')} placement="top">
                  <button
                    type="button"
                    className="icon-action"
                    aria-label={t('keys.editTooltip')}
                    data-testid={`key-edit-${row.id}`}
                    onClick={() => openEdit(row)}
                  >
                    <EditOutlined />
                  </button>
                </Tooltip>
                <Tooltip title={t('keys.regenTooltip')} placement="top">
                  <button
                    type="button"
                    className="icon-action warn"
                    aria-label={t('keys.regenTitle')}
                    disabled={regenerating}
                    onClick={() => confirmRegenerate(row)}
                  >
                    <ReloadOutlined />
                  </button>
                </Tooltip>
                <Tooltip title={t('keys.deleteTooltip')} placement="top">
                  <button
                    type="button"
                    className="icon-action danger"
                    aria-label={t('keys.deleteTooltip')}
                    onClick={() => confirmDelete(row)}
                  >
                    <DeleteOutlined />
                  </button>
                </Tooltip>
              </div>
            </article>
          ))}

          {!loading && keys.length === 0 && (
            <div className="empty">
              <div className="empty-mark">sk</div>
              <h3>{t('keys.empty')}</h3>
              <p>{t('keys.emptyHint')}</p>
              <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>
                {t('keys.createFirst')}
              </Button>
            </div>
          )}
        </div>
      </Spin>

      <Modal
        title={editing ? t('keys.modalEdit') : t('keys.modalCreate')}
        open={createOpen || !!editing}
        onCancel={closeForm}
        onOk={editing ? handleSave : handleCreate}
        confirmLoading={creating || saving}
        okText={editing ? t('keys.modalEditOk') : t('keys.modalCreateOk')}
        cancelText={t('keys.cancel')}
        width={560}
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="name"
            label={t('keys.name')}
            rules={[
              { required: true, message: t('keys.nameRequired') },
              { min: 1, max: 100, message: '1-100' },
            ]}
          >
            <Input placeholder={t('keys.namePlaceholder')} />
          </Form.Item>
          <Form.Item name="description" label={t('keys.note')}>
            <Input.TextArea rows={2} placeholder={t('keys.optional')} />
          </Form.Item>
          <div style={{ fontWeight: 600, marginBottom: 4 }}>{t('keys.limitsTitle')}</div>
          <p style={{ opacity: 0.65, fontSize: 12, marginTop: 0 }}>{t('keys.limitsHint')}</p>
          <Row gutter={12}>
            <Col span={8}>
              <Form.Item name="rateLimitPerMinute" label={t('keys.rpm')}>
                <InputNumber
                  min={1}
                  max={1000000}
                  style={{ width: '100%' }}
                  placeholder={t('keys.rateDefault')}
                  data-testid="key-rpm-input"
                />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="tokenLimitPerMinute" label={t('keys.tpm')}>
                <InputNumber
                  min={1}
                  max={100000000}
                  style={{ width: '100%' }}
                  placeholder={t('keys.rateDefault')}
                  data-testid="key-tpm-input"
                />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="maxConcurrency" label={t('keys.concurrency')}>
                <InputNumber
                  min={1}
                  max={10000}
                  style={{ width: '100%' }}
                  placeholder={t('keys.rateDefault')}
                  data-testid="key-conc-input"
                />
              </Form.Item>
            </Col>
          </Row>
          {!editing && (
            <Form.Item name="expiresAt" label={t('keys.expires')}>
              <DatePicker
                showTime
                placeholder={t('keys.neverExpires')}
                disabledDate={disabledDate}
                style={{ width: '100%' }}
              />
            </Form.Item>
          )}
        </Form>
      </Modal>

      <Modal
        title={keyDialogTitle}
        open={keyDialogOpen}
        onCancel={() => setKeyDialogOpen(false)}
        footer={
          <Space>
            <Button
              type="primary"
              ghost
              icon={<ThunderboltOutlined />}
              disabled={!newApiKey}
              onClick={() => goConnect(newApiKey, newKeyId)}
            >
              {t('keys.oneClickConnect')}
            </Button>
            <Button
              icon={<DownloadOutlined />}
              onClick={() => {
                openOnboard(newApiKey)
              }}
            >
              {t('keys.configureClient')}
            </Button>
            <Button
              type="primary"
              onClick={async () => {
                await copyText(newApiKey, t('keys.copiedFull'))
                setKeyDialogOpen(false)
              }}
            >
              {t('keys.done')}
            </Button>
          </Space>
        }
        width={720}
        closable={false}
        maskClosable={false}
      >
        <div className={`reveal-banner ${autoCopied ? 'ok' : ''}`}>
          {autoCopied ? t('keys.autoCopied') : t('keys.saveNow')}
        </div>
        <div className="reveal-box">
          <code>{newApiKey}</code>
          <Button
            type="primary"
            icon={<CopyOutlined />}
            onClick={() => copyText(newApiKey, t('keys.copiedFull'))}
          >
            {t('keys.copyAgain')}
          </Button>
        </div>
        <div className="reveal-onboard">
          <ClientOnboardPanel apiKey={newApiKey} />
        </div>
      </Modal>

      <Modal
        title={t('keys.onboardTitle')}
        open={onboardOpen}
        onCancel={() => setOnboardOpen(false)}
        footer={
          <Button type="primary" onClick={() => setOnboardOpen(false)}>
            {t('keys.close')}
          </Button>
        }
        width={720}
      >
        <ClientOnboardPanel apiKey={onboardKey} />
      </Modal>
    </div>
  )
}
