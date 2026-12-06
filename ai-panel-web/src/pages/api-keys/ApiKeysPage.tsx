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
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd'
import {
  CopyOutlined,
  DeleteOutlined,
  DownloadOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons'
import dayjs from 'dayjs'
import ClientOnboardPanel from '@/components/ClientOnboardPanel'
import { useApiKeyStore } from '@/stores/apiKeys'
import type { ApiKey, CreateApiKeyResponse } from '@/types/apiKey'
import { useI18n } from '@/i18n/useI18n'
import './ApiKeysPage.scss'

const CACHE_KEY = 'ai-panel.api-key-fulls'
const baseUrl = typeof window !== 'undefined' ? `${window.location.origin}/v1` : '/v1'

// Session storage cache for full keys
const loadCache = (): Record<string, string> => {
  try {
    return JSON.parse(sessionStorage.getItem(CACHE_KEY) || '{}')
  } catch {
    return {}
  }
}

const saveCache = (cache: Record<string, string>) => {
  sessionStorage.setItem(CACHE_KEY, JSON.stringify(cache))
}

export default function ApiKeysPage() {
  const { t } = useI18n()
  const { keys, loading, fetchKeys, createKey, deleteKey, regenerateKey } = useApiKeyStore()
  const [createOpen, setCreateOpen] = useState(false)
  const [keyDialogOpen, setKeyDialogOpen] = useState(false)
  const [onboardOpen, setOnboardOpen] = useState(false)
  const [onboardKey, setOnboardKey] = useState('')
  const [newApiKey, setNewApiKey] = useState('')
  const [keyDialogTitle, setKeyDialogTitle] = useState('API Key 已创建')
  const [autoCopied, setAutoCopied] = useState(false)
  const [creating, setCreating] = useState(false)
  const [regenerating, setRegenerating] = useState(false)
  const [form] = Form.useForm()
  const [fullKeyCache, setFullKeyCache] = useState<Record<string, string>>(loadCache())

  const openOnboard = (full: string) => {
    if (!full) {
      message.warning('完整 Key 不可用，请重新生成后再下载配置')
      return
    }
    setOnboardKey(full)
    setOnboardOpen(true)
  }

  useEffect(() => {
    fetchKeys()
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

  const copyText = async (text: string, ok = '已复制到剪贴板') => {
    if (!text) {
      message.warning('没有可复制的内容')
      return false
    }
    try {
      await navigator.clipboard.writeText(text)
      message.success(ok)
      return true
    } catch {
      message.error('复制失败，请手动选择')
      return false
    }
  }

  const revealKey = async (full: string, title: string) => {
    setNewApiKey(full)
    setKeyDialogTitle(title)
    const copied = await copyText(full, '完整 API Key 已自动复制')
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
      if (values.expiresAt) {
        requestData.expiresAt = dayjs(values.expiresAt).toISOString().slice(0, 19)
      }

      const result = (await createKey(requestData as any)) as CreateApiKeyResponse
      const full = result.fullKey || ''
      rememberFullKey(result.id, full)
      setCreateOpen(false)
      form.resetFields()
      await revealKey(full, 'API Key 已创建')
    } catch (error: any) {
      message.error(error.message || '创建失败')
    } finally {
      setCreating(false)
    }
  }

  const copyRowKey = async (row: ApiKey) => {
    const full = fullKeyCache[row.id]
    if (full) {
      await copyText(full, '完整 API Key 已复制')
      return
    }
    await copyText(row.keyPrefix, '已复制前缀（完整 Key 仅创建时可看，可用重新生成）')
  }

  const confirmRegenerate = (row: ApiKey) => {
    Modal.confirm({
      title: '重新生成',
      content: `重新生成会作废旧 Key「${row.name}」，并自动复制新 Key。继续？`,
      okText: '重新生成',
      cancelText: '取消',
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
          await revealKey(full, 'API Key 已重新生成')
        } catch (error: any) {
          message.error(error.message || '重新生成失败')
        } finally {
          setRegenerating(false)
        }
      },
    })
  }

  const confirmDelete = (key: ApiKey) => {
    Modal.confirm({
      title: '删除 API Key',
      content: `确定删除「${key.name}」？此操作不可恢复。`,
      okText: '删除',
      cancelText: '取消',
      okButtonProps: { danger: true },
      onOk: async () => {
        await deleteKey(key.id)
        const newCache = { ...fullKeyCache }
        delete newCache[key.id]
        setFullKeyCache(newCache)
        saveCache(newCache)
        message.success('已删除')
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
          <p className="eyebrow">Access</p>
          <h1>{t('keys.title')}</h1>
          <p className="lede">
            给 Claude Code / Codex / Cursor 等客户端使用。Base URL：
            <button
              type="button"
              className="inline-copy"
              onClick={() => copyText(baseUrl, 'Base URL 已复制')}
            >
              <code>{baseUrl}</code>
              <CopyOutlined style={{ fontSize: 12 }} />
            </button>
          </p>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>
          新建 Key
        </Button>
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
                    {row.status === 1 ? 'Active' : 'Disabled'}
                  </span>
                </div>
                {row.description && <p className="desc">{row.description}</p>}

                <div className="key-chip-row">
                  <code className="key-chip">{displayKey(row)}</code>
                  <button
                    type="button"
                    className="chip-copy"
                    aria-label={canCopyFull(row) ? '复制完整 Key' : '复制 Key 前缀'}
                    onClick={() => copyRowKey(row)}
                  >
                    <CopyOutlined />
                    <span>{canCopyFull(row) ? '复制完整 Key' : '复制'}</span>
                  </button>
                </div>

                <div className="meta">
                  <span>限额 {row.rateLimitPerMinute || '默认'}/min</span>
                  <span>·</span>
                  <span>
                    最近使用{' '}
                    {row.lastUsedAt ? dayjs(row.lastUsedAt).format('YYYY-MM-DD HH:mm') : '从未'}
                  </span>
                  <span>·</span>
                  <span>创建于 {dayjs(row.createdAt).format('YYYY-MM-DD HH:mm')}</span>
                </div>
              </div>

              <div className="key-actions">
                {canCopyFull(row) && (
                  <Tooltip title="下载 / 复制客户端配置" placement="top">
                    <button
                      type="button"
                      className="icon-action"
                      aria-label="客户端配置"
                      onClick={() => openOnboard(fullKeyCache[row.id])}
                    >
                      <DownloadOutlined />
                    </button>
                  </Tooltip>
                )}
                <Tooltip title="复制" placement="top">
                  <button
                    type="button"
                    className="icon-action"
                    aria-label="复制"
                    onClick={() => copyRowKey(row)}
                  >
                    <CopyOutlined />
                  </button>
                </Tooltip>
                <Tooltip title="重新生成并自动复制" placement="top">
                  <button
                    type="button"
                    className="icon-action warn"
                    aria-label="重新生成"
                    disabled={regenerating}
                    onClick={() => confirmRegenerate(row)}
                  >
                    <ReloadOutlined />
                  </button>
                </Tooltip>
                <Tooltip title="删除" placement="top">
                  <button
                    type="button"
                    className="icon-action danger"
                    aria-label="删除"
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
              <h3>还没有 API Key</h3>
              <p>创建一个 Key，即可在任意 OpenAI 兼容客户端里调用模型池。</p>
              <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>
                新建第一把 Key
              </Button>
            </div>
          )}
        </div>
      </Spin>

      <Modal
        title="新建 API Key"
        open={createOpen}
        onCancel={() => {
          setCreateOpen(false)
          form.resetFields()
        }}
        onOk={handleCreate}
        confirmLoading={creating}
        okText="创建并自动复制"
        cancelText="取消"
        width={520}
      >
        <Form form={form} layout="vertical">
          <Form.Item
            name="name"
            label="名称"
            rules={[
              { required: true, message: '请输入名称' },
              { min: 1, max: 100, message: '名称长度 1-100' },
            ]}
          >
            <Input placeholder="例如：本机 Claude Code" />
          </Form.Item>
          <Form.Item name="description" label="备注">
            <Input.TextArea rows={2} placeholder="可选" />
          </Form.Item>
          <Row gutter={12}>
            <Col span={12}>
              <Form.Item name="rateLimitPerMinute" label="每分钟限额">
                <InputNumber
                  min={1}
                  max={10000}
                  style={{ width: '100%' }}
                  placeholder="默认"
                />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="expiresAt" label="过期时间">
                <DatePicker
                  showTime
                  placeholder="永不过期"
                  disabledDate={disabledDate}
                  style={{ width: '100%' }}
                />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>

      <Modal
        title={keyDialogTitle}
        open={keyDialogOpen}
        onCancel={() => setKeyDialogOpen(false)}
        footer={
          <Space>
            <Button
              icon={<DownloadOutlined />}
              onClick={() => {
                openOnboard(newApiKey)
              }}
            >
              配置客户端
            </Button>
            <Button
              type="primary"
              onClick={async () => {
                await copyText(newApiKey, 'API Key 已复制')
                setKeyDialogOpen(false)
              }}
            >
              完成
            </Button>
          </Space>
        }
        width={720}
        closable={false}
        maskClosable={false}
      >
        <div className={`reveal-banner ${autoCopied ? 'ok' : ''}`}>
          {autoCopied
            ? '已自动复制到剪贴板。请立刻保存；本会话内仍可下载客户端配置。'
            : '请立即复制保存；本会话内仍可下载客户端配置。'}
        </div>
        <div className="reveal-box">
          <code>{newApiKey}</code>
          <Button
            type="primary"
            icon={<CopyOutlined />}
            onClick={() => copyText(newApiKey, 'API Key 已复制')}
          >
            再复制一次
          </Button>
        </div>
        <div className="reveal-onboard">
          <ClientOnboardPanel apiKey={newApiKey} />
        </div>
      </Modal>

      <Modal
        title="客户端一键配置"
        open={onboardOpen}
        onCancel={() => setOnboardOpen(false)}
        footer={
          <Button type="primary" onClick={() => setOnboardOpen(false)}>
            关闭
          </Button>
        }
        width={720}
      >
        <ClientOnboardPanel apiKey={onboardKey} />
      </Modal>
    </div>
  )
}
