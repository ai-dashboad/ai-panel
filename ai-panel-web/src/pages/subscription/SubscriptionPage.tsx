import { useEffect, useMemo, useState } from 'react'
import {
  Button,
  Form,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  message,
} from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { subscriptionRequestApi } from '@/api/subscription-request'
import type {
  SubscriptionPlan,
  SubscriptionRequest,
  SubscriptionRequestStatus,
  WhoAmI,
} from '@/types/subscription-request'
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'

export default function SubscriptionPage() {
  const { t } = useI18n(['subscription', 'common'])
  const [activeTab, setActiveTab] = useState('mine')
  const [whoami, setWhoami] = useState<WhoAmI | null>(null)
  const [myRequests, setMyRequests] = useState<SubscriptionRequest[]>([])
  const [myLoading, setMyLoading] = useState(false)
  const [allRequests, setAllRequests] = useState<SubscriptionRequest[]>([])
  const [adminLoading, setAdminLoading] = useState(false)
  const [adminStatusFilter, setAdminStatusFilter] = useState('')
  const [plans, setPlans] = useState<SubscriptionPlan[]>([])
  const [plansLoading, setPlansLoading] = useState(false)
  const [createDialogVisible, setCreateDialogVisible] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [reviewDialogVisible, setReviewDialogVisible] = useState(false)
  const [reviewing, setReviewing] = useState(false)
  const [reviewHint, setReviewHint] = useState('')
  const [planDialogVisible, setPlanDialogVisible] = useState(false)
  const [planSaving, setPlanSaving] = useState(false)
  const [editingPlan, setEditingPlan] = useState<SubscriptionPlan | null>(null)
  const [createForm] = Form.useForm()
  const [reviewForm] = Form.useForm()
  const [planForm] = Form.useForm()
  const createService = Form.useWatch('service', createForm)

  useEffect(() => {
    loadWhoAmI()
    loadMyRequests()
    loadPlans()
  }, [])

  useEffect(() => {
    if (whoami?.isAdmin) {
      loadAllRequests()
    }
  }, [whoami])

  const enabledPlans = useMemo(() => plans.filter((p) => p.enabled), [plans])

  const plansForService = useMemo(() => {
    const svc = createService || 'claude'
    return enabledPlans.filter((p) => p.service === 'any' || p.service === '' || p.service === svc)
  }, [enabledPlans, createService])

  const loadWhoAmI = async () => {
    try {
      const res = await subscriptionRequestApi.whoami()
      setWhoami(res.data)
    } catch {
      setWhoami(null)
    }
  }

  const loadMyRequests = async () => {
    setMyLoading(true)
    try {
      const res = await subscriptionRequestApi.listMine()
      setMyRequests(res.data)
    } finally {
      setMyLoading(false)
    }
  }

  const loadAllRequests = async () => {
    setAdminLoading(true)
    try {
      const res = await subscriptionRequestApi.listAll(adminStatusFilter || undefined)
      setAllRequests(res.data)
    } finally {
      setAdminLoading(false)
    }
  }

  const loadPlans = async () => {
    setPlansLoading(true)
    try {
      const res = await subscriptionRequestApi.listPlans()
      setPlans(res.data || [])
    } finally {
      setPlansLoading(false)
    }
  }

  const openCreate = () => {
    createForm.setFieldsValue({
      email: '',
      service: 'claude',
      planCode: undefined,
      note: '',
    })
    setCreateDialogVisible(true)
  }

  const handleCreate = async () => {
    try {
      const values = await createForm.validateFields()
      if (!values.email || !values.service || !values.planCode) {
        message.error(t('subscription.emailRequired'))
        return
      }
      setSubmitting(true)
      await subscriptionRequestApi.create({
        email: values.email,
        service: values.service,
        planCode: values.planCode,
        note: values.note || undefined,
      })
      message.success(t('subscription.submitted'))
      setCreateDialogVisible(false)
      createForm.resetFields()
      await loadMyRequests()
    } catch (error: any) {
      if (error?.errorFields) return
      message.error(error.message || t('subscription.emailRequired'))
    } finally {
      setSubmitting(false)
    }
  }

  const handleCancel = async (row: SubscriptionRequest) => {
    Modal.confirm({
      title: t('subscription.cancelConfirm'),
      content: t('subscription.cancelContent'),
      okText: t('subscription.cancel'),
      okButtonProps: { danger: true },
      cancelText: t('common.cancel'),
      onOk: async () => {
        try {
          await subscriptionRequestApi.cancel(row.id)
          message.success(t('subscription.cancelled'))
          await loadMyRequests()
        } catch (error: any) {
          message.error(error.message || t('subscription.cancelled'))
        }
      },
    })
  }

  const openReview = (row: SubscriptionRequest, status: 'approved' | 'rejected') => {
    const plan = plans.find((p) => p.code === row.planCode)
    setReviewHint(
      status === 'approved' && plan
        ? t('subscription.approveCreditHint', { code: plan.code, usd: plan.creditUsd.toFixed(2) })
        : ''
    )
    reviewForm.setFieldsValue({
      requestId: row.id,
      status,
      adminNote: '',
    })
    setReviewDialogVisible(true)
  }

  const handleReview = async () => {
    try {
      const values = await reviewForm.validateFields()
      setReviewing(true)
      await subscriptionRequestApi.review(values.requestId, {
        status: values.status,
        adminNote: values.adminNote || undefined,
      })
      message.success(
        values.status === 'approved' ? t('subscription.approve') : t('subscription.reject')
      )
      setReviewDialogVisible(false)
      await loadAllRequests()
    } catch (error: any) {
      if (error?.errorFields) return
      message.error(error.message || t('subscription.reject'))
    } finally {
      setReviewing(false)
    }
  }

  const openPlanCreate = () => {
    setEditingPlan(null)
    planForm.setFieldsValue({
      code: '',
      name: '',
      service: 'any',
      creditUsd: 5,
      description: '',
      enabled: true,
    })
    setPlanDialogVisible(true)
  }

  const openPlanEdit = (row: SubscriptionPlan) => {
    setEditingPlan(row)
    planForm.setFieldsValue({
      code: row.code,
      name: row.name,
      service: row.service || 'any',
      creditUsd: row.creditUsd,
      description: row.description || '',
      enabled: row.enabled,
    })
    setPlanDialogVisible(true)
  }

  const handlePlanSave = async () => {
    try {
      const values = await planForm.validateFields()
      setPlanSaving(true)
      if (editingPlan) {
        await subscriptionRequestApi.updatePlan(editingPlan.id, {
          name: values.name,
          service: values.service,
          creditUsd: values.creditUsd,
          description: values.description || '',
          enabled: values.enabled,
        })
      } else {
        await subscriptionRequestApi.createPlan({
          code: values.code,
          name: values.name,
          service: values.service,
          creditUsd: values.creditUsd,
          description: values.description || '',
          enabled: values.enabled,
        })
      }
      message.success(t('subscription.planSaved'))
      setPlanDialogVisible(false)
      await loadPlans()
    } catch (error: any) {
      if (error?.errorFields) return
      message.error(error.message || t('subscription.planSaved'))
    } finally {
      setPlanSaving(false)
    }
  }

  const handlePlanDelete = (row: SubscriptionPlan) => {
    Modal.confirm({
      title: t('subscription.planDeleteConfirm'),
      okText: t('common.delete'),
      okButtonProps: { danger: true },
      cancelText: t('common.cancel'),
      onOk: async () => {
        try {
          await subscriptionRequestApi.deletePlan(row.id)
          message.success(t('subscription.planDeleted'))
          await loadPlans()
        } catch (error: any) {
          message.error(error.message || t('subscription.planDeleted'))
        }
      },
    })
  }

  const statusType = (
    status: SubscriptionRequestStatus
  ): 'default' | 'processing' | 'success' | 'error' | 'warning' => {
    const types: Record<
      SubscriptionRequestStatus,
      'default' | 'processing' | 'success' | 'error' | 'warning'
    > = {
      pending: 'processing',
      approved: 'success',
      rejected: 'error',
      cancelled: 'default',
    }
    return types[status] || 'default'
  }

  const statusLabel = (status: SubscriptionRequestStatus): string => {
    const keys: Record<SubscriptionRequestStatus, string> = {
      pending: 'subscription.statusPending',
      approved: 'subscription.statusApproved',
      rejected: 'subscription.statusRejected',
      cancelled: 'subscription.statusCancelled',
    }
    return keys[status] ? t(keys[status]) : status
  }

  const formatDate = (dateStr: string): string => {
    return dayjs(dateStr).format('YYYY-MM-DD HH:mm')
  }

  const planLabel = (code: string) => {
    if (!code) return '-'
    const p = plans.find((x) => x.code === code)
    return p ? `${p.name} (${p.code})` : code
  }

  const myColumns = [
    { title: t('subscription.colEmail'), dataIndex: 'email', width: 200 },
    {
      title: t('subscription.colService'),
      dataIndex: 'service',
      width: 100,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: t('subscription.colPlan'),
      dataIndex: 'planCode',
      width: 160,
      render: (v: string) => planLabel(v),
    },
    {
      title: t('subscription.colStatus'),
      dataIndex: 'status',
      width: 110,
      render: (v: SubscriptionRequestStatus) => <Tag color={statusType(v)}>{statusLabel(v)}</Tag>,
    },
    {
      title: t('subscription.colNote'),
      dataIndex: 'note',
      render: (v: string | null) => v || '-',
    },
    {
      title: t('subscription.colAdminNote'),
      dataIndex: 'adminNote',
      render: (v: string | null) => v || '-',
    },
    {
      title: t('subscription.colSubmitted'),
      dataIndex: 'createdAt',
      width: 160,
      render: (v: string) => formatDate(v),
    },
    {
      title: t('subscription.colActions'),
      width: 100,
      fixed: 'right' as const,
      render: (_: unknown, row: SubscriptionRequest) =>
        row.status === 'pending' ? (
          <Button size="small" danger type="link" onClick={() => handleCancel(row)}>
            {t('subscription.cancel')}
          </Button>
        ) : null,
    },
  ]

  const adminColumns = [
    {
      title: t('subscription.colEmployee'),
      dataIndex: 'username',
      width: 120,
      render: (v: string | null, row: SubscriptionRequest) =>
        v || t('subscription.userFallback', { id: row.userId }),
    },
    { title: t('subscription.colEmail'), dataIndex: 'email', width: 180 },
    {
      title: t('subscription.colService'),
      dataIndex: 'service',
      width: 100,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: t('subscription.colPlan'),
      dataIndex: 'planCode',
      width: 160,
      render: (v: string) => planLabel(v),
    },
    {
      title: t('subscription.colNote'),
      dataIndex: 'note',
      render: (v: string | null) => v || '-',
    },
    {
      title: t('subscription.colStatus'),
      dataIndex: 'status',
      width: 110,
      render: (v: SubscriptionRequestStatus) => <Tag color={statusType(v)}>{statusLabel(v)}</Tag>,
    },
    {
      title: t('subscription.colSubmitted'),
      dataIndex: 'createdAt',
      width: 160,
      render: (v: string) => formatDate(v),
    },
    {
      title: t('subscription.colActions'),
      width: 160,
      fixed: 'right' as const,
      render: (_: unknown, row: SubscriptionRequest) =>
        row.status === 'pending' ? (
          <Space>
            <Button
              size="small"
              type="link"
              style={{ color: 'var(--dc-positive)' }}
              onClick={() => openReview(row, 'approved')}
            >
              {t('subscription.approve')}
            </Button>
            <Button size="small" type="link" danger onClick={() => openReview(row, 'rejected')}>
              {t('subscription.reject')}
            </Button>
          </Space>
        ) : null,
    },
  ]

  const planColumns = [
    { title: t('subscription.planCode'), dataIndex: 'code', width: 120 },
    { title: t('subscription.planName'), dataIndex: 'name', width: 160 },
    {
      title: t('subscription.colService'),
      dataIndex: 'service',
      width: 100,
      render: (v: string) => <Tag>{v === 'any' || !v ? t('subscription.serviceAny') : v}</Tag>,
    },
    {
      title: t('subscription.colCredit'),
      dataIndex: 'creditUsd',
      width: 120,
      render: (v: number) => `$${Number(v).toFixed(2)}`,
    },
    {
      title: t('subscription.planEnabled'),
      dataIndex: 'enabled',
      width: 90,
      render: (v: boolean) => (v ? <Tag color="success">ON</Tag> : <Tag>OFF</Tag>),
    },
    {
      title: t('subscription.planDesc'),
      dataIndex: 'description',
      render: (v: string) => v || '-',
    },
    {
      title: t('subscription.colActions'),
      width: 140,
      fixed: 'right' as const,
      render: (_: unknown, row: SubscriptionPlan) => (
        <Space>
          <Button size="small" type="link" onClick={() => openPlanEdit(row)}>
            {t('common.edit')}
          </Button>
          <Button size="small" type="link" danger onClick={() => handlePlanDelete(row)}>
            {t('common.delete')}
          </Button>
        </Space>
      ),
    },
  ]

  const tabItems = [
    {
      key: 'mine',
      label: t('subscription.tabMine'),
      children: (
        <Table
          rowKey="id"
          loading={myLoading}
          dataSource={myRequests}
          columns={myColumns}
          pagination={{ pageSize: 10 }}
          scroll={{ x: 1100 }}
        />
      ),
    },
  ]

  if (whoami?.isAdmin) {
    tabItems.push(
      {
        key: 'admin',
        label: t('subscription.tabAdmin'),
        children: (
          <>
            <div style={{ marginBottom: 16 }}>
              <Select
                placeholder={t('subscription.colStatus')}
                allowClear
                value={adminStatusFilter || undefined}
                onChange={(v) => {
                  setAdminStatusFilter(v || '')
                  setTimeout(loadAllRequests, 0)
                }}
                style={{ width: 150 }}
              >
                <Select.Option value="pending">{t('subscription.statusPending')}</Select.Option>
                <Select.Option value="approved">{t('subscription.statusApproved')}</Select.Option>
                <Select.Option value="rejected">{t('subscription.statusRejected')}</Select.Option>
                <Select.Option value="cancelled">{t('subscription.statusCancelled')}</Select.Option>
              </Select>
            </div>
            <Table
              rowKey="id"
              loading={adminLoading}
              dataSource={allRequests}
              columns={adminColumns}
              pagination={{ pageSize: 10 }}
              scroll={{ x: 1200 }}
            />
          </>
        ),
      },
      {
        key: 'plans',
        label: t('subscription.tabPlans'),
        children: (
          <>
            <div
              style={{
                marginBottom: 16,
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'flex-start',
                gap: 12,
              }}
            >
              <p className="subtitle" style={{ margin: 0, flex: 1, minWidth: 0 }}>
                {t('subscription.plansSubtitle')}
              </p>
              <Button type="primary" icon={<PlusOutlined />} onClick={openPlanCreate} style={{ flexShrink: 0 }}>
                {t('subscription.planCreate')}
              </Button>
            </div>
            <Table
              rowKey="id"
              loading={plansLoading}
              dataSource={plans}
              columns={planColumns}
              pagination={{ pageSize: 10 }}
              scroll={{ x: 1000 }}
            />
          </>
        ),
      }
    )
  }

  return (
    <div className="resource-page admin-page">
      <div className="page-header">
        <div>
          <h1>{t('subscription.title')}</h1>
          <p className="subtitle">{t('subscription.subtitle')}</p>
        </div>
        <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
          {t('subscription.submit')}
        </Button>
      </div>

      <Tabs activeKey={activeTab} onChange={setActiveTab} items={tabItems} />

      <Modal
        title={t('subscription.submit')}
        open={createDialogVisible}
        onCancel={() => setCreateDialogVisible(false)}
        onOk={handleCreate}
        confirmLoading={submitting}
        okText={t('subscription.submit')}
        cancelText={t('subscription.cancel')}
        width={480}
      >
        <Form form={createForm} layout="vertical" initialValues={{ service: 'claude' }}>
          <Form.Item
            name="email"
            label={t('subscription.colEmail')}
            rules={[
              { required: true, message: t('subscription.emailRequired') },
              { type: 'email' },
            ]}
          >
            <Input placeholder="you@company.com" />
          </Form.Item>
          <Form.Item
            name="service"
            label={t('subscription.colService')}
            rules={[{ required: true, message: t('subscription.emailRequired') }]}
          >
            <Select
              onChange={() => {
                createForm.setFieldValue('planCode', undefined)
              }}
            >
              <Select.Option value="claude">Claude</Select.Option>
              <Select.Option value="chatgpt">ChatGPT</Select.Option>
              <Select.Option value="other">{t('subscription.serviceOther')}</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item
            name="planCode"
            label={t('subscription.colPlan')}
            rules={[{ required: true, message: t('subscription.planRequired') }]}
            extra={plansForService.length === 0 ? t('subscription.noPlans') : undefined}
          >
            <Select
              placeholder={t('subscription.planRequired')}
              disabled={plansForService.length === 0}
              options={plansForService.map((p) => ({
                value: p.code,
                label: `${p.name} — $${p.creditUsd.toFixed(2)}`,
              }))}
            />
          </Form.Item>
          <Form.Item name="note" label={t('subscription.colNote')}>
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={
          reviewForm.getFieldValue('status') === 'approved'
            ? t('subscription.approve')
            : t('subscription.reject')
        }
        open={reviewDialogVisible}
        onCancel={() => setReviewDialogVisible(false)}
        onOk={handleReview}
        confirmLoading={reviewing}
        okText={t('common.confirm')}
        cancelText={t('subscription.cancel')}
        width={480}
      >
        {reviewHint ? <p style={{ marginBottom: 12 }}>{reviewHint}</p> : null}
        <Form form={reviewForm} layout="vertical">
          <Form.Item name="requestId" hidden>
            <Input />
          </Form.Item>
          <Form.Item name="status" hidden>
            <Input />
          </Form.Item>
          <Form.Item name="adminNote" label={t('subscription.colAdminNote')}>
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={editingPlan ? t('common.edit') : t('subscription.planCreate')}
        open={planDialogVisible}
        onCancel={() => setPlanDialogVisible(false)}
        onOk={handlePlanSave}
        confirmLoading={planSaving}
        okText={t('common.save')}
        cancelText={t('common.cancel')}
        width={480}
      >
        <Form form={planForm} layout="vertical">
          <Form.Item
            name="code"
            label={t('subscription.planCode')}
            rules={[{ required: !editingPlan, message: t('subscription.planCode') }]}
          >
            <Input disabled={!!editingPlan} placeholder="team-seat" />
          </Form.Item>
          <Form.Item
            name="name"
            label={t('subscription.planName')}
            rules={[{ required: true, message: t('subscription.planName') }]}
          >
            <Input />
          </Form.Item>
          <Form.Item name="service" label={t('subscription.colService')} initialValue="any">
            <Select>
              <Select.Option value="any">{t('subscription.serviceAny')}</Select.Option>
              <Select.Option value="claude">Claude</Select.Option>
              <Select.Option value="chatgpt">ChatGPT</Select.Option>
              <Select.Option value="other">{t('subscription.serviceOther')}</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item
            name="creditUsd"
            label={t('subscription.colCredit')}
            rules={[{ required: true, message: t('subscription.colCredit') }]}
          >
            <InputNumber min={0} step={0.5} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="description" label={t('subscription.planDesc')}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="enabled" label={t('subscription.planEnabled')} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
