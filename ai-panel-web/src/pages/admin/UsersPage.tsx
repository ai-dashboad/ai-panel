import { useEffect, useState } from 'react'
import {
  Button,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { adminApi, type AdminUser } from '@/api/admin'

const { Text } = Typography

interface BillingRecord {
  id: number
  createdAt: string
  modelId: string
  inputTokens: number
  outputTokens: number
  cost: number
  costBasis?: number
  billingRate?: number
}

export default function UsersPage() {
  const [rows, setRows] = useState<AdminUser[]>([])
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [current, setCurrent] = useState<AdminUser | null>(null)

  const [createVisible, setCreateVisible] = useState(false)
  const [createForm] = Form.useForm()

  const [allocateVisible, setAllocateVisible] = useState(false)
  const [allocateForm] = Form.useForm()

  const [rateVisible, setRateVisible] = useState(false)
  const [rateForm] = Form.useForm()

  const [billsVisible, setBillsVisible] = useState(false)
  const [bills, setBills] = useState<BillingRecord[]>([])
  const [billsLoading, setBillsLoading] = useState(false)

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

  const handleCreate = () => {
    createForm.resetFields()
    createForm.setFieldsValue({
      username: '',
      email: '',
      password: '',
      displayName: '',
      role: 'employee',
      initialQuota: 20,
      billingRate: 1,
    })
    setCreateVisible(true)
  }

  const handleRate = (row: AdminUser) => {
    setCurrent(row)
    rateForm.setFieldsValue({ billingRate: row.billingRate && row.billingRate > 0 ? row.billingRate : 1 })
    setRateVisible(true)
  }

  const handleSaveRate = async () => {
    if (!current) return
    try {
      const values = await rateForm.validateFields()
      setSaving(true)
      await adminApi.setBillingRate(current.id, values.billingRate)
      message.success('Billing rate updated')
      setRateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || 'Failed to update rate')
    } finally {
      setSaving(false)
    }
  }

  const handleSaveCreate = async () => {
    try {
      const values = await createForm.validateFields()
      if (!values.username || !values.email || values.password.length < 6) {
        message.warning('Username, email required; password at least 6 chars')
        return
      }
      setSaving(true)
      await adminApi.createUser(values)
      message.success('User created')
      setCreateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || 'Create failed')
    } finally {
      setSaving(false)
    }
  }

  const handleAllocate = (row: AdminUser) => {
    setCurrent(row)
    allocateForm.setFieldsValue({
      amount: 20,
      note: '',
    })
    setAllocateVisible(true)
  }

  const handleSaveAllocate = async () => {
    if (!current) return
    try {
      const values = await allocateForm.validateFields()
      setSaving(true)
      await adminApi.allocate({
        userId: current.id,
        amount: values.amount,
        note: values.note,
      })
      message.success('Quota updated')
      setAllocateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || 'Allocate failed')
    } finally {
      setSaving(false)
    }
  }

  const handleToggleStatus = async (row: AdminUser) => {
    const newStatus = row.status === 1 ? 0 : 1
    try {
      await adminApi.setStatus(row.id, newStatus)
      message.success(newStatus === 1 ? 'User enabled' : 'User disabled')
      load()
    } catch (error: any) {
      message.error(error.message || 'Update failed')
    }
  }

  const handleViewBills = async (row: AdminUser) => {
    setCurrent(row)
    setBillsVisible(true)
    setBillsLoading(true)
    try {
      const res = await adminApi.billingRecords({ userId: row.id, page: 1, size: 50 })
      const data = res.data as any
      setBills(data?.list || [])
    } catch (error) {
      console.error('Failed to load bills:', error)
      setBills([])
    } finally {
      setBillsLoading(false)
    }
  }

  const formatTime = (time: string) => {
    return time ? dayjs(time).format('YYYY-MM-DD HH:mm:ss') : ''
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>Users & Quota</h1>
          <Text type="secondary">
            Allocate pool quota and set per-user billing rate (shown costs include the rate)
          </Text>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={handleCreate}>
          Add user
        </Button>
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1280 }}
        columns={[
          { title: 'User', dataIndex: 'username', width: 120 },
          { title: 'Email', dataIndex: 'email', width: 160 },
          {
            title: 'Role',
            dataIndex: 'role',
            width: 100,
            render: (role: string) => (
              <Tag color={role === 'admin' ? 'red' : 'default'}>{role}</Tag>
            ),
          },
          {
            title: 'Balance',
            dataIndex: 'balance',
            width: 110,
            render: (balance: number) => `$${Number(balance || 0).toFixed(2)}`,
          },
          {
            title: 'Rate',
            dataIndex: 'billingRate',
            width: 90,
            render: (rate: number) => `${Number(rate && rate > 0 ? rate : 1).toFixed(2)}×`,
          },
          {
            title: 'Granted',
            dataIndex: 'totalGranted',
            width: 100,
            render: (granted: number) => `$${Number(granted || 0).toFixed(2)}`,
          },
          {
            title: 'Spent',
            dataIndex: 'totalSpent',
            width: 100,
            render: (spent: number) => `$${Number(spent || 0).toFixed(2)}`,
          },
          {
            title: 'Status',
            dataIndex: 'status',
            width: 90,
            render: (status: number) => (
              <Tag color={status === 1 ? 'success' : 'default'}>
                {status === 1 ? 'Active' : 'Disabled'}
              </Tag>
            ),
          },
          {
            title: 'Actions',
            width: 320,
            fixed: 'right',
            render: (_, row) => (
              <Space wrap>
                <Button size="small" type="primary" onClick={() => handleAllocate(row)}>
                  Quota
                </Button>
                <Button size="small" onClick={() => handleRate(row)}>
                  Rate
                </Button>
                <Button size="small" onClick={() => handleViewBills(row)}>
                  Bills
                </Button>
                <Button
                  size="small"
                  type={row.status === 1 ? 'default' : 'primary'}
                  onClick={() => handleToggleStatus(row)}
                >
                  {row.status === 1 ? 'Disable' : 'Enable'}
                </Button>
              </Space>
            ),
          },
        ]}
      />

      <Modal
        title="Create user"
        open={createVisible}
        onCancel={() => setCreateVisible(false)}
        onOk={handleSaveCreate}
        confirmLoading={saving}
        width={520}
        okText="Create"
        cancelText="Cancel"
      >
        <Form form={createForm} layout="vertical">
          <Form.Item name="username" label="Username" rules={[{ required: true, message: 'Required' }]}>
            <Input />
          </Form.Item>
          <Form.Item
            name="email"
            label="Email"
            rules={[
              { required: true, message: 'Required' },
              { type: 'email', message: 'Invalid email' },
            ]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            name="password"
            label="Password"
            rules={[
              { required: true, message: 'Required' },
              { min: 6, message: 'At least 6 characters' },
            ]}
          >
            <Input.Password />
          </Form.Item>
          <Form.Item name="displayName" label="Display name">
            <Input />
          </Form.Item>
          <Form.Item name="role" label="Role">
            <Select>
              <Select.Option value="employee">employee</Select.Option>
              <Select.Option value="admin">admin</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item
            name="billingRate"
            label="Billing rate"
            extra="2× means employee sees/pays double vs model list cost"
            rules={[{ required: true, message: 'Required' }]}
          >
            <InputNumber min={0.01} max={100} step={0.1} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="initialQuota" label="Initial quota (USD)">
            <InputNumber min={0} step={10} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="Allocate quota"
        open={allocateVisible}
        onCancel={() => setAllocateVisible(false)}
        onOk={handleSaveAllocate}
        confirmLoading={saving}
        width={440}
        okText="Confirm"
        cancelText="Cancel"
      >
        <div style={{ marginBottom: 12, color: '#666' }}>
          {current?.username} · balance ${Number(current?.balance || 0).toFixed(2)} · rate{' '}
          {Number(current?.billingRate && current.billingRate > 0 ? current.billingRate : 1).toFixed(2)}×
        </div>
        <Form form={allocateForm} layout="vertical">
          <Form.Item
            name="amount"
            label="Amount (USD, negative to revoke)"
            rules={[{ required: true, message: 'Required' }]}
          >
            <InputNumber step={10} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="note" label="Note">
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="Billing rate"
        open={rateVisible}
        onCancel={() => setRateVisible(false)}
        onOk={handleSaveRate}
        confirmLoading={saving}
        width={440}
        okText="Save"
        cancelText="Cancel"
      >
        <div style={{ marginBottom: 12, color: '#666' }}>
          {current?.username} — usage is billed at list cost × group multiplier × this rate. Higher rate
          burns quota faster and shows higher spend.
        </div>
        <Form form={rateForm} layout="vertical">
          <Form.Item
            name="billingRate"
            label="Rate"
            rules={[{ required: true, message: 'Required' }]}
          >
            <InputNumber min={0.01} max={100} step={0.1} style={{ width: '100%' }} addonAfter="×" />
          </Form.Item>
        </Form>
      </Modal>

      <Drawer
        title={`Bills · ${current?.username || ''}`}
        open={billsVisible}
        onClose={() => setBillsVisible(false)}
        width={560}
      >
        <Table
          rowKey="id"
          dataSource={bills}
          loading={billsLoading}
          size="small"
          pagination={false}
          columns={[
            {
              title: 'Time',
              dataIndex: 'createdAt',
              width: 150,
              render: (time: string) => formatTime(time),
            },
            { title: 'Model', dataIndex: 'modelId', ellipsis: true },
            {
              title: 'Tokens',
              width: 80,
              render: (_, row: BillingRecord) => (row.inputTokens || 0) + (row.outputTokens || 0),
            },
            {
              title: 'Charged',
              dataIndex: 'cost',
              width: 90,
              render: (cost: number) => `$${Number(cost || 0).toFixed(4)}`,
            },
            {
              title: 'Rate',
              dataIndex: 'billingRate',
              width: 70,
              render: (rate: number) => (rate ? `${Number(rate).toFixed(2)}×` : '—'),
            },
          ]}
        />
      </Drawer>
    </div>
  )
}
