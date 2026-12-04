import { useEffect, useState } from 'react'
import {
  Button,
  Descriptions,
  Input,
  Modal,
  Pagination,
  Select,
  Space,
  Table,
  Tag,
  Timeline,
  Typography,
  message,
} from 'antd'
import { SearchOutlined, ReloadOutlined, EyeOutlined, CloseOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { deliveryApi } from '@/api/delivery'
import type { ExternalOrder, DeliveryLog, PlatformConfig } from '@/types/delivery'

const { Text } = Typography

export default function OrdersPage() {
  const [rows, setRows] = useState<ExternalOrder[]>([])
  const [platforms, setPlatforms] = useState<PlatformConfig[]>([])
  const [loading, setLoading] = useState(false)
  const [retryingAll, setRetryingAll] = useState(false)
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [pageSize, setPageSize] = useState(20)
  const [filterPlatform, setFilterPlatform] = useState<string | undefined>(undefined)
  const [filterStatus, setFilterStatus] = useState<string | undefined>(undefined)
  const [keyword, setKeyword] = useState('')

  const [detailVisible, setDetailVisible] = useState(false)
  const [currentOrder, setCurrentOrder] = useState<ExternalOrder | null>(null)
  const [orderLogs, setOrderLogs] = useState<DeliveryLog[]>([])
  const [logsLoading, setLogsLoading] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      const res = await deliveryApi.listOrders({
        pageNum,
        pageSize,
        platform: filterPlatform,
        status: filterStatus,
        keyword: keyword || undefined,
      })
      setRows(res.data.list || [])
      setTotal(res.data.total || 0)
    } finally {
      setLoading(false)
    }
  }

  const loadPlatforms = async () => {
    try {
      const res = await deliveryApi.listPlatforms()
      setPlatforms(res.data || [])
    } catch (error) {
      console.error('Failed to load platforms:', error)
    }
  }

  useEffect(() => {
    loadPlatforms()
  }, [])

  useEffect(() => {
    load()
  }, [pageNum, pageSize, filterPlatform, filterStatus])

  const handleSearch = () => {
    setPageNum(1)
    load()
  }

  const handleRetryAll = async () => {
    Modal.confirm({
      title: '确认批量重试',
      content: '这将重试所有失败的订单。确定继续吗？',
      okText: '确定',
      cancelText: '取消',
      onOk: async () => {
        setRetryingAll(true)
        try {
          const count = await deliveryApi.retryFailedOrders(3)
          message.success(`已重试 ${count} 个订单`)
          load()
        } catch (error: any) {
          message.error(error.message || '重试失败')
        } finally {
          setRetryingAll(false)
        }
      },
    })
  }

  const handleViewDetail = async (order: ExternalOrder) => {
    setCurrentOrder(order)
    setDetailVisible(true)
    setLogsLoading(true)
    try {
      const res = await deliveryApi.getOrderLogs(order.id)
      setOrderLogs(res.data || [])
    } catch (error) {
      console.error('Failed to load logs:', error)
      setOrderLogs([])
    } finally {
      setLogsLoading(false)
    }
  }

  const handleRetry = async (order: ExternalOrder) => {
    try {
      await deliveryApi.retryOrder(order.id)
      message.success('订单重试已发起')
      load()
    } catch (error: any) {
      message.error(error.message || '重试失败')
    }
  }

  const handleCancel = async (order: ExternalOrder) => {
    Modal.confirm({
      title: '确认取消',
      content: `确定要取消订单"${order.externalOrderId}"吗？`,
      okText: '取消订单',
      okType: 'danger',
      cancelText: '返回',
      onOk: async () => {
        try {
          await deliveryApi.cancelOrder(order.id)
          message.success('订单已取消')
          load()
        } catch (error: any) {
          message.error(error.message || '取消失败')
        }
      },
    })
  }

  const getStatusColor = (
    status: string
  ): 'processing' | 'success' | 'warning' | 'default' | 'error' => {
    const colorMap: Record<string, 'processing' | 'success' | 'warning' | 'default' | 'error'> = {
      pending: 'warning',
      processing: 'processing',
      delivered: 'success',
      failed: 'error',
      cancelled: 'default',
    }
    return colorMap[status] || 'default'
  }

  const formatDate = (dateStr: string) => {
    return dayjs(dateStr).format('YYYY-MM-DD HH:mm:ss')
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>外部订单</h1>
        </div>
        <Button type="primary" icon={<ReloadOutlined />} loading={retryingAll} onClick={handleRetryAll}>
          批量重试失败订单
        </Button>
      </div>

      <div style={{ display: 'flex', gap: 10, marginBottom: 20 }}>
        <Select
          placeholder="平台"
          allowClear
          style={{ width: 150 }}
          value={filterPlatform}
          onChange={setFilterPlatform}
        >
          {platforms.map((p) => (
            <Select.Option key={p.platform} value={p.platform}>
              {p.name}
            </Select.Option>
          ))}
        </Select>
        <Select
          placeholder="状态"
          allowClear
          style={{ width: 130 }}
          value={filterStatus}
          onChange={setFilterStatus}
        >
          <Select.Option value="pending">待处理</Select.Option>
          <Select.Option value="processing">处理中</Select.Option>
          <Select.Option value="delivered">已交付</Select.Option>
          <Select.Option value="failed">失败</Select.Option>
          <Select.Option value="cancelled">已取消</Select.Option>
        </Select>
        <Input
          placeholder="搜索订单 ID、买家..."
          style={{ width: 250 }}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onPressEnter={handleSearch}
          suffix={
            <SearchOutlined
              style={{ cursor: 'pointer' }}
              onClick={handleSearch}
            />
          }
        />
      </div>

      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        pagination={false}
        scroll={{ x: 1200 }}
        columns={[
          { title: '订单 ID', dataIndex: 'externalOrderId', width: 150 },
          {
            title: '平台',
            dataIndex: 'platform',
            width: 100,
            render: (platform: string) => <Tag>{platform}</Tag>,
          },
          { title: 'SKU', dataIndex: 'sku', width: 130 },
          { title: '买家', dataIndex: 'buyerNick', width: 120 },
          {
            title: '金额',
            dataIndex: 'amount',
            width: 100,
            render: (amount: number | null) => (amount ? `¥${amount}` : '-'),
          },
          {
            title: '状态',
            dataIndex: 'status',
            width: 120,
            render: (status: string) => <Tag color={getStatusColor(status)}>{status}</Tag>,
          },
          {
            title: '重试次数',
            dataIndex: 'retryCount',
            width: 80,
            align: 'center',
          },
          {
            title: '交付时间',
            dataIndex: 'deliveryTime',
            width: 170,
            render: (time: string | null) => (time ? formatDate(time) : '-'),
          },
          {
            title: '创建时间',
            dataIndex: 'createdAt',
            width: 170,
            render: (time: string) => formatDate(time),
          },
          {
            title: '操作',
            width: 200,
            fixed: 'right',
            render: (_, row) => (
              <Space>
                <Button
                  type="link"
                  size="small"
                  icon={<EyeOutlined />}
                  onClick={() => handleViewDetail(row)}
                />
                {row.status === 'failed' && (
                  <Button
                    type="link"
                    size="small"
                    onClick={() => handleRetry(row)}
                  >
                    重试
                  </Button>
                )}
                {row.status !== 'delivered' && row.status !== 'cancelled' && (
                  <Button
                    type="link"
                    size="small"
                    danger
                    icon={<CloseOutlined />}
                    onClick={() => handleCancel(row)}
                  />
                )}
              </Space>
            ),
          },
        ]}
      />

      <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 20 }}>
        <Pagination
          current={pageNum}
          pageSize={pageSize}
          total={total}
          showSizeChanger
          showQuickJumper
          pageSizeOptions={[10, 20, 50, 100]}
          showTotal={(total) => `共 ${total} 条`}
          onChange={(page, size) => {
            setPageNum(page)
            setPageSize(size)
          }}
        />
      </div>

      <Modal
        title="订单详情"
        open={detailVisible}
        onCancel={() => setDetailVisible(false)}
        footer={null}
        width={700}
      >
        {currentOrder && (
          <>
            <Descriptions bordered column={2}>
              <Descriptions.Item label="订单 ID" span={2}>
                {currentOrder.externalOrderId}
              </Descriptions.Item>
              <Descriptions.Item label="平台">{currentOrder.platform}</Descriptions.Item>
              <Descriptions.Item label="SKU">{currentOrder.sku}</Descriptions.Item>
              <Descriptions.Item label="状态">
                <Tag color={getStatusColor(currentOrder.status)}>{currentOrder.status}</Tag>
              </Descriptions.Item>
              <Descriptions.Item label="买家">{currentOrder.buyerNick}</Descriptions.Item>
              <Descriptions.Item label="金额">
                {currentOrder.amount ? `¥${currentOrder.amount}` : '-'}
              </Descriptions.Item>
              <Descriptions.Item label="手机">{currentOrder.buyerPhone || '-'}</Descriptions.Item>
              <Descriptions.Item label="邮箱">{currentOrder.buyerEmail || '-'}</Descriptions.Item>
              <Descriptions.Item label="买家留言" span={2}>
                {currentOrder.buyerMessage || '-'}
              </Descriptions.Item>
              <Descriptions.Item label="交付方式">{currentOrder.deliveryMethod || '-'}</Descriptions.Item>
              <Descriptions.Item label="交付时间">
                {currentOrder.deliveryTime ? formatDate(currentOrder.deliveryTime) : '-'}
              </Descriptions.Item>
              {currentOrder.failReason && (
                <Descriptions.Item label="失败原因" span={2}>
                  <Text type="danger">{currentOrder.failReason}</Text>
                </Descriptions.Item>
              )}
              {currentOrder.deliveryContent && (
                <Descriptions.Item label="交付内容" span={2}>
                  <pre
                    style={{
                      background: '#f5f5f5',
                      padding: 10,
                      borderRadius: 4,
                      whiteSpace: 'pre-wrap',
                      wordBreak: 'break-word',
                      fontSize: 12,
                      maxHeight: 200,
                      overflow: 'auto',
                    }}
                  >
                    {currentOrder.deliveryContent}
                  </pre>
                </Descriptions.Item>
              )}
            </Descriptions>

            <h4 style={{ marginTop: 20, marginBottom: 10 }}>交付日志</h4>
            {logsLoading ? (
              <div>加载中...</div>
            ) : orderLogs.length > 0 ? (
              <Timeline
                items={orderLogs.map((log) => ({
                  color: log.status === 'success' ? 'green' : 'red',
                  children: (
                    <>
                      <div style={{ fontSize: 12, color: '#999' }}>{formatDate(log.createdAt)}</div>
                      <div style={{ fontWeight: 500 }}>{log.action}</div>
                      <div>{log.message}</div>
                    </>
                  ),
                }))}
              />
            ) : (
              <div style={{ color: '#999' }}>暂无日志</div>
            )}
          </>
        )}
      </Modal>
    </div>
  )
}
