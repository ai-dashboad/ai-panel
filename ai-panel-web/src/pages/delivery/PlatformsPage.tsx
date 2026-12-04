import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Space, Switch, Table, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { deliveryApi } from '@/api/delivery'
import type { PlatformConfig } from '@/types/delivery'

export default function PlatformsPage() {
  const [rows, setRows] = useState<PlatformConfig[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await deliveryApi.listPlatforms()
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
        Add platform
      </Button>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'Platform', dataIndex: 'platform' },
          { title: 'Name', dataIndex: 'name' },
          { title: 'Enabled', dataIndex: 'enabled', render: (v: boolean) => (v ? 'Yes' : 'No') },
          {
            title: 'Actions',
            render: (_, row) => (
              <Space>
                <Button
                  danger
                  size="small"
                  onClick={() =>
                    Modal.confirm({
                      title: 'Delete platform?',
                      onOk: async () => {
                        await deliveryApi.deletePlatform(row.id)
                        message.success('Deleted')
                        load()
                      },
                    })
                  }
                >
                  Delete
                </Button>
              </Space>
            ),
          },
        ]}
      />
      <Modal
        title="Add platform"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const values = await form.validateFields()
          await deliveryApi.createPlatform(values)
          message.success('Created')
          setOpen(false)
          form.resetFields()
          load()
        }}
      >
        <Form form={form} layout="vertical" initialValues={{ enabled: true }}>
          <Form.Item name="platform" label="Code" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="name" label="Name" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="webhookSecret" label="Webhook secret">
            <Input />
          </Form.Item>
          <Form.Item name="enabled" label="Enabled" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
