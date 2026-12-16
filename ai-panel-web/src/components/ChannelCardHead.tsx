import type { CSSProperties, ReactNode } from 'react'
import { Tag } from 'antd'
import './ChannelCardHead.scss'

type Props = {
  title: string
  subtitle?: string
  icon: ReactNode
  accent: string
  ink?: 'light' | 'dark'
  tag?: { label: string; color?: string }
  extra?: ReactNode
  className?: string
}

/** Compact Discord-style brand header for settings / channel cards. */
export default function ChannelCardHead({
  title,
  subtitle,
  icon,
  accent,
  ink = 'light',
  tag,
  extra,
  className,
}: Props) {
  return (
    <div
      className={['channel-card-head', className].filter(Boolean).join(' ')}
      style={
        {
          '--channel-accent': accent,
          '--channel-ink': ink === 'dark' ? '#1f2328' : '#ffffff',
        } as CSSProperties
      }
    >
      <span className="channel-card-head__logo" aria-hidden>
        {icon}
      </span>
      <div className="channel-card-head__meta">
        <span className="channel-card-head__title">{title}</span>
        {subtitle ? <span className="channel-card-head__sub">{subtitle}</span> : null}
      </div>
      {tag ? (
        <Tag color={tag.color} className="channel-card-head__tag">
          {tag.label}
        </Tag>
      ) : null}
      {extra ? <div className="channel-card-head__extra">{extra}</div> : null}
    </div>
  )
}
