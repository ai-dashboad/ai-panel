import { Tooltip } from 'antd'
import { useI18n } from '@/i18n/useI18n'

interface Props {
  /** Funds held by in-flight requests. */
  held?: number | null
  /** balance - held, as computed by the gateway. */
  available?: number | null
  className?: string
}

/** "Available $98.50 (held $1.50)" — renders nothing when the gateway did not report holds. */
export default function BalanceAvailable({ held, available, className }: Props) {
  const { t } = useI18n(['common'])
  if (available == null) return null
  const heldN = Number(held ?? 0)
  return (
    <Tooltip title={t('common.heldHint')}>
      <span className={className} data-testid="balance-available">
        {t('common.available')} ${Number(available).toFixed(2)}
        {heldN > 0 && (
          <span data-testid="balance-held">
            {' '}
            ({t('common.held')} ${heldN.toFixed(2)})
          </span>
        )}
      </span>
    </Tooltip>
  )
}
