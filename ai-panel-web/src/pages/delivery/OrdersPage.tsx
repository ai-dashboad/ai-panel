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
import { useI18n } from '@/i18n/useI18n'
import EmptyState from '@/components/EmptyState'

const { Text } = Typography

export default function OrdersPage() {
  const { t } = useI18n(['orders', 'common'])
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
      title: t('orders.retryAllTitle'),
      content: t('orders.retryAllContent'),
      okText: t('orders.ok'),
      cancelText: t('orders.cancel'),
      onOk: async () => {
        setRetryingAll(true)
        try {
          const res = await deliveryApi.retryFailedOrders(3)
          message.success(t('orders.retried', { n: Number(res.data ?? 0) }))
          load()
        } catch (error: any) {
          message.error(error.message || t('orders.retryFail'))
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
      message.success(t('orders.retryStarted'))
      load()
    } catch (error: any) {
      message.error(error.message || t('orders.retryFail'))
    }
  }

  const handleCancel = async (order: ExternalOrder) => {
    Modal.confirm({
      title: t('orders.cancelTitle'),
      content: t('orders.cancelContent', { id: order.externalOrderId }),
      okText: t('orders.cancelOk'),
      okType: 'danger',
      cancelText: t('orders.back'),
      onOk: async () => {
        try {
          await deliveryApi.cancelOrder(order.id)
          message.success(t('orders.cancelled'))
          load()
        } catch (error: any) {
          message.error(error.message || t('orders.cancelFail'))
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

  const statusLabel = (status: string) => {
    const map: Record<string, string> = {
      pending: t('orders.statusPending'),
      processing: t('orders.statusProcessing'),
      delivered: t('orders.statusDelivered'),
      failed: t('orders.statusFailed'),
      cancelled: t('orders.statusCancelled'),
    }
    return map[status] || status
  }

  const formatDate = (dateStr: string) => {
    return dayjs(dateStr).format('YYYY-MM-DD HH:mm:ss')
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>{t('orders.title')}</h1>
        </div>
        <Button type="primary" icon={<ReloadOutlined />} loading={retryingAll} onClick={handleRetryAll}>
          {t('orders.retryFailed')}
        </Button>
      </div>

      <div style={{ display: 'flex', gap: 10, marginBottom: 20 }}>
        <Select
          placeholder={t('orders.platform')}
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
          placeholder={t('orders.status')}
          allowClear
          style={{ width: 130 }}
          value={filterStatus}
          onChange={setFilterStatus}
        >
          <Select.Option value="pending">{t('orders.statusPending')}</Select.Option>
          <Select.Option value="processing">{t('orders.statusProcessing')}</Select.Option>
          <Select.Option value="delivered">{t('orders.statusDelivered')}</Select.Option>
          <Select.Option value="failed">{t('orders.statusFailed')}</Select.Option>
          <Select.Option value="cancelled">{t('orders.statusCancelled')}</Select.Option>
        </Select>
        <Input
          placeholder={t('orders.search')}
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
        locale={{ emptyText: <EmptyState compact title={t('common.noData')} /> }}
        columns={[
          { title: t('orders.colId'), dataIndex: 'externalOrderId', width: 150 },
          {
            title: t('orders.platform'),
            dataIndex: 'platform',
            width: 100,
            render: (platform: string) => <Tag>{platform}</Tag>,
          },
          { title: t('orders.colSku'), dataIndex: 'sku', width: 130 },
          { title: t('orders.colBuyer'), dataIndex: 'buyerNick', width: 120 },
          {
            title: t('orders.colAmount'),
            dataIndex: 'amount',
            width: 100,
            render: (amount: number | null) => (amount ? `¥${amount}` : '-'),
          },
          {
            title: t('orders.status'),
            dataIndex: 'status',
            width: 120,
            render: (status: string) => (
              <Tag color={getStatusColor(status)}>{statusLabel(status)}</Tag>
            ),
          },
          {
            title: t('orders.colRetries'),
            dataIndex: 'retryCount',
            width: 80,
            align: 'center',
          },
          {
            title: t('orders.colDeliveryTime'),
            dataIndex: 'deliveryTime',
            width: 170,
            render: (time: string | null) => (time ? formatDate(time) : '-'),
          },
          {
            title: t('orders.colCreated'),
            dataIndex: 'createdAt',
            width: 170,
            render: (time: string) => formatDate(time),
          },
          {
            title: t('orders.colActions'),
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
                  <Button type="link" size="small" onClick={() => handleRetry(row)}>
                    {t('orders.retry')}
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
          showTotal={(n) => t('orders.total', { n })}
          onChange={(page, size) => {
            setPageNum(page)
            setPageSize(size)
          }}
        />
      </div>

      <Modal
        title={t('orders.detail')}
        open={detailVisible}
        onCancel={() => setDetailVisible(false)}
        footer={null}
        width={700}
      >
        {currentOrder && (
          <>
            <Descriptions bordered column={2}>
              <Descriptions.Item label={t('orders.colId')} span={2}>
                {currentOrder.externalOrderId}
              </Descriptions.Item>
              <Descriptions.Item label={t('orders.platform')}>{currentOrder.platform}</Descriptions.Item>
              <Descriptions.Item label={t('orders.colSku')}>{currentOrder.sku}</Descriptions.Item>
              <Descriptions.Item label={t('orders.status')}>
                <Tag color={getStatusColor(currentOrder.status)}>
                  {statusLabel(currentOrder.status)}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={t('orders.colBuyer')}>{currentOrder.buyerNick}</Descriptions.Item>
              <Descriptions.Item label={t('orders.colAmount')}>
                {currentOrder.amount ? `¥${currentOrder.amount}` : '-'}
              </Descriptions.Item>
              <Descriptions.Item label={t('orders.phone')}>{currentOrder.buyerPhone || '-'}</Descriptions.Item>
              <Descriptions.Item label={t('orders.email')}>{currentOrder.buyerEmail || '-'}</Descriptions.Item>
              <Descriptions.Item label={t('orders.buyerMessage')} span={2}>
                {currentOrder.buyerMessage || '-'}
              </Descriptions.Item>
              <Descriptions.Item label={t('orders.deliveryMethod')}>
                {currentOrder.deliveryMethod || '-'}
              </Descriptions.Item>
              <Descriptions.Item label={t('orders.colDeliveryTime')}>
                {currentOrder.deliveryTime ? formatDate(currentOrder.deliveryTime) : '-'}
              </Descriptions.Item>
              {currentOrder.failReason && (
                <Descriptions.Item label={t('orders.failReason')} span={2}>
                  <Text type="danger">{currentOrder.failReason}</Text>
                </Descriptions.Item>
              )}
              {currentOrder.deliveryContent && (
                <Descriptions.Item label={t('orders.deliveryContent')} span={2}>
                  <pre
                    style={{
                      background: 'var(--dc-bg-tertiary)',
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

            <h4 style={{ marginTop: 20, marginBottom: 10 }}>{t('orders.logs')}</h4>
            {logsLoading ? (
              <div>{t('orders.loading')}</div>
            ) : orderLogs.length > 0 ? (
              <Timeline
                items={orderLogs.map((log) => ({
                  color: log.status === 'success' ? 'green' : 'red',
                  children: (
                    <>
                      <div style={{ fontSize: 12, color: 'var(--dc-text-muted)' }}>
                        {formatDate(log.createdAt)}
                      </div>
                      <div style={{ fontWeight: 500 }}>{log.action}</div>
                      <div>{log.message}</div>
                    </>
                  ),
                }))}
              />
            ) : (
              <div style={{ color: 'var(--dc-text-muted)' }}>{t('orders.noLogs')}</div>
            )}
          </>
        )}
      </Modal>
    </div>
  )
}
