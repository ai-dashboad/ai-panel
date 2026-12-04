import { useEffect, useState } from 'react'
import { Button, Space, Table, message } from 'antd'
import dayjs from 'dayjs'
import { deliveryApi } from '@/api/delivery'
import type { ExternalOrder } from '@/types/delivery'

export default function OrdersPage() {
  const [rows, setRows] = useState<ExternalOrder[]>([])
  const [loading, setLoading] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      const res = await deliveryApi.listOrders({ pageNum: 1, pageSize: 50 })
      setRows(res.data.list || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Button onClick={load}>Refresh</Button>
        <Button
          onClick={async () => {
            await deliveryApi.retryFailedOrders()
            message.success('Retry queued')
            load()
          }}
        >
          Retry failed
        </Button>
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'Order', dataIndex: 'externalOrderId' },
          { title: 'Platform', dataIndex: 'platform' },
          { title: 'SKU', dataIndex: 'sku' },
          { title: 'Status', dataIndex: 'status' },
          {
            title: 'Created',
            dataIndex: 'createdAt',
            render: (v: string) => dayjs(v).format('YYYY-MM-DD HH:mm'),
          },
          {
            title: 'Actions',
            render: (_, row) => (
              <Space>
                <Button
                  size="small"
                  onClick={async () => {
                    await deliveryApi.retryOrder(row.id)
                    message.success('Retry sent')
                    load()
                  }}
                >
                  Retry
                </Button>
                <Button
                  size="small"
                  danger
                  onClick={async () => {
                    await deliveryApi.cancelOrder(row.id)
                    message.success('Cancelled')
                    load()
                  }}
                >
                  Cancel
                </Button>
              </Space>
            ),
          },
        ]}
      />
    </div>
  )
}
