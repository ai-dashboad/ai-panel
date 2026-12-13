import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { fetchPublicModels } from '@/api/publicCatalog'
import BrandMark from '@/components/BrandMark'
import { useI18n } from '@/i18n/useI18n'
import AuthIllustration from './AuthIllustration'

interface Chip {
  key: string
  name: string
  count: number
  hue: string
  x: number
  y: number
  delay: number
}

// Where the provider cards float (left column, then right column). Alternating keeps the scene balanced.
const SLOTS = [
  { x: 60, y: 90 },
  { x: 1200, y: 90 },
  { x: 60, y: 560 },
  { x: 1200, y: 600 },
  { x: 60, y: 700 },
  { x: 1200, y: 740 },
]

const KNOWN: Record<string, { name: string; hue: string }> = {
  openai: { name: 'OpenAI', hue: '#10a37f' },
  anthropic: { name: 'Anthropic', hue: '#d97757' },
  google: { name: 'Google', hue: '#4285f4' },
  gemini: { name: 'Gemini', hue: '#4285f4' },
  deepseek: { name: 'DeepSeek', hue: '#4d6bfe' },
  qwen: { name: 'Qwen', hue: '#7c5cff' },
  alibaba: { name: 'Alibaba', hue: '#ff6a00' },
  meta: { name: 'Meta', hue: '#0ea5e9' },
  mistral: { name: 'Mistral', hue: '#f97316' },
  xai: { name: 'xAI', hue: '#64748b' },
  moonshot: { name: 'Moonshot', hue: '#6366f1' },
  zhipu: { name: 'Zhipu', hue: '#2563eb' },
}

function describeProvider(id: string): { name: string; hue: string } {
  const known = KNOWN[id.toLowerCase()]
  if (known) return known
  let h = 0
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) % 360
  return { name: id.charAt(0).toUpperCase() + id.slice(1), hue: `hsl(${h} 65% 52%)` }
}

interface ProviderStat {
  id: string
  count: number
}

let providerCache: Promise<ProviderStat[]> | null = null

/** Real providers of the enabled catalog (public endpoint). Any failure means "show no cards", never fake ones. */
function loadProviders(): Promise<ProviderStat[]> {
  if (!providerCache) {
    providerCache = fetchPublicModels()
      .then((models) => {
        const counts = new Map<string, number>()
        for (const m of models) {
          if (m.enabled === false || !m.provider) continue
          counts.set(m.provider, (counts.get(m.provider) ?? 0) + 1)
        }
        return [...counts.entries()]
          .map(([id, count]) => ({ id, count }))
          .sort((a, b) => b.count - a.count || a.id.localeCompare(b.id))
          .slice(0, SLOTS.length)
      })
      .catch(() => {
        providerCache = null // allow a retry on the next visit
        return []
      })
  }
  return providerCache
}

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
export default function AuthChrome({ cards = true }: { cards?: boolean }) {
  const { t } = useI18n(['auth'])
  const [stats, setStats] = useState<ProviderStat[]>([])
  useEffect(() => {
    let alive = true
    if (!cards) return undefined
    void loadProviders().then((list) => {
      if (alive) setStats(list)
    })
    return () => {
      alive = false
    }
  }, [cards])
  const chips: Chip[] = stats.map((st, i) => {
    const d = describeProvider(st.id)
    const slot = SLOTS[i]
    return { key: st.id, name: d.name, count: st.count, hue: d.hue, x: slot.x, y: slot.y, delay: -i * 1.3 }
  })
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
          {chips.map((c) => (
            <path key={`w-${c.key}`} d={curve(c)} className="auth-backdrop__wire" stroke="url(#auth-wire)" />
          ))}
          {chips.map((c) => (
            <g key={c.key} transform={`translate(${c.x} ${c.y})`}>
              {/* the bobbing animation lives on the inner group: CSS transform would replace the translate above */}
              <g className="auth-backdrop__chip" style={{ animationDelay: `${c.delay}s` }}>
                <rect width={CHIP_W} height={CHIP_H} rx="16" className="auth-backdrop__chip-bg" />
                <circle cx="26" cy={CHIP_H / 2} r="13" fill={c.hue} opacity="0.95" />
                <text x="26" y={CHIP_H / 2 + 4.5} textAnchor="middle" className="auth-backdrop__chip-letter">
                  {c.name.charAt(0)}
                </text>
                <text x="50" y={CHIP_H / 2 - 3} className="auth-backdrop__chip-name">
                  {c.name.slice(0, 14)}
                </text>
                <text x="50" y={CHIP_H / 2 + 14} className="auth-backdrop__chip-sub">
                  {t('auth.modelsCount', { count: c.count })}
                </text>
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
