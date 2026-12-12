import { useId } from 'react'

interface Props {
  size?: number
  className?: string
}

/** AI Panel logo: a gateway node fanning out to providers, on a brand gradient tile. Decorative. */
export default function BrandMark({ size = 48, className }: Props) {
  const id = useId().replace(/:/g, '')
  return (
    <svg
      className={className}
      width={size}
      height={size}
      viewBox="0 0 48 48"
      aria-hidden
      focusable="false"
    >
      <defs>
        <linearGradient id={`${id}-bg`} x1="4" y1="2" x2="44" y2="46" gradientUnits="userSpaceOnUse">
          <stop offset="0" stopColor="#7983f5" />
          <stop offset="1" stopColor="#4752c4" />
        </linearGradient>
      </defs>
      <rect width="48" height="48" rx="14" fill={`url(#${id}-bg)`} />
      <g stroke="#fff" strokeWidth="2.4" strokeLinecap="round" fill="none" opacity="0.92">
        <path d="M13 24h9" />
        <path d="M22 24c4 0 4-9 9-9" />
        <path d="M22 24h9" />
        <path d="M22 24c4 0 4 9 9 9" />
      </g>
      <circle cx="13" cy="24" r="4.2" fill="#fff" />
      <circle cx="33" cy="15" r="3.2" fill="#fff" />
      <circle cx="33" cy="24" r="3.2" fill="#fff" />
      <circle cx="33" cy="33" r="3.2" fill="#fff" />
    </svg>
  )
}
