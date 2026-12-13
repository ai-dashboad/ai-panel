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
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'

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
  const { t } = useI18n(['alerts', 'common'])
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
      message.success(t('alerts.saved'))
    } catch (error: any) {
      message.error(error.message || t('alerts.saveFail'))
    } finally {
      setSaving(false)
    }
  }

  const handleRunCheck = async () => {
    setChecking(true)
    try {
      await adminApi.checkAlerts()
      message.success(t('alerts.checkDone'))
      load()
    } catch (error: any) {
      message.error(error.message || t('alerts.checkFail'))
    } finally {
      setChecking(false)
    }
  }

  const formatTime = (time: string) => {
    return time ? dayjs(time).format('YYYY-MM-DD HH:mm:ss') : ''
  }

  return (
    <div className="resource-page admin-page">
      <div className="page-header">
        <div>
          <h1>{t('alerts.title')}</h1>
          <p className="subtitle">{t('alerts.subtitle')}</p>
        </div>
        <Space>
          <Button onClick={handleRunCheck} loading={checking}>
            {t('alerts.runCheck')}
          </Button>
          <Button type="primary" loading={saving} onClick={handleSave}>
            {t('alerts.save')}
          </Button>
        </Space>
      </div>

      <Card loading={loading} style={{ marginBottom: 20 }}>
        <Form form={form} layout="vertical">
          <Form.Item name="enabled" label={t('alerts.enable')} valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="webhookUrl" label={t('alerts.webhook')}>
            <Input placeholder="https://..." />
          </Form.Item>
          <Row gutter={16}>
            <Col span={8}>
              <Form.Item name="providerThreshold" label={t('alerts.providerThreshold')}>
                <InputNumber min={1} max={100} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="poolThreshold" label={t('alerts.poolThreshold')}>
                <InputNumber min={1} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="employeeThreshold" label={t('alerts.employeeThreshold')}>
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="notifyAdminsOnly" label={t('alerts.adminsOnly')} valuePropName="checked">
            <Switch />
          </Form.Item>
          <Text type="secondary" style={{ fontSize: 13 }}>
            {t('alerts.hint')}
          </Text>
        </Form>
      </Card>

      <h3 className="section-title">{t('alerts.recent')}</h3>
      <Table
        rowKey="id"
        dataSource={events}
        size="small"
        pagination={false}
        columns={[
          {
            title: t('alerts.time'),
            dataIndex: 'createdAt',
            width: 170,
            render: (time: string) => formatTime(time),
          },
          { title: t('alerts.level'), dataIndex: 'level', width: 90 },
          { title: t('alerts.source'), dataIndex: 'source', width: 100 },
          { title: t('alerts.eventTitle'), dataIndex: 'title', width: 160 },
          { title: t('alerts.message'), dataIndex: 'message' },
          {
            title: t('alerts.sent'),
            dataIndex: 'delivered',
            width: 80,
            render: (delivered: boolean) => (
              <Tag color={delivered ? 'success' : 'default'}>
                {delivered ? t('alerts.yes') : t('alerts.no')}
              </Tag>
            ),
          },
        ]}
      />
    </div>
  )
}
