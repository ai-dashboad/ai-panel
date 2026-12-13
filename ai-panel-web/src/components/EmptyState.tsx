import type { ReactNode } from 'react'
import { useId } from 'react'
import { useI18n } from '@/i18n/useI18n'

interface Props {
  title?: ReactNode
  description?: ReactNode
  action?: ReactNode
  /** Tighter variant for table bodies, selects and small cards. */
  compact?: boolean
}

/** Shared empty state: a small brand illustration, a title, optional hint and action. */
export default function EmptyState({ title, description, action, compact }: Props) {
  const { t } = useI18n(['common'])
  const id = useId().replace(/:/g, '')
  const size = compact ? 72 : 112
  return (
    <div className={`dc-empty-state${compact ? ' is-compact' : ''}`} role="status">
      <svg width={size} height={size * 0.78} viewBox="0 0 112 88" aria-hidden focusable="false">
        <defs>
          <linearGradient id={`${id}-a`} x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stopColor="#7983f5" />
            <stop offset="1" stopColor="#4752c4" />
          </linearGradient>
          <linearGradient id={`${id}-b`} x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stopColor="#f0abfc" />
            <stop offset="1" stopColor="#a855f7" />
          </linearGradient>
        </defs>
        <ellipse cx="56" cy="80" rx="38" ry="5" className="dc-empty-state__shadow" />
        <rect x="14" y="24" width="64" height="44" rx="10" className="dc-empty-state__card" />
        <rect x="24" y="36" width="30" height="5" rx="2.5" className="dc-empty-state__line" />
        <rect x="24" y="47" width="44" height="5" rx="2.5" className="dc-empty-state__line" />
        <rect x="24" y="58" width="20" height="5" rx="2.5" className="dc-empty-state__line" />
        <rect x="46" y="10" width="52" height="40" rx="10" fill={`url(#${id}-a)`} />
        <circle cx="72" cy="30" r="9" fill="none" stroke="#fff" strokeWidth="3" opacity="0.95" />
        <path d="M79 37l7 7" stroke="#fff" strokeWidth="3" strokeLinecap="round" opacity="0.95" />
        <circle cx="96" cy="14" r="4" fill={`url(#${id}-b)`} />
        <circle cx="10" cy="40" r="3" fill={`url(#${id}-b)`} opacity="0.7" />
      </svg>
      <div className="dc-empty-state__title">{title ?? t('common.noData')}</div>
      {!compact && <div className="dc-empty-state__desc">{description ?? t('common.emptyHint')}</div>}
      {description && compact && <div className="dc-empty-state__desc">{description}</div>}
      {action && <div className="dc-empty-state__action">{action}</div>}
    </div>
  )
}
