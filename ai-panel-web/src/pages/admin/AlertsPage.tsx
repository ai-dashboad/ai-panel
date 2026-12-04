import { useEffect, useState } from 'react'
import { Button, Card, Form, Input, InputNumber, Space, Switch, message } from 'antd'
import { adminApi, type AlertConfig } from '@/api/admin'

export default function AlertsPage() {
  const [form] = Form.useForm<AlertConfig>()
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    adminApi.getAlerts().then((res) => form.setFieldsValue(res.data)).catch(() => undefined)
  }, [form])

  return (
    <Card title="Alert configuration" loading={loading}>
      <Form form={form} layout="vertical" style={{ maxWidth: 560 }}>
        <Form.Item name="enabled" label="Enabled" valuePropName="checked">
          <Switch />
        </Form.Item>
        <Form.Item name="webhookUrl" label="Webhook URL">
          <Input placeholder="https://hooks.example.com/..." />
        </Form.Item>
        <Form.Item name="providerThreshold" label="Provider threshold">
          <InputNumber style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="poolThreshold" label="Pool threshold">
          <InputNumber style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="employeeThreshold" label="Employee threshold">
          <InputNumber style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item name="notifyAdminsOnly" label="Notify admins only" valuePropName="checked">
          <Switch />
        </Form.Item>
        <Space>
          <Button
            type="primary"
            onClick={async () => {
              setLoading(true)
              try {
                const values = await form.validateFields()
                await adminApi.putAlerts(values)
                message.success('Saved')
              } finally {
                setLoading(false)
              }
            }}
          >
            Save
          </Button>
          <Button
            onClick={async () => {
              await adminApi.checkAlerts()
              message.success('Check triggered')
            }}
          >
            Run check
          </Button>
        </Space>
      </Form>
    </Card>
  )
}
