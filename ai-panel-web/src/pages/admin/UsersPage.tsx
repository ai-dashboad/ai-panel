import { useEffect, useState } from 'react'
import {
  Alert,
  Button,
  Checkbox,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  message,
} from 'antd'
import { CopyOutlined, PlusOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { adminApi, type AdminUser } from '@/api/admin'
import { useI18n } from '@/i18n/useI18n'
import { useUserStore } from '@/stores/user'
import '../../styles/resource-page.scss'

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
  const { t } = useI18n(['users', 'common'])
  const myId = useUserStore((s) => s.userInfo?.id)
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

  const [resetTarget, setResetTarget] = useState<AdminUser | null>(null)
  const [resetMfa, setResetMfa] = useState(false)
  const [resetResult, setResetResult] = useState<{ password: string; mfaReset: boolean } | null>(null)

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
      message.success(t('users.rateUpdated'))
      setRateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || t('users.rateUpdated'))
    } finally {
      setSaving(false)
    }
  }

  const handleSaveCreate = async () => {
    try {
      const values = await createForm.validateFields()
      if (!values.username || !values.email || values.password.length < 6) {
        message.warning(t('users.createWarn'))
        return
      }
      setSaving(true)
      await adminApi.createUser(values)
      message.success(t('users.created'))
      setCreateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || t('users.createWarn'))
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
      message.success(t('users.quotaUpdated'))
      setAllocateVisible(false)
      load()
    } catch (error: any) {
      message.error(error.message || t('users.quotaUpdated'))
    } finally {
      setSaving(false)
    }
  }

  const openReset = (row: AdminUser) => {
    setResetTarget(row)
    setResetMfa(false)
    setResetResult(null)
  }

  const closeReset = () => {
    setResetTarget(null)
    setResetResult(null) // the password is gone for good once the dialog closes
  }

  const handleReset = async () => {
    if (!resetTarget) return
    setSaving(true)
    try {
      const res = await adminApi.resetPassword(resetTarget.id, { resetMfa })
      setResetResult({ password: res.data.password, mfaReset: res.data.mfaReset })
    } catch (error: any) {
      message.error(error?.message || t('users.resetFailed'))
    } finally {
      setSaving(false)
    }
  }

  const copyTemp = async () => {
    if (!resetResult) return
    try {
      await navigator.clipboard.writeText(resetResult.password)
      message.success(t('users.resetCopied'))
    } catch {
      /* clipboard blocked (plain-http intranet): the password is selectable in the dialog */
    }
  }

  const handleToggleStatus = async (row: AdminUser) => {
    const newStatus = row.status === 1 ? 0 : 1
    try {
      await adminApi.setStatus(row.id, newStatus)
      message.success(newStatus === 1 ? t('users.userEnabled') : t('users.userDisabled'))
      load()
    } catch (error: any) {
      message.error(error.message || t('users.userDisabled'))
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
    <div className="resource-page admin-page">
      <div className="page-header">
        <div>
          <h1>{t('users.title')}</h1>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={handleCreate}>
          {t('users.add')}
        </Button>
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1280 }}
        columns={[
          { title: t('users.colUser'), dataIndex: 'username', width: 120 },
          { title: t('users.colEmail'), dataIndex: 'email', width: 160 },
          {
            title: t('users.colRole'),
            dataIndex: 'role',
            width: 100,
            render: (role: string) => (
              <Tag color={role === 'admin' ? 'red' : 'default'}>
                {role === 'admin' ? t('users.roleAdmin') : t('users.roleEmployee')}
              </Tag>
            ),
          },
          {
            title: t('users.colBalance'),
            dataIndex: 'balance',
            width: 110,
            render: (balance: number) => `$${Number(balance || 0).toFixed(2)}`,
          },
          {
            title: t('users.colRate'),
            dataIndex: 'billingRate',
            width: 90,
            render: (rate: number) => `${Number(rate && rate > 0 ? rate : 1).toFixed(2)}×`,
          },
          {
            title: t('users.colGranted'),
            dataIndex: 'totalGranted',
            width: 100,
            render: (granted: number) => `$${Number(granted || 0).toFixed(2)}`,
          },
          {
            title: t('users.colSpent'),
            dataIndex: 'totalSpent',
            width: 100,
            render: (spent: number) => `$${Number(spent || 0).toFixed(2)}`,
          },
          {
            title: t('users.colStatus'),
            dataIndex: 'status',
            width: 90,
            render: (status: number) => (
              <Tag color={status === 1 ? 'success' : 'default'}>
                {status === 1 ? t('users.enabled') : t('users.disabled')}
              </Tag>
            ),
          },
          {
            title: t('users.colActions'),
            width: 400,
            fixed: 'right',
            render: (_, row) => (
              <Space wrap>
                <Button size="small" type="primary" onClick={() => handleAllocate(row)}>
                  {t('users.allocate')}
                </Button>
                <Button size="small" onClick={() => handleRate(row)}>
                  {t('users.colRate')}
                </Button>
                <Button size="small" onClick={() => handleViewBills(row)}>
                  {t('users.history')}
                </Button>
                <Button
                  size="small"
                  data-testid={`reset-pw-${row.id}`}
                  disabled={row.id === myId}
                  title={row.id === myId ? t('users.resetSelf') : undefined}
                  onClick={() => openReset(row)}
                >
                  {t('users.resetPassword')}
                </Button>
                <Button
                  size="small"
                  type={row.status === 1 ? 'default' : 'primary'}
                  onClick={() => handleToggleStatus(row)}
                >
                  {row.status === 1 ? t('users.disable') : t('users.enable')}
                </Button>
              </Space>
            ),
          },
        ]}
      />

      <Modal
        title={t('users.create')}
        open={createVisible}
        onCancel={() => setCreateVisible(false)}
        onOk={handleSaveCreate}
        confirmLoading={saving}
        width={520}
        okText={t('users.create')}
        cancelText={t('users.cancel')}
      >
        <Form form={createForm} layout="vertical">
          <Form.Item name="username" label={t('users.username')} rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item
            name="email"
            label={t('users.email')}
            rules={[
              { required: true },
              { type: 'email' },
            ]}
          >
            <Input />
          </Form.Item>
          <Form.Item
            name="password"
            label={t('users.password')}
            rules={[
              { required: true },
              { min: 6 },
            ]}
          >
            <Input.Password />
          </Form.Item>
          <Form.Item name="displayName" label={t('users.displayName')}>
            <Input />
          </Form.Item>
          <Form.Item name="role" label={t('users.role')}>
            <Select>
              <Select.Option value="employee">{t('users.roleEmployee')}</Select.Option>
              <Select.Option value="admin">{t('users.roleAdmin')}</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item
            name="billingRate"
            label={t('users.billingRate')}
            rules={[{ required: true }]}
          >
            <InputNumber min={0.01} max={100} step={0.1} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="initialQuota" label={t('users.amount')}>
            <InputNumber min={0} step={10} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('users.allocate')}
        open={allocateVisible}
        onCancel={() => setAllocateVisible(false)}
        onOk={handleSaveAllocate}
        confirmLoading={saving}
        width={440}
        okText={t('users.confirm')}
        cancelText={t('users.cancel')}
      >
        <div style={{ marginBottom: 12, color: 'var(--dc-text-muted)' }}>
          {current?.username} · ${Number(current?.balance || 0).toFixed(2)} ·{' '}
          {Number(current?.billingRate && current.billingRate > 0 ? current.billingRate : 1).toFixed(2)}×
        </div>
        <Form form={allocateForm} layout="vertical">
          <Form.Item
            name="amount"
            label={t('users.amount')}
            rules={[{ required: true }]}
          >
            <InputNumber step={10} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="note" label={t('users.note')}>
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('users.billingRate')}
        open={rateVisible}
        onCancel={() => setRateVisible(false)}
        onOk={handleSaveRate}
        confirmLoading={saving}
        width={440}
        okText={t('users.confirm')}
        cancelText={t('users.cancel')}
      >
        <div style={{ marginBottom: 12, color: 'var(--dc-text-muted)' }}>{current?.username}</div>
        <Form form={rateForm} layout="vertical">
          <Form.Item
            name="billingRate"
            label={t('users.colRate')}
            rules={[{ required: true }]}
          >
            <InputNumber min={0.01} max={100} step={0.1} style={{ width: '100%' }} addonAfter="×" />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={t('users.resetTitle', { name: resetTarget?.username ?? '' })}
        open={!!resetTarget}
        onCancel={closeReset}
        maskClosable={!resetResult}
        destroyOnHidden
        width={480}
        footer={
          resetResult ? (
            <Button type="primary" onClick={closeReset} data-testid="reset-close">
              {t('users.resetClose')}
            </Button>
          ) : (
            <Space>
              <Button onClick={closeReset}>{t('users.cancel')}</Button>
              <Button type="primary" danger loading={saving} onClick={handleReset} data-testid="reset-confirm">
                {t('users.resetGenerate')}
              </Button>
            </Space>
          )
        }
      >
        {resetResult ? (
          <div data-testid="reset-result">
            <div style={{ marginBottom: 8, color: 'var(--dc-text-muted)' }}>{t('users.resetDoneTitle')}</div>
            <Input.Search
              readOnly
              value={resetResult.password}
              data-testid="reset-password-value"
              enterButton={<CopyOutlined />}
              onSearch={() => void copyTemp()}
              style={{ fontFamily: 'monospace' }}
            />
            <Alert style={{ marginTop: 12 }} type="warning" showIcon title={t('users.resetShownOnce')} />
            {resetResult.mfaReset && (
              <Alert style={{ marginTop: 12 }} type="info" showIcon title={t('users.resetMfaDone')} />
            )}
          </div>
        ) : (
          <div>
            <p style={{ color: 'var(--dc-text-muted)' }}>{t('users.resetIntro')}</p>
            <Checkbox checked={resetMfa} onChange={(e) => setResetMfa(e.target.checked)} data-testid="reset-mfa">
              {t('users.resetMfa')}
            </Checkbox>
          </div>
        )}
      </Modal>

      <Drawer
        title={`${t('users.history')} · ${current?.username || ''}`}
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
              title: t('users.colTime'),
              dataIndex: 'createdAt',
              width: 150,
              render: (time: string) => formatTime(time),
            },
            { title: t('users.colModel'), dataIndex: 'modelId', ellipsis: true },
            {
              title: t('users.colTokens'),
              width: 80,
              render: (_, row: BillingRecord) => (row.inputTokens || 0) + (row.outputTokens || 0),
            },
            {
              title: t('users.colCharged'),
              dataIndex: 'cost',
              width: 90,
              render: (cost: number) => `$${Number(cost || 0).toFixed(4)}`,
            },
            {
              title: t('users.colRate'),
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
