import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Switch, Table, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { mcpApi, type MCPServer } from '@/api/mcp'

export default function McpPage() {
  const [rows, setRows] = useState<MCPServer[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await mcpApi.list()
      setRows(res.data || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  return (
    <div>
      <Button type="primary" icon={<PlusOutlined />} style={{ marginBottom: 16 }} onClick={() => setOpen(true)}>
        Add MCP
      </Button>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'Name', dataIndex: 'name' },
          { title: 'Transport', dataIndex: 'transport' },
          { title: 'Command / URL', render: (_, r) => r.url || r.command || '—' },
          {
            title: 'Enabled',
            dataIndex: 'enabled',
            render: (v: boolean) => <Tag color={v ? 'success' : 'default'}>{v ? 'On' : 'Off'}</Tag>,
          },
          {
            title: 'Actions',
            render: (_, row) => (
              <Button
                size="small"
                onClick={async () => {
                  await mcpApi.toggle(row.id)
                  load()
                }}
              >
                Toggle
              </Button>
            ),
          },
        ]}
      />
      <Modal
        title="Add MCP server"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const values = await form.validateFields()
          await mcpApi.create(values)
          message.success('Created')
          setOpen(false)
          form.resetFields()
          load()
        }}
      >
        <Form form={form} layout="vertical" initialValues={{ transport: 'stdio', enabled: true }}>
          <Form.Item name="name" label="Name" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="transport" label="Transport" rules={[{ required: true }]}>
            <Input placeholder="stdio | sse" />
          </Form.Item>
          <Form.Item name="command" label="Command">
            <Input />
          </Form.Item>
          <Form.Item name="url" label="URL">
            <Input />
          </Form.Item>
          <Form.Item name="description" label="Description">
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="enabled" label="Enabled" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
