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

export default function SubscriptionPage() {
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
        message.error('Email and service are required')
        return
      }
      setSubmitting(true)
      await subscriptionRequestApi.create({
        email: values.email,
        service: values.service,
        note: values.note || undefined,
      })
      message.success('Request submitted')
      setCreateDialogVisible(false)
      createForm.resetFields()
      await loadMyRequests()
    } catch (error: any) {
      message.error(error.message || 'Failed to submit request')
    } finally {
      setSubmitting(false)
    }
  }

  const handleCancel = async (row: SubscriptionRequest) => {
    Modal.confirm({
      title: 'Confirm Cancel',
      content: `Cancel your ${row.service} request?`,
      okText: 'Cancel Request',
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await subscriptionRequestApi.cancel(row.id)
          message.success('Request cancelled')
          await loadMyRequests()
        } catch (error: any) {
          message.error(error.message || 'Failed to cancel request')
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
        values.status === 'approved' ? 'Request approved' : 'Request rejected'
      )
      setReviewDialogVisible(false)
      await loadAllRequests()
    } catch (error: any) {
      message.error(error.message || 'Failed to review request')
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

  const formatDate = (dateStr: string): string => {
    return dayjs(dateStr).format('YYYY-MM-DD HH:mm')
  }

  const myColumns = [
    { title: 'Email', dataIndex: 'email', width: 200 },
    {
      title: 'Service',
      dataIndex: 'service',
      width: 120,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: 'Note',
      dataIndex: 'note',
      render: (v: string | null) => v || '-',
    },
    {
      title: 'Status',
      dataIndex: 'status',
      width: 120,
      render: (v: SubscriptionRequestStatus) => <Tag color={statusType(v)}>{v}</Tag>,
    },
    {
      title: 'Admin Note',
      dataIndex: 'adminNote',
      render: (v: string | null) => v || '-',
    },
    {
      title: 'Submitted',
      dataIndex: 'createdAt',
      width: 170,
      render: (v: string) => formatDate(v),
    },
    {
      title: 'Actions',
      width: 100,
      fixed: 'right' as const,
      render: (_: any, row: SubscriptionRequest) =>
        row.status === 'pending' ? (
          <Button size="small" danger type="link" onClick={() => handleCancel(row)}>
            Cancel
          </Button>
        ) : null,
    },
  ]

  const adminColumns = [
    {
      title: 'Employee',
      dataIndex: 'username',
      width: 140,
      render: (v: string | null, row: SubscriptionRequest) => v || `user #${row.userId}`,
    },
    { title: 'Email', dataIndex: 'email', width: 200 },
    {
      title: 'Service',
      dataIndex: 'service',
      width: 120,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: 'Note',
      dataIndex: 'note',
      render: (v: string | null) => v || '-',
    },
    {
      title: 'Status',
      dataIndex: 'status',
      width: 120,
      render: (v: SubscriptionRequestStatus) => <Tag color={statusType(v)}>{v}</Tag>,
    },
    {
      title: 'Submitted',
      dataIndex: 'createdAt',
      width: 170,
      render: (v: string) => formatDate(v),
    },
    {
      title: 'Actions',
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
              Approve
            </Button>
            <Button
              size="small"
              type="link"
              danger
              onClick={() => openReview(row, 'rejected')}
            >
              Reject
            </Button>
          </Space>
        ) : null,
    },
  ]

  const tabItems = [
    {
      key: 'mine',
      label: 'My Requests',
      children: (
        <Table
          rowKey="id"
          loading={myLoading}
          dataSource={myRequests}
          columns={myColumns}
          pagination={{ pageSize: 10 }}
        />
      ),
    },
  ]

  if (whoami?.isAdmin) {
    tabItems.push({
      key: 'admin',
      label: 'Admin Review',
      children: (
        <>
          <div style={{ marginBottom: 16 }}>
            <Select
              placeholder="Status"
              allowClear
              value={adminStatusFilter || undefined}
              onChange={(v) => {
                setAdminStatusFilter(v || '')
                setTimeout(loadAllRequests, 0)
              }}
              style={{ width: 150 }}
            >
              <Select.Option value="pending">Pending</Select.Option>
              <Select.Option value="approved">Approved</Select.Option>
              <Select.Option value="rejected">Rejected</Select.Option>
              <Select.Option value="cancelled">Cancelled</Select.Option>
            </Select>
          </div>
          <Table
            rowKey="id"
            loading={adminLoading}
            dataSource={allRequests}
            columns={adminColumns}
            pagination={{ pageSize: 10 }}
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
        <h1 style={{ margin: 0, fontSize: 24 }}>Subscription Requests</h1>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setCreateDialogVisible(true)}
        >
          New Request
        </Button>
      </div>

      <Tabs activeKey={activeTab} onChange={setActiveTab} items={tabItems} />

      <Modal
        title="Request a Subscription"
        open={createDialogVisible}
        onCancel={() => setCreateDialogVisible(false)}
        onOk={handleCreate}
        confirmLoading={submitting}
        okText="Submit"
        cancelText="Cancel"
        width={480}
      >
        <Form
          form={createForm}
          layout="vertical"
          initialValues={{ service: 'claude' }}
        >
          <Form.Item
            name="email"
            label="Email"
            rules={[
              { required: true, message: 'Email is required' },
              { type: 'email', message: 'Invalid email' },
            ]}
          >
            <Input placeholder="you@company.com" />
          </Form.Item>
          <Form.Item
            name="service"
            label="Service"
            rules={[{ required: true, message: 'Service is required' }]}
          >
            <Select>
              <Select.Option value="claude">Claude</Select.Option>
              <Select.Option value="chatgpt">ChatGPT</Select.Option>
              <Select.Option value="other">Other</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item name="note" label="Note">
            <Input.TextArea rows={3} placeholder="Optional context for the admin" />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={
          reviewForm.getFieldValue('status') === 'approved'
            ? 'Approve Request'
            : 'Reject Request'
        }
        open={reviewDialogVisible}
        onCancel={() => setReviewDialogVisible(false)}
        onOk={handleReview}
        confirmLoading={reviewing}
        okText="Confirm"
        cancelText="Cancel"
        width={480}
      >
        <Form form={reviewForm} layout="vertical">
          <Form.Item name="requestId" hidden>
            <Input />
          </Form.Item>
          <Form.Item name="status" hidden>
            <Input />
          </Form.Item>
          <Form.Item name="adminNote" label="Admin Note">
            <Input.TextArea rows={3} placeholder="Optional note visible to the employee" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
