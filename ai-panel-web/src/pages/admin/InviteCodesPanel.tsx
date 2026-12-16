import { useCallback, useEffect, useState } from 'react'
import { Button, Form, Input, InputNumber, Modal, Space, Table, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import dayjs from 'dayjs'
import { invitesApi, type InviteCode } from '@/api/invites'
import { useI18n } from '@/i18n/useI18n'

export default function InviteCodesPanel() {
  const { t } = useI18n(['system', 'common'])
  const [rows, setRows] = useState<InviteCode[]>([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [saving, setSaving] = useState(false)
  const [form] = Form.useForm()

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const res = await invitesApi.list()
      setRows(res.data || [])
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const create = async () => {
    try {
      const values = await form.validateFields()
      setSaving(true)
      await invitesApi.create({
        code: values.code || undefined,
        note: values.note || undefined,
        maxUses: values.maxUses ?? 1,
        expiresInHours: values.expiresInHours || undefined,
      })
      message.success(t('system.settings.auth.inviteCreated'))
      setOpen(false)
      form.resetFields()
      await load()
    } catch (e: unknown) {
      if ((e as { errorFields?: unknown })?.errorFields) return
      message.error(e instanceof Error ? e.message : t('system.settings.auth.inviteCreated'))
    } finally {
      setSaving(false)
    }
  }

  const remove = (row: InviteCode) => {
    Modal.confirm({
      title: t('system.settings.auth.inviteDeleteConfirm'),
      okButtonProps: { danger: true },
      onOk: async () => {
        await invitesApi.remove(row.id)
        message.success(t('system.settings.auth.inviteDeleted'))
        await load()
      },
    })
  }

  return (
    <div>
      <div style={{ marginBottom: 12 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)} data-testid="sys-invite-create">
          {t('system.settings.auth.inviteCreate')}
        </Button>
      </div>
      <Table
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={rows}
        pagination={{ pageSize: 8 }}
        columns={[
          { title: t('system.settings.auth.inviteCode'), dataIndex: 'code', render: (v: string) => <TextCode v={v} /> },
          { title: t('system.settings.auth.inviteNote'), dataIndex: 'note', render: (v: string) => v || '—' },
          {
            title: t('system.settings.auth.inviteUses'),
            render: (_: unknown, row: InviteCode) =>
              row.maxUses === 0 ? `${row.usedCount}/∞` : `${row.usedCount}/${row.maxUses}`,
          },
          {
            title: t('system.settings.auth.inviteExpires'),
            dataIndex: 'expiresAt',
            render: (v: string | null) =>
              v ? dayjs(v).format('YYYY-MM-DD HH:mm') : <Tag>{t('system.settings.auth.inviteNoExpiry')}</Tag>,
          },
          {
            title: t('common.actions'),
            width: 100,
            render: (_: unknown, row: InviteCode) => (
              <Button type="link" danger size="small" onClick={() => remove(row)}>
                {t('common.delete')}
              </Button>
            ),
          },
        ]}
      />
      <Modal
        title={t('system.settings.auth.inviteCreate')}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => void create()}
        confirmLoading={saving}
        okText={t('common.save')}
      >
        <Form form={form} layout="vertical" initialValues={{ maxUses: 1 }}>
          <Form.Item name="code" label={t('system.settings.auth.inviteCode')} extra={t('system.settings.auth.inviteCodeHint')}>
            <Input placeholder="auto" />
          </Form.Item>
          <Form.Item name="note" label={t('system.settings.auth.inviteNote')}>
            <Input />
          </Form.Item>
          <Form.Item name="maxUses" label={t('system.settings.auth.inviteMaxUses')} extra={t('system.settings.auth.inviteMaxUsesHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="expiresInHours" label={t('system.settings.auth.inviteExpiresHours')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}

function TextCode({ v }: { v: string }) {
  return (
    <Space>
      <code>{v}</code>
      <Button
        type="link"
        size="small"
        onClick={() => {
          void navigator.clipboard.writeText(v)
          message.success('OK')
        }}
      >
        copy
      </Button>
    </Space>
  )
}
