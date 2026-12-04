import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Switch, Table, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { skillsApi, type Skill } from '@/api/skills'

export default function SkillsPage() {
  const [rows, setRows] = useState<Skill[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  const load = async () => {
    setLoading(true)
    try {
      const res = await skillsApi.list()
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
      <Button type="primary" icon={<PlusOutlined />} style={{ marginBottom: 16 }} onClick={() => setOpen(true)}>
        Add skill
      </Button>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={[
          { title: 'Name', dataIndex: 'name' },
          { title: 'Content', dataIndex: 'content', ellipsis: true },
          { title: 'Enabled', dataIndex: 'enabled', render: (v: boolean) => (v ? 'Yes' : 'No') },
          {
            title: 'Actions',
            render: (_, row) => (
              <Button
                danger
                size="small"
                onClick={async () => {
                  await skillsApi.remove(row.id)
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
      <Modal
        title="Add skill"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={async () => {
          const values = await form.validateFields()
          await skillsApi.create(values)
          message.success('Created')
          setOpen(false)
          form.resetFields()
          load()
        }}
      >
        <Form form={form} layout="vertical" initialValues={{ enabled: true }}>
          <Form.Item name="name" label="Name" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="content" label="Content" rules={[{ required: true }]}>
            <Input.TextArea rows={5} />
          </Form.Item>
          <Form.Item name="enabled" label="Enabled" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
