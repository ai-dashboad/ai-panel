import { useMemo } from 'react'
import qrcode from 'qrcode-generator'

interface Props {
  value: string
  /** Rendered size in px (CSS can still scale it). */
  size?: number
  label: string
  className?: string
}

/**
 * Dependency-light SVG QR renderer. Always dark-on-white with a quiet zone so it scans in both themes.
 */
export default function QrCode({ value, size = 176, label, className }: Props) {
  const { path, count } = useMemo(() => {
    const qr = qrcode(0, 'M')
    qr.addData(value)
    qr.make()
    const n = qr.getModuleCount()
    let d = ''
    for (let r = 0; r < n; r++) {
      for (let c = 0; c < n; c++) {
        if (qr.isDark(r, c)) d += `M${c} ${r}h1v1h-1z`
      }
    }
    return { path: d, count: n }
  }, [value])

  const quiet = 3
  const total = count + quiet * 2
  return (
    <svg
      role="img"
      aria-label={label}
      className={className}
      width={size}
      height={size}
      viewBox={`${-quiet} ${-quiet} ${total} ${total}`}
      shapeRendering="crispEdges"
      data-testid="qr-svg"
    >
      <rect x={-quiet} y={-quiet} width={total} height={total} fill="#ffffff" />
      <path d={path} fill="#111214" />
    </svg>
  )
}
