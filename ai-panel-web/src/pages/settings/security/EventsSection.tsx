import { Card, Table, Tag } from 'antd'
import { useI18n } from '@/i18n/useI18n'
import type { SecurityEvent } from '@/types/auth'
import EmptyState from '@/components/EmptyState'

const KNOWN_METHODS = ['password', 'passkey', 'qr', 'mfa', 'totp', 'recovery', 'oauth']

export default function EventsSection({ events }: { events: SecurityEvent[] }) {
  const { t } = useI18n(['security'])

  const methodLabel = (m: string) => {
    const [base, sub] = m.split(':')
    if (!KNOWN_METHODS.includes(base)) return m
    const label = t(`security.method_${base}`)
    return sub ? `${label} (${sub})` : label
  }

  return (
    <Card className="sec-card" title={t('security.eventsTitle')}>
      <p className="sec-desc">{t('security.eventsDesc')}</p>
      <Table<SecurityEvent>
        size="small"
        rowKey={(r, i) => `${r.at}-${i}`}
        dataSource={events}
        pagination={false}
        scroll={{ x: 'max-content' }}
        locale={{ emptyText: <EmptyState compact title={t('security.eventsEmpty')} /> }}
        data-testid="events-table"
        columns={[
          {
            title: t('security.colTime'),
            dataIndex: 'at',
            render: (v: string) => (Number.isFinite(Date.parse(v)) ? new Date(v).toLocaleString() : v),
          },
          { title: t('security.colMethod'), dataIndex: 'method', render: (v: string) => methodLabel(v) },
          { title: t('security.colIp'), dataIndex: 'ip', render: (v?: string) => v || '—' },
          {
            title: t('security.colDevice'),
            dataIndex: 'userAgent',
            ellipsis: true,
            width: 240,
            render: (v?: string) => (v ? <span title={v}>{v}</span> : '—'),
          },
          {
            title: t('security.colResult'),
            render: (_: unknown, r) => (
              <>
                <Tag color={r.success === false ? 'error' : 'success'}>
                  {r.success === false ? t('security.resultFail') : t('security.resultOk')}
                </Tag>
                {r.newDevice && <Tag color="warning">{t('security.newDevice')}</Tag>}
              </>
            ),
          },
        ]}
      />
    </Card>
  )
}
