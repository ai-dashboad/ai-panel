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
    })
    setCreateVisible(true)
  }

  const handleSaveCreate = async () => {
    try {
      const values = await createForm.validateFields()
      if (!values.username || !values.email || values.password.length < 6) {
        message.warning('用户名、邮箱必填，密码至少 6 位')
        return
      }
      setSaving(true)
      await adminApi.createUser(values)
      message.success('用户已创建')
      setCreateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || '创建失败')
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
      message.success('配额已更新')
      setAllocateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || '分配失败')
    } finally {
      setSaving(false)
    }
  }

  const handleToggleStatus = async (row: AdminUser) => {
    const newStatus = row.status === 1 ? 0 : 1
    try {
      await adminApi.setStatus(row.id, newStatus)
      message.success(`用户已${newStatus === 1 ? '启用' : '禁用'}`)
      load()
    } catch (error: any) {
      message.error(error.message || '更新失败')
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
          <h1 style={{ margin: 0, fontSize: 24 }}>用户与配额</h1>
          <Text type="secondary">创建员工并从模型池分配配额</Text>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={handleCreate}>
          添加用户
        </Button>
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1200 }}
        columns={[
          { title: '用户名', dataIndex: 'username', width: 120 },
          { title: '邮箱', dataIndex: 'email', width: 160 },
          {
            title: '角色',
            dataIndex: 'role',
            width: 120,
            render: (role: string) => (
              <Tag color={role === 'admin' ? 'red' : 'default'}>{role}</Tag>
            ),
          },
          {
            title: '已分配余额',
            dataIndex: 'balance',
            width: 140,
            render: (balance: number) => `$${Number(balance || 0).toFixed(2)}`,
          },
          {
            title: '已授予',
            dataIndex: 'totalGranted',
            width: 110,
            render: (granted: number) => `$${Number(granted || 0).toFixed(2)}`,
          },
          {
            title: '已消费',
            dataIndex: 'totalSpent',
            width: 110,
            render: (spent: number) => `$${Number(spent || 0).toFixed(2)}`,
          },
          {
            title: '状态',
            dataIndex: 'status',
            width: 100,
            render: (status: number) => (
              <Tag color={status === 1 ? 'success' : 'default'}>
                {status === 1 ? '活跃' : '禁用'}
              </Tag>
            ),
          },
          {
            title: '操作',
            width: 260,
            fixed: 'right',
            render: (_, row) => (
              <Space>
                <Button size="small" type="primary" onClick={() => handleAllocate(row)}>
                  添加配额
                </Button>
                <Button size="small" onClick={() => handleViewBills(row)}>
                  账单
                </Button>
                <Button
                  size="small"
                  type={row.status === 1 ? 'default' : 'primary'}
                  onClick={() => handleToggleStatus(row)}
                >
                  {row.status === 1 ? '禁用' : '启用'}
                </Button>
              </Space>
            ),
          },
        ]}
      />

      {/* Create User Modal */}
      <Modal
        title="创建用户"
        open={createVisible}
        onCancel={() => setCreateVisible(false)}
        onOk={handleSaveCreate}
        confirmLoading={saving}
        width={520}
        okText="创建"
        cancelText="取消"
      >
        <Form form={createForm} layout="vertical">
          <Form.Item name="username" label="用户名" rules={[{ required: true, message: '请输入用户名' }]}>
            <Input />
          </Form.Item>
          <Form.Item
            name="email"
            label="邮箱"
            rules={[
              { required: true, message: '请输入邮箱' },
              { type: 'email', message: '请输入有效邮箱' },
            ]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            name="password"
            label="密码"
            rules={[
              { required: true, message: '请输入密码' },
              { min: 6, message: '密码至少 6 位' },
            ]}
          >
            <Input.Password />
          </Form.Item>
          <Form.Item name="displayName" label="显示名称">
            <Input />
          </Form.Item>
          <Form.Item name="role" label="角色">
            <Select>
              <Select.Option value="employee">employee</Select.Option>
              <Select.Option value="admin">admin</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item name="initialQuota" label="初始配额 (USD)">
            <InputNumber min={0} step={10} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      {/* Allocate Modal */}
      <Modal
        title="分配配额"
        open={allocateVisible}
        onCancel={() => setAllocateVisible(false)}
        onOk={handleSaveAllocate}
        confirmLoading={saving}
        width={440}
        okText="确认"
        cancelText="取消"
      >
        <div style={{ marginBottom: 12, color: '#666' }}>
          {current?.username} · 当前 ${Number(current?.balance || 0).toFixed(2)}
        </div>
        <Form form={allocateForm} layout="vertical">
          <Form.Item
            name="amount"
            label="金额 (USD，负数表示回收)"
            rules={[{ required: true, message: '请输入金额' }]}
          >
            <InputNumber step={10} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="note" label="备注">
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      {/* Bills Drawer */}
      <Drawer
        title={`账单 · ${current?.username || ''}`}
        open={billsVisible}
        onClose={() => setBillsVisible(false)}
        width={520}
      >
        <Table
          rowKey="id"
          dataSource={bills}
          loading={billsLoading}
          size="small"
          pagination={false}
          columns={[
            {
              title: '时间',
              dataIndex: 'createdAt',
              width: 160,
              render: (time: string) => formatTime(time),
            },
            { title: '模型', dataIndex: 'modelId' },
            {
              title: 'Tokens',
              width: 100,
              render: (_, row: BillingRecord) => (row.inputTokens || 0) + (row.outputTokens || 0),
            },
            {
              title: '费用',
              dataIndex: 'cost',
              width: 90,
              render: (cost: number) => `$${Number(cost || 0).toFixed(4)}`,
            },
          ]}
        />
      </Drawer>
    </div>
  )
}
