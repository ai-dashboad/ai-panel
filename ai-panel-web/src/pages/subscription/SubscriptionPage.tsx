import { useEffect, useState } from 'react'
import {
  Button,
  Form,
  Input,
  Modal,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
  message,
} from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { subscriptionRequestApi } from '@/api/subscription-request'
import type {
  SubscriptionRequest,
  SubscriptionRequestStatus,
  WhoAmI,
} from '@/types/subscription-request'
import { useI18n } from '@/i18n/useI18n'

export default function SubscriptionPage() {
  const { t } = useI18n(['subscription', 'common'])
  const [activeTab, setActiveTab] = useState('mine')
  const [whoami, setWhoami] = useState<WhoAmI | null>(null)
  const [myRequests, setMyRequests] = useState<SubscriptionRequest[]>([])
  const [myLoading, setMyLoading] = useState(false)
  const [allRequests, setAllRequests] = useState<SubscriptionRequest[]>([])
  const [adminLoading, setAdminLoading] = useState(false)
  const [adminStatusFilter, setAdminStatusFilter] = useState('')
  const [createDialogVisible, setCreateDialogVisible] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [reviewDialogVisible, setReviewDialogVisible] = useState(false)
  const [reviewing, setReviewing] = useState(false)
  const [createForm] = Form.useForm()
  const [reviewForm] = Form.useForm()

  useEffect(() => {
    loadWhoAmI()
    loadMyRequests()
  }, [])

  useEffect(() => {
    if (whoami?.isAdmin) {
      loadAllRequests()
    }
  }, [whoami])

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

  const handleCreate = async () => {
    try {
      const values = await createForm.validateFields()
      if (!values.email || !values.service) {
        message.error(t('subscription.emailRequired'))
        return
      }
      setSubmitting(true)
      await subscriptionRequestApi.create({
        email: values.email,
        service: values.service,
        note: values.note || undefined,
      })
      message.success(t('subscription.submitted'))
      setCreateDialogVisible(false)
      createForm.resetFields()
      await loadMyRequests()
    } catch (error: any) {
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
      message.error(error.message || t('subscription.reject'))
    } finally {
      setReviewing(false)
    }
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

  const myColumns = [
    { title: t('subscription.colEmail'), dataIndex: 'email', width: 200 },
    {
      title: t('subscription.colService'),
      dataIndex: 'service',
      width: 120,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: t('subscription.colStatus'),
      dataIndex: 'status',
      width: 120,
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
      width: 170,
      render: (v: string) => formatDate(v),
    },
    {
      title: t('subscription.colActions'),
      width: 100,
      fixed: 'right' as const,
      render: (_: any, row: SubscriptionRequest) =>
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
      width: 140,
      render: (v: string | null, row: SubscriptionRequest) => v || t('subscription.userFallback', { id: row.userId }),
    },
    { title: t('subscription.colEmail'), dataIndex: 'email', width: 200 },
    {
      title: t('subscription.colService'),
      dataIndex: 'service',
      width: 120,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: t('subscription.colNote'),
      dataIndex: 'note',
      render: (v: string | null) => v || '-',
    },
    {
      title: t('subscription.colStatus'),
      dataIndex: 'status',
      width: 120,
      render: (v: SubscriptionRequestStatus) => <Tag color={statusType(v)}>{statusLabel(v)}</Tag>,
    },
    {
      title: t('subscription.colSubmitted'),
      dataIndex: 'createdAt',
      width: 170,
      render: (v: string) => formatDate(v),
    },
    {
      title: t('subscription.colActions'),
      width: 160,
      fixed: 'right' as const,
      render: (_: any, row: SubscriptionRequest) =>
        row.status === 'pending' ? (
          <Space>
            <Button
              size="small"
              type="link"
              style={{ color: '#10b981' }}
              onClick={() => openReview(row, 'approved')}
            >
              {t('subscription.approve')}
            </Button>
            <Button
              size="small"
              type="link"
              danger
              onClick={() => openReview(row, 'rejected')}
            >
              {t('subscription.reject')}
            </Button>
          </Space>
        ) : null,
    },
  ]

  const tabItems = [
    {
      key: 'mine',
      label: t('subscription.title'),
      children: (
        <Table
          rowKey="id"
          loading={myLoading}
          dataSource={myRequests}
          columns={myColumns}
          pagination={{ pageSize: 10 }}
          locale={{ emptyText: t('common.noData') }}
        />
      ),
    },
  ]

  if (whoami?.isAdmin) {
    tabItems.push({
      key: 'admin',
      label: t('subscription.approve'),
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
            locale={{ emptyText: t('common.noData') }}
          />
        </>
      ),
    })
  }

  return (
    <div style={{ padding: 20 }}>
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          marginBottom: 20,
        }}
      >
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>{t('subscription.title')}</h1>
          <div style={{ color: '#888', marginTop: 4 }}>{t('subscription.subtitle')}</div>
        </div>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setCreateDialogVisible(true)}
        >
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
        <Form
          form={createForm}
          layout="vertical"
          initialValues={{ service: 'claude' }}
        >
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
            <Select>
              <Select.Option value="claude">Claude</Select.Option>
              <Select.Option value="chatgpt">ChatGPT</Select.Option>
              <Select.Option value="other">{t('subscription.serviceOther')}</Select.Option>
            </Select>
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
    </div>
  )
}
