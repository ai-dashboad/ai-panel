import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Select, Space, Table, Tag, message } from 'antd'
import { subscriptionRequestApi } from '@/api/subscription-request'
import type { SubscriptionRequest } from '@/types/subscription-request'

export default function SubscriptionPage() {
  const [rows, setRows] = useState<SubscriptionRequest[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await subscriptionRequestApi.listAll()
      setRows(res.data || [])
    } catch {
      setRows([])
      message.warning('Subscription API unavailable')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  return (
    <div>
      <Button type="primary" style={{ marginBottom: 16 }} onClick={() => setOpen(true)}>
        New request
      </Button>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'ID', dataIndex: 'id', width: 80 },
          { title: 'Service', dataIndex: 'service' },
          { title: 'Email', dataIndex: 'email' },
          { title: 'Requester', dataIndex: 'username' },
          {
            title: 'Status',
            dataIndex: 'status',
            render: (v: string) => <Tag>{v}</Tag>,
          },
          {
            title: 'Actions',
            render: (_, row) => (
              <Space>
                <Button
                  size="small"
                  type="primary"
                  disabled={row.status !== 'pending'}
                  onClick={async () => {
                    await subscriptionRequestApi.review(row.id, { status: 'approved' })
                    message.success('Approved')
                    load()
                  }}
                >
                  Approve
                </Button>
                <Button
                  size="small"
                  danger
                  disabled={row.status !== 'pending'}
                  onClick={async () => {
                    await subscriptionRequestApi.review(row.id, { status: 'rejected' })
                    message.success('Rejected')
                    load()
                  }}
                >
                  Reject
                </Button>
              </Space>
            ),
          },
        ]}
      />
      <Modal
        title="New subscription request"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const values = await form.validateFields()
          await subscriptionRequestApi.create(values)
          message.success('Created')
          setOpen(false)
          form.resetFields()
          load()
        }}
      >
        <Form form={form} layout="vertical" initialValues={{ service: 'claude' }}>
          <Form.Item name="email" label="Email" rules={[{ required: true, type: 'email' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="service" label="Service" rules={[{ required: true }]}>
            <Select
              options={[
                { value: 'claude', label: 'Claude' },
                { value: 'chatgpt', label: 'ChatGPT' },
                { value: 'other', label: 'Other' },
              ]}
            />
          </Form.Item>
          <Form.Item name="note" label="Note">
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
