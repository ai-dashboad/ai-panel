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
import { AlertOutlined, ApiOutlined, DashboardOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { adminApi, type AlertConfig } from '@/api/admin'
import ChannelCardHead from '@/components/ChannelCardHead'
import { useI18n } from '@/i18n/useI18n'
import '../../styles/resource-page.scss'
import './AlertsPage.scss'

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

function levelColor(level: string) {
  switch ((level || '').toLowerCase()) {
    case 'critical':
    case 'error':
      return 'error'
    case 'warning':
    case 'warn':
      return 'warning'
    case 'info':
      return 'processing'
    default:
      return 'default'
  }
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
    <div className="resource-page admin-page alerts-page">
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

      <Form form={form} layout="vertical" className="alerts-form">
        <div className="alerts-stack">
          <Card loading={loading} className="alerts-card">
            <ChannelCardHead
              title={t('alerts.sectionDelivery')}
              subtitle="webhook"
              icon={<ApiOutlined aria-hidden />}
              accent="#5865f2"
              extra={
                <Form.Item name="enabled" valuePropName="checked" noStyle>
                  <Switch />
                </Form.Item>
              }
            />
            <div className="alerts-card__body">
              <Form.Item name="webhookUrl" label={t('alerts.webhook')}>
                <Input placeholder="https://..." />
              </Form.Item>
              <Form.Item name="notifyAdminsOnly" label={t('alerts.adminsOnly')} valuePropName="checked">
                <Switch />
              </Form.Item>
              <Text type="secondary" className="alerts-hint">
                {t('alerts.hint')}
              </Text>
            </div>
          </Card>

          <Card loading={loading} className="alerts-card">
            <ChannelCardHead
              title={t('alerts.sectionThresholds')}
              subtitle="quotas"
              icon={<DashboardOutlined aria-hidden />}
              accent="#f0b232"
              ink="dark"
            />
            <div className="alerts-card__body">
              <Row gutter={16}>
                <Col xs={24} md={8}>
                  <Form.Item name="providerThreshold" label={t('alerts.providerThreshold')}>
                    <InputNumber min={1} max={100} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col xs={24} md={8}>
                  <Form.Item name="poolThreshold" label={t('alerts.poolThreshold')}>
                    <InputNumber min={1} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
                <Col xs={24} md={8}>
                  <Form.Item name="employeeThreshold" label={t('alerts.employeeThreshold')}>
                    <InputNumber min={0} style={{ width: '100%' }} />
                  </Form.Item>
                </Col>
              </Row>
            </div>
          </Card>
        </div>
      </Form>

      <Card className="alerts-card alerts-events">
        <ChannelCardHead
          title={t('alerts.recent')}
          icon={<AlertOutlined aria-hidden />}
          accent="#f23f43"
        />
        <div className="alerts-card__body">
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
              {
                title: t('alerts.level'),
                dataIndex: 'level',
                width: 100,
                render: (level: string) => <Tag color={levelColor(level)}>{level || '—'}</Tag>,
              },
              {
                title: t('alerts.source'),
                dataIndex: 'source',
                width: 110,
                render: (source: string) => <Tag>{source || '—'}</Tag>,
              },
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
      </Card>
    </div>
  )
}
