import { useEffect, useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Switch, Table, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { deliveryApi } from '@/api/delivery'
import type { ProductSku } from '@/types/delivery'

export default function SkusPage() {
  const [rows, setRows] = useState<ProductSku[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await deliveryApi.listSkus()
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
        Add SKU
      </Button>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'Platform', dataIndex: 'platform' },
          { title: 'SKU', dataIndex: 'sku' },
          { title: 'Name', dataIndex: 'name' },
          { title: 'Quota type', dataIndex: 'quotaType' },
          { title: 'Validity days', dataIndex: 'validityDays' },
          { title: 'Enabled', dataIndex: 'enabled', render: (v: boolean) => (v ? 'Yes' : 'No') },
          {
            title: 'Actions',
            render: (_, row) => (
              <Button
                danger
                size="small"
                onClick={() =>
                  Modal.confirm({
                    title: 'Delete SKU?',
                    onOk: async () => {
                      await deliveryApi.deleteSku(row.id)
                      message.success('Deleted')
                      load()
                    },
                  })
                }
              >
                Delete
              </Button>
            ),
          },
        ]}
      />
      <Modal
        title="Add SKU"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const values = await form.validateFields()
          await deliveryApi.createSku(values)
          message.success('Created')
          setOpen(false)
          form.resetFields()
          load()
        }}
      >
        <Form form={form} layout="vertical" initialValues={{ enabled: true, validityDays: 30, quotaType: 'tokens' }}>
          <Form.Item name="platform" label="Platform">
            <Input />
          </Form.Item>
          <Form.Item name="sku" label="SKU" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="name" label="Name" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="quotaType" label="Quota type">
            <Input />
          </Form.Item>
          <Form.Item name="quotaTokens" label="Quota tokens">
            <InputNumber style={{ width: '100%' }} min={0} />
          </Form.Item>
          <Form.Item name="validityDays" label="Validity days">
            <InputNumber style={{ width: '100%' }} min={1} />
          </Form.Item>
          <Form.Item name="enabled" label="Enabled" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
