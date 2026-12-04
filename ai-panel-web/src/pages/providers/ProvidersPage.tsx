import { useEffect, useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Space, Switch, Table, Tag, message } from 'antd'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons'
import { providerApi } from '@/api/provider'
import type { Provider } from '@/types/provider'

type ProviderRow = Provider & {
  providerCode?: string
  providerName?: string
  protocol?: string
}

export default function ProvidersPage() {
  const [rows, setRows] = useState<ProviderRow[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await providerApi.listProviders()
      setRows((res.data || []) as ProviderRow[])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>
          Add provider
        </Button>
        <Button icon={<ReloadOutlined />} onClick={load} />
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          {
            title: 'Code',
            render: (_, r) => r.providerCode || r.type,
          },
          {
            title: 'Name',
            render: (_, r) => r.providerName || r.name,
          },
          { title: 'Base URL', dataIndex: 'baseUrl', ellipsis: true },
          {
            title: 'Protocol',
            render: (_, r) => r.protocol || 'openai',
          },
          {
            title: 'Enabled',
            dataIndex: 'enabled',
            render: (v: boolean) => <Tag color={v ? 'success' : 'default'}>{v ? 'On' : 'Off'}</Tag>,
          },
          {
            title: 'Actions',
            render: (_, row) => (
              <Button
                danger
                size="small"
                onClick={() => {
                  Modal.confirm({
                    title: `Delete ${row.providerCode || row.name}?`,
                    onOk: async () => {
                      await providerApi.deleteProvider(row.id)
                      message.success('Deleted')
                      load()
                    },
                  })
                }}
              >
                Delete
              </Button>
            ),
          },
        ]}
      />

      <Modal
        title="Add provider"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const values = await form.validateFields()
          await providerApi.createProvider({
            name: values.name,
            type: values.type,
            baseUrl: values.baseUrl,
            apiKey: values.apiKey,
            protocol: values.protocol,
            enabled: values.enabled,
            priority: values.priority,
          })
          message.success('Created')
          setOpen(false)
          form.resetFields()
          load()
        }}
      >
        <Form form={form} layout="vertical" initialValues={{ protocol: 'openai', enabled: true, priority: 100 }}>
          <Form.Item name="type" label="Code / type" rules={[{ required: true }]}>
            <Input placeholder="openai" />
          </Form.Item>
          <Form.Item name="name" label="Name" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="baseUrl" label="Base URL" rules={[{ required: true }]}>
            <Input placeholder="https://api.openai.com/v1" />
          </Form.Item>
          <Form.Item name="protocol" label="Protocol" rules={[{ required: true }]}>
            <Input placeholder="openai | anthropic" />
          </Form.Item>
          <Form.Item name="apiKey" label="API Key">
            <Input.Password />
          </Form.Item>
          <Form.Item name="priority" label="Priority">
            <InputNumber style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="enabled" label="Enabled" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
