import { Link } from 'react-router-dom'
import BrandMark from '@/components/BrandMark'
import { useI18n } from '@/i18n/useI18n'
import AuthIllustration from './AuthIllustration'

interface Chip {
  name: string
  hue: string
  x: number
  y: number
  delay: number
}

// Decorative "model providers" floating around the sign-in card. Names are product names, not copy.
const CHIPS: Chip[] = [
  { name: 'GPT-5', hue: '#10a37f', x: 60, y: 90, delay: 0 },
  { name: 'Claude', hue: '#d97757', x: 60, y: 560, delay: -2 },
  { name: 'Gemini', hue: '#4285f4', x: 60, y: 700, delay: -4 },
  { name: 'DeepSeek', hue: '#4d6bfe', x: 1200, y: 90, delay: -1 },
  { name: 'Qwen', hue: '#7c5cff', x: 1200, y: 600, delay: -3 },
  { name: 'Llama', hue: '#0ea5e9', x: 1200, y: 740, delay: -5 },
]

const CHIP_W = 176
const CHIP_H = 52

function curve(c: Chip) {
  const left = c.x < 720
  const sx = left ? c.x + CHIP_W : c.x
  const sy = c.y + CHIP_H / 2
  const dx = left ? 220 : -220
  return `M ${sx} ${sy} C ${sx + dx} ${sy}, ${720 - dx * 0.6} 450, 720 450`
}

/** Decorative backdrop (provider chips wired to the centre), top bar and tagline shared by every auth page. */
export default function AuthChrome() {
  const { t } = useI18n(['auth'])
  return (
    <>
      <div className="auth-backdrop" aria-hidden>
        <AuthIllustration />
        <svg viewBox="0 0 1440 900" preserveAspectRatio="xMidYMid slice" focusable="false">
          <defs>
            <pattern id="auth-dots" width="28" height="28" patternUnits="userSpaceOnUse">
              <circle cx="2" cy="2" r="1.2" className="auth-backdrop__dot" />
            </pattern>
            <linearGradient id="auth-wire" x1="0" y1="0" x2="1" y2="0">
              <stop offset="0" stopColor="#5865f2" stopOpacity="0.1" />
              <stop offset="1" stopColor="#a855f7" stopOpacity="0.55" />
            </linearGradient>
            <radialGradient id="auth-core" cx="50%" cy="50%" r="50%">
              <stop offset="0" stopColor="#5865f2" stopOpacity="0.5" />
              <stop offset="1" stopColor="#5865f2" stopOpacity="0" />
            </radialGradient>
          </defs>
          <rect width="1440" height="900" fill="url(#auth-dots)" />
          <circle cx="720" cy="450" r="260" fill="url(#auth-core)" />
          {CHIPS.map((c) => (
            <path key={`w-${c.name}`} d={curve(c)} className="auth-backdrop__wire" stroke="url(#auth-wire)" />
          ))}
          {CHIPS.map((c) => (
            <g key={c.name} transform={`translate(${c.x} ${c.y})`}>
              {/* the bobbing animation lives on the inner group: CSS transform would replace the translate above */}
              <g className="auth-backdrop__chip" style={{ animationDelay: `${c.delay}s` }}>
                <rect width={CHIP_W} height={CHIP_H} rx="16" className="auth-backdrop__chip-bg" />
                <circle cx="26" cy={CHIP_H / 2} r="13" fill={c.hue} opacity="0.95" />
                <text x="26" y={CHIP_H / 2 + 4.5} textAnchor="middle" className="auth-backdrop__chip-letter">
                  {c.name[0]}
                </text>
                <text x="50" y={CHIP_H / 2 - 3} className="auth-backdrop__chip-name">
                  {c.name}
                </text>
                <text x="50" y={CHIP_H / 2 + 14} className="auth-backdrop__chip-sub">
                  online
                </text>
                <circle cx={CHIP_W - 20} cy={CHIP_H / 2} r="4" className="auth-backdrop__chip-live" />
              </g>
            </g>
          ))}
        </svg>
      </div>

      <header className="auth-topbar">
        <Link to="/" className="auth-topbar__brand">
          <BrandMark size={34} className="auth-topbar__mark" />
          <span>{t('auth.brand')}</span>
        </Link>
        <nav className="auth-topbar__nav">
          <Link to="/pricing">{t('auth.pricing')}</Link>
          <Link to="/docs">{t('auth.docs')}</Link>
        </nav>
      </header>

      <footer className="auth-tagline">{t('auth.tagline')}</footer>
    </>
  )
}
