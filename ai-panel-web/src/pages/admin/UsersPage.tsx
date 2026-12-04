import { useEffect, useState } from 'react'
import { Button, Form, InputNumber, Modal, Space, Table, Tag, message } from 'antd'
import { adminApi, type AdminUser } from '@/api/admin'

export default function UsersPage() {
  const [rows, setRows] = useState<AdminUser[]>([])
  const [loading, setLoading] = useState(false)
  const [current, setCurrent] = useState<AdminUser | null>(null)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await adminApi.listUsers()
      const data = res.data as unknown
      const list = Array.isArray(data) ? data : (data as { list?: AdminUser[] }).list || []
      setRows(list as AdminUser[])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  return (
    <div>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'ID', dataIndex: 'id', width: 80 },
          { title: 'Username', dataIndex: 'username' },
          { title: 'Email', dataIndex: 'email' },
          {
            title: 'Role',
            dataIndex: 'role',
            render: (v: string) => <Tag color={v === 'admin' ? 'purple' : 'blue'}>{v}</Tag>,
          },
          {
            title: 'Balance',
            dataIndex: 'balance',
            render: (v: number) => `$${Number(v || 0).toFixed(4)}`,
          },
          {
            title: 'Actions',
            render: (_, row) => (
              <Button
                size="small"
                onClick={() => {
                  setCurrent(row)
                  form.setFieldsValue({ amount: 10 })
                  setOpen(true)
                }}
              >
                Allocate
              </Button>
            ),
          },
        ]}
      />
      <Modal
        title={`Allocate quota · ${current?.username}`}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          if (!current) return
          const { amount } = await form.validateFields()
          await adminApi.allocate({ userId: current.id, amount })
          message.success('Allocated')
          setOpen(false)
          load()
        }}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="amount" label="Amount" rules={[{ required: true }]}>
            <InputNumber min={0.01} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
        <Space>
          <span>Current balance: ${Number(current?.balance || 0).toFixed(4)}</span>
        </Space>
      </Modal>
    </div>
  )
}
