import { useEffect, useState } from 'react'
import {
  Button,
  Card,
  Col,
  Form,
  Input,
  InputNumber,
  Row,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
  message,
} from 'antd'
import dayjs from 'dayjs'
import { adminApi, type AlertConfig } from '@/api/admin'

const { Text } = Typography

interface AlertEvent {
  id: number
  createdAt: string
  level: string
  source: string
  title: string
  message: string
  delivered: boolean
}

export default function AlertsPage() {
  const [form] = Form.useForm<AlertConfig>()
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [checking, setChecking] = useState(false)
  const [events, setEvents] = useState<AlertEvent[]>([])

  const load = async () => {
    setLoading(true)
    try {
      const [cfg, ev] = await Promise.all([adminApi.getAlerts(), adminApi.alertEvents()])
      form.setFieldsValue({
        enabled: cfg.data.enabled,
        webhookUrl: cfg.data.webhookUrl || '',
        providerThreshold: cfg.data.providerThreshold,
        poolThreshold: cfg.data.poolThreshold,
        employeeThreshold: cfg.data.employeeThreshold,
        notifyAdminsOnly: cfg.data.notifyAdminsOnly,
      })
      const evData = (ev.data as any) || []
      setEvents(Array.isArray(evData) ? evData : [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const handleSave = async () => {
    try {
      const values = await form.validateFields()
      setSaving(true)
      await adminApi.putAlerts(values)
      message.success('告警配置已保存')
    } catch (error: any) {
      message.error(error.message || '保存失败')
    } finally {
      setSaving(false)
    }
  }

  const handleRunCheck = async () => {
    setChecking(true)
    try {
      await adminApi.checkAlerts()
      message.success('检查已完成')
      load()
    } catch (error: any) {
      message.error(error.message || '检查失败')
    } finally {
      setChecking(false)
    }
  }

  const formatTime = (time: string) => {
    return time ? dayjs(time).format('YYYY-MM-DD HH:mm:ss') : ''
  }

  return (
    <div style={{ padding: 20 }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 20 }}>
        <div>
          <h1 style={{ margin: 0, fontSize: 24 }}>渠道告警</h1>
          <Text type="secondary">池/提供商/员工配额阈值的 Webhook 通知</Text>
        </div>
        <Space>
          <Button onClick={handleRunCheck} loading={checking}>
            运行检查
          </Button>
          <Button type="primary" loading={saving} onClick={handleSave}>
            保存
          </Button>
        </Space>
      </div>

      <Card
        loading={loading}
        style={{ marginBottom: 20 }}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="enabled" label="启用告警" valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="webhookUrl" label="Webhook URL (飞书 / Slack / 自定义)">
            <Input placeholder="https://..." />
          </Form.Item>
          <Row gutter={16}>
            <Col span={8}>
              <Form.Item name="providerThreshold" label="提供商剩余配额阈值 (%)">
                <InputNumber min={1} max={100} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="poolThreshold" label="模型池剩余金额阈值 ($)">
                <InputNumber min={1} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="employeeThreshold" label="员工余额阈值 ($)">
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="notifyAdminsOnly" label="仅通知管理员" valuePropName="checked">
            <Switch />
          </Form.Item>
          <Text type="secondary" style={{ fontSize: 13 }}>
            员工只看到自己的已分配余额。渠道/池告警是管理员侧的。检查器也在网关中每 5 分钟运行一次。
          </Text>
        </Form>
      </Card>

      <h3 style={{ margin: '0 0 12px', fontSize: 16 }}>近期事件</h3>
      <Table
        rowKey="id"
        dataSource={events}
        size="small"
        pagination={false}
        columns={[
          {
            title: '时间',
            dataIndex: 'createdAt',
            width: 170,
            render: (time: string) => formatTime(time),
          },
          { title: '级别', dataIndex: 'level', width: 90 },
          { title: '来源', dataIndex: 'source', width: 100 },
          { title: '标题', dataIndex: 'title', width: 160 },
          { title: '消息', dataIndex: 'message' },
          {
            title: '已发送',
            dataIndex: 'delivered',
            width: 80,
            render: (delivered: boolean) => (
              <Tag color={delivered ? 'success' : 'default'}>{delivered ? '是' : '否'}</Tag>
            ),
          },
        ]}
      />
    </div>
  )
}
