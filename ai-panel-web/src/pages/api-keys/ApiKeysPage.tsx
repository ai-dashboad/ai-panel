import { useEffect, useState } from 'react'
import { Button, Card, Form, Input, Modal, Space, Tag, Typography, message } from 'antd'
import { CopyOutlined, DeleteOutlined, PlusOutlined, ReloadOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { useApiKeyStore } from '@/stores/apiKeys'
import type { ApiKey } from '@/types/apiKey'

export default function ApiKeysPage() {
  const { keys, loading, fetchKeys, createKey, deleteKey, regenerateKey } = useApiKeyStore()
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const baseUrl = typeof window !== 'undefined' ? `${window.location.origin}/v1` : '/v1'

  useEffect(() => {
    fetchKeys()
  }, [fetchKeys])

  const copyText = async (text: string, ok = 'Copied') => {
    await navigator.clipboard.writeText(text)
    message.success(ok)
  }

  const displayKey = (row: ApiKey) =>
    (row as ApiKey & { fullKey?: string }).fullKey || row.keyPrefix || row.id

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', gap: 16, marginBottom: 16 }}>
        <div>
          <Typography.Text type="secondary">Access</Typography.Text>
          <Typography.Title level={3} style={{ margin: '4px 0' }}>
            API Keys
          </Typography.Title>
          <Typography.Paragraph type="secondary">
            Base URL:{' '}
            <Button type="link" onClick={() => copyText(baseUrl, 'Base URL 已复制')} style={{ padding: 0 }}>
              <code>{baseUrl}</code> <CopyOutlined />
            </Button>
          </Typography.Paragraph>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>
          新建 Key
        </Button>
      </div>

      <Space direction="vertical" style={{ width: '100%' }} size={12}>
        {keys.map((row) => (
          <Card key={row.id} loading={loading} size="small">
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
              <div>
                <Space>
                  <Typography.Title level={5} style={{ margin: 0 }}>
                    {row.name}
                  </Typography.Title>
                  <Tag color={row.status === 1 ? 'success' : 'default'}>
                    {row.status === 1 ? 'Active' : 'Disabled'}
                  </Tag>
                </Space>
                {row.description ? <Typography.Paragraph type="secondary">{row.description}</Typography.Paragraph> : null}
                <Space>
                  <code>{displayKey(row)}</code>
                  <Button size="small" icon={<CopyOutlined />} onClick={() => copyText(displayKey(row), 'Key 已复制')}>
                    复制
                  </Button>
                </Space>
                <div style={{ marginTop: 8, color: '#64748b', fontSize: 12 }}>
                  限额 {row.rateLimitPerMinute || '默认'}/min · 创建于 {dayjs(row.createdAt).format('YYYY-MM-DD HH:mm')}
                </div>
              </div>
              <Space>
                <Button
                  icon={<ReloadOutlined />}
                  onClick={() => {
                    Modal.confirm({
                      title: '重新生成 Key？',
                      content: '旧 Key 将立即失效',
                      onOk: async () => {
                        const data = (await regenerateKey(row.id)) as { fullKey?: string; key?: string }
                        const full = data.fullKey || data.key
                        if (full) await copyText(full, '新 Key 已复制')
                      },
                    })
                  }}
                />
                <Button
                  danger
                  icon={<DeleteOutlined />}
                  onClick={() => {
                    Modal.confirm({
                      title: '删除 Key？',
                      onOk: () => deleteKey(row.id),
                    })
                  }}
                />
              </Space>
            </div>
          </Card>
        ))}
      </Space>

      <Modal
        title="新建 API Key"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const values = await form.validateFields()
          const data = (await createKey(values)) as { fullKey?: string; key?: string }
          const full = data.fullKey || data.key
          if (full) await copyText(full, 'Key 已创建并复制')
          setOpen(false)
          form.resetFields()
        }}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="名称" rules={[{ required: true }]}>
            <Input placeholder="e.g. cursor" />
          </Form.Item>
          <Form.Item name="description" label="描述">
            <Input.TextArea rows={2} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
