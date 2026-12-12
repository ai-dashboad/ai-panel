import { useEffect, useState } from 'react'
import { Alert, Button, Descriptions, Space, Typography } from 'antd'
import { CloudDownloadOutlined, ReloadOutlined } from '@ant-design/icons'
import { useUserStore } from '@/stores/user'
import { useI18n } from '@/i18n/useI18n'
import { displayVersion, useSystemVersion } from '@/stores/systemVersion'
import UpgradeModal from './UpgradeModal'

function fmtTime(iso: string | undefined) {
  if (!iso) return ''
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
}

/** "About / Version" panel for Settings. Everyone sees the version; admins get the upgrade flow. */
export default function VersionCard() {
  const { t } = useI18n(['system'])
  const isAdmin = useUserStore((s) => s.userInfo?.role === 'admin')
  const info = useSystemVersion((s) => s.info)
  const loading = useSystemVersion((s) => s.loading)
  const error = useSystemVersion((s) => s.error)
  const refresh = useSystemVersion((s) => s.refresh)
  const [open, setOpen] = useState(false)

  useEffect(() => {
    void refresh({ force: true })
  }, [refresh])

  const unknown = t('system.about.unknown')
  const isDev = !info || !/^\d/.test(info.version)

  let status: React.ReactNode = null
  if (error && !info) {
    status = <Alert type="warning" showIcon message={t('system.about.checkUnavailable')} />
  } else if (info) {
    if (info.updateAvailable) {
      status = (
        <Alert
          type="info"
          showIcon
          message={t('system.about.updateAvailable', { version: displayVersion(info.latestVersion) })}
          action={
            isAdmin ? (
              <Button size="small" type="primary" icon={<CloudDownloadOutlined />} onClick={() => setOpen(true)}>
                {t('system.about.viewUpdate')}
              </Button>
            ) : undefined
          }
        />
      )
    } else if (!info.updateCheckEnabled) {
      status = <Alert type="info" showIcon message={t('system.about.checkDisabled')} />
    } else if (isDev) {
      status = <Alert type="info" showIcon message={t('system.about.devBuild')} />
    } else if (info.latestVersion) {
      status = <Alert type="success" showIcon message={t('system.about.upToDate')} />
    } else {
      status = <Alert type="warning" showIcon message={t('system.about.checkUnavailable')} />
    }
  }

  return (
    <div style={{ maxWidth: 640 }}>
      <h3 style={{ fontSize: 16, fontWeight: 600, marginBottom: 20 }}>{t('system.about.title')}</h3>
      <Descriptions column={1} size="small" bordered style={{ marginBottom: 16 }}>
        <Descriptions.Item label={t('system.about.version')}>
          <Typography.Text code>{displayVersion(info?.version)}</Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label={t('system.about.commit')}>
          <Typography.Text code>{info?.commit && info.commit !== 'none' ? info.commit.slice(0, 12) : unknown}</Typography.Text>
        </Descriptions.Item>
        <Descriptions.Item label={t('system.about.buildDate')}>{info?.buildDate || unknown}</Descriptions.Item>
        <Descriptions.Item label={t('system.about.goVersion')}>{info?.goVersion || unknown}</Descriptions.Item>
        {info?.updateCheckEnabled && (
          <Descriptions.Item label={t('system.about.latest')}>
            {info.latestVersion ? (
              info.releaseUrl ? (
                <Typography.Link href={info.releaseUrl} target="_blank" rel="noopener noreferrer">
                  {displayVersion(info.latestVersion)}
                </Typography.Link>
              ) : (
                displayVersion(info.latestVersion)
              )
            ) : (
              unknown
            )}
            {info.checkedAt && (
              <Typography.Text type="secondary" style={{ marginInlineStart: 8 }}>
                ({t('system.about.lastChecked')}: {fmtTime(info.checkedAt)})
              </Typography.Text>
            )}
          </Descriptions.Item>
        )}
      </Descriptions>
      <Space direction="vertical" style={{ width: '100%' }} size={12}>
        {status}
        <Button icon={<ReloadOutlined />} loading={loading} onClick={() => void refresh({ force: true })}>
          {loading ? t('system.about.checking') : t('system.about.checkNow')}
        </Button>
      </Space>
      {isAdmin && <UpgradeModal open={open} onClose={() => setOpen(false)} />}
    </div>
  )
}
