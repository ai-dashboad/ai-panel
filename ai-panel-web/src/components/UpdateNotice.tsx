import { useEffect, useState } from 'react'
import { Badge, Button, Tooltip } from 'antd'
import { CloudDownloadOutlined } from '@ant-design/icons'
import { useUserStore } from '@/stores/user'
import { useIsDemo } from '@/stores/demo'
import { useI18n } from '@/i18n/useI18n'
import { displayVersion, useSystemVersion } from '@/stores/systemVersion'
import UpgradeModal from './UpgradeModal'

const RECHECK_MS = 30 * 60 * 1000

/** Admin-only header badge: "Update available vX.Y.Z" → opens the upgrade modal. */
export default function UpdateNotice() {
  const isDemo = useIsDemo()
  const isAdmin = useUserStore((s) => s.userInfo?.role === 'admin') && !isDemo
  const { t } = useI18n(['system'])
  const info = useSystemVersion((s) => s.info)
  const refresh = useSystemVersion((s) => s.refresh)
  const [open, setOpen] = useState(false)

  useEffect(() => {
    if (!isAdmin) return
    void refresh()
    const timer = window.setInterval(() => void refresh({ maxAgeMs: RECHECK_MS }), RECHECK_MS)
    return () => window.clearInterval(timer)
  }, [isAdmin, refresh])

  if (!isAdmin || !info?.updateAvailable) return null
  const label = t('system.update.badge', { version: displayVersion(info.latestVersion) })

  return (
    <>
      <Tooltip title={label}>
        <Badge dot offset={[-4, 4]}>
          <Button
            size="small"
            type="primary"
            ghost
            icon={<CloudDownloadOutlined />}
            onClick={() => setOpen(true)}
            aria-label={label}
          >
            <span className="dc-update-label">{label}</span>
          </Button>
        </Badge>
      </Tooltip>
      <UpgradeModal open={open} onClose={() => setOpen(false)} />
    </>
  )
}
