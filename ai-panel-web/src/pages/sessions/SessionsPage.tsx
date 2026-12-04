import { useEffect, useState } from 'react'
import { Button, Space, Table, message } from 'antd'
import dayjs from 'dayjs'
import { sessionsApi, type SessionSummary } from '@/api/sessions'

export default function SessionsPage() {
  const [rows, setRows] = useState<SessionSummary[]>([])
  const [loading, setLoading] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      const res = await sessionsApi.list()
      setRows(res.data || [])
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
        <Button
          type="primary"
          onClick={async () => {
            await sessionsApi.fromLogs(20)
            message.success('Imported from logs')
            load()
          }}
        >
          From logs
        </Button>
        <Button onClick={load}>Refresh</Button>
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'Title', dataIndex: 'title' },
          { title: 'Source', dataIndex: 'source' },
          { title: 'Model', dataIndex: 'modelId' },
          { title: 'Turns', dataIndex: 'turnCount', width: 80 },
          {
            title: 'Updated',
            dataIndex: 'updatedAt',
            render: (v?: string) => (v ? dayjs(v).format('YYYY-MM-DD HH:mm') : '—'),
          },
          {
            title: 'Actions',
            render: (_, row) => (
              <Button
                danger
                size="small"
                onClick={async () => {
                  await sessionsApi.remove(row.id)
                  message.success('Deleted')
                  load()
                }}
              >
                Delete
              </Button>
            ),
          },
        ]}
      />
    </div>
  )
}
