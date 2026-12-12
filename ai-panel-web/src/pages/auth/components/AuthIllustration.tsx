import type { ReactNode } from 'react'

/** Deterministic star field so the artwork does not jump between renders. */
const STARS = (() => {
  let seed = 7
  const rnd = () => {
    seed = (seed * 16807) % 2147483647
    return seed / 2147483647
  }
  return Array.from({ length: 70 }, () => ({
    x: Math.round(rnd() * 1440),
    y: Math.round(rnd() * 520),
    r: 0.8 + rnd() * 1.6,
    d: rnd() * 5,
  }))
})()

interface IslandProps {
  x: number
  y: number
  scale?: number
  delay?: number
  children?: ReactNode
}

/** A floating island: grassy top, hanging rock, soft glow underneath. `children` are drawn on the grass line (y = 0). */
function Island({ x, y, scale = 1, delay = 0, children }: IslandProps) {
  return (
    <g transform={`translate(${x} ${y}) scale(${scale})`}>
      <g className="auth-ill__float" style={{ animationDelay: `${delay}s` }}>
        <ellipse cx="0" cy="190" rx="110" ry="14" className="auth-ill__shadow" />
        <path
          d="M -150 6 C -140 70 -80 100 -48 150 C -30 178 -8 196 6 210 C 18 186 40 168 70 140 C 112 104 146 70 150 6 Z"
          fill="url(#ill-rock)"
        />
        <path d="M -60 60 L -48 98 M 20 70 L 34 120 M 70 50 L 62 92" className="auth-ill__crack" />
        <ellipse cx="0" cy="6" rx="150" ry="30" fill="url(#ill-grass)" />
        <ellipse cx="0" cy="0" rx="150" ry="28" fill="url(#ill-grass-top)" />
        {children}
      </g>
    </g>
  )
}

function Pine({ x, h = 54, w = 22 }: { x: number; h?: number; w?: number }) {
  return (
    <g transform={`translate(${x} 4)`}>
      <rect x="-2" y="-6" width="4" height="10" className="auth-ill__trunk" />
      <path d={`M 0 ${-h} L ${w} -8 L ${-w} -8 Z`} className="auth-ill__pine" />
      <path d={`M 0 ${-h - 16} L ${w * 0.7} ${-h * 0.45} L ${-w * 0.7} ${-h * 0.45} Z`} className="auth-ill__pine-hi" />
    </g>
  )
}

function Crystal({ x, h, w = 16, tilt = 0, alt = false }: { x: number; h: number; w?: number; tilt?: number; alt?: boolean }) {
  return (
    <g transform={`translate(${x} 2) rotate(${tilt})`} className="auth-ill__crystal">
      <path d={`M 0 ${-h} L ${w} ${-h * 0.35} L ${w * 0.6} 0 L ${-w * 0.6} 0 L ${-w} ${-h * 0.35} Z`} fill={alt ? 'url(#ill-crystal-b)' : 'url(#ill-crystal-a)'} />
      <path d={`M 0 ${-h} L ${w * 0.15} 0 L ${-w * 0.6} 0 L ${-w} ${-h * 0.35} Z`} fill="#fff" opacity="0.18" />
    </g>
  )
}

function Cloud({ x, y, s = 1, speed = 90, delay = 0 }: { x: number; y: number; s?: number; speed?: number; delay?: number }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`}>
      <g className="auth-ill__cloud" style={{ animationDuration: `${speed}s`, animationDelay: `${delay}s` }}>
        <ellipse cx="0" cy="0" rx="70" ry="16" />
        <ellipse cx="-30" cy="-10" rx="30" ry="16" />
        <ellipse cx="14" cy="-18" rx="36" ry="20" />
        <ellipse cx="46" cy="-6" rx="24" ry="12" />
      </g>
    </g>
  )
}

/** Decorative scene behind the auth card: starry sky, drifting clouds, floating crystal islands and layered hills. */
export default function AuthIllustration() {
  return (
    <svg
      className="auth-ill"
      viewBox="0 0 1440 900"
      preserveAspectRatio="xMidYMax slice"
      focusable="false"
      aria-hidden
    >
      <defs>
        <linearGradient id="ill-rock" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="var(--ill-rock-a)" />
          <stop offset="1" stopColor="var(--ill-rock-b)" />
        </linearGradient>
        <linearGradient id="ill-grass" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="var(--ill-grass-a)" />
          <stop offset="1" stopColor="var(--ill-grass-b)" />
        </linearGradient>
        <linearGradient id="ill-grass-top" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="var(--ill-top-a)" />
          <stop offset="1" stopColor="var(--ill-top-b)" />
        </linearGradient>
        <linearGradient id="ill-crystal-a" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#a5b4ff" />
          <stop offset="1" stopColor="#5865f2" />
        </linearGradient>
        <linearGradient id="ill-crystal-b" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#f0abfc" />
          <stop offset="1" stopColor="#a855f7" />
        </linearGradient>
        <radialGradient id="ill-orb" cx="50%" cy="50%" r="50%">
          <stop offset="0" stopColor="var(--ill-orb)" stopOpacity="0.9" />
          <stop offset="0.45" stopColor="var(--ill-orb)" stopOpacity="0.25" />
          <stop offset="1" stopColor="var(--ill-orb)" stopOpacity="0" />
        </radialGradient>
        <linearGradient id="ill-beam" x1="0" y1="1" x2="0" y2="0">
          <stop offset="0" stopColor="#8f9bff" stopOpacity="0.5" />
          <stop offset="1" stopColor="#8f9bff" stopOpacity="0" />
        </linearGradient>
        <linearGradient id="ill-hill-far" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="var(--ill-far-a)" />
          <stop offset="1" stopColor="var(--ill-far-b)" />
        </linearGradient>
        <linearGradient id="ill-hill-mid" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="var(--ill-mid-a)" />
          <stop offset="1" stopColor="var(--ill-mid-b)" />
        </linearGradient>
        <linearGradient id="ill-hill-near" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="var(--ill-near-a)" />
          <stop offset="1" stopColor="var(--ill-near-b)" />
        </linearGradient>
      </defs>

      {/* sky: stars and a big soft orb */}
      <circle cx="1230" cy="250" r="260" fill="url(#ill-orb)" />
      <circle cx="210" cy="190" r="190" fill="url(#ill-orb)" opacity="0.55" />
      <g className="auth-ill__stars">
        {STARS.map((s, i) => (
          <circle key={i} cx={s.x} cy={s.y} r={s.r} style={{ animationDelay: `${s.d}s` }} />
        ))}
      </g>

      <Cloud x={420} y={150} s={1.1} speed={110} />
      <Cloud x={1010} y={110} s={0.8} speed={140} delay={-40} />
      <Cloud x={720} y={300} s={0.7} speed={170} delay={-90} />

      {/* far hills */}
      <path
        d="M0 640 C 120 590 200 560 320 590 C 440 620 520 560 640 560 C 780 560 860 620 1000 600 C 1130 580 1230 520 1440 580 L1440 900 L0 900 Z"
        fill="url(#ill-hill-far)"
      />

      {/* left island: crystal tower */}
      <Island x={150} y={330} scale={0.95} delay={0}>
        <Pine x={-92} h={50} w={20} />
        <Pine x={-62} h={36} w={16} />
        <Crystal x={10} h={120} w={22} tilt={-3} />
        <Crystal x={44} h={78} w={15} tilt={9} alt />
        <Crystal x={-20} h={62} w={13} tilt={-14} alt />
        <Pine x={96} h={42} w={18} />
      </Island>

      {/* right island: gateway ring with a beam of light */}
      <Island x={1300} y={420} scale={1.1} delay={-3}>
        <path d="M -40 0 L 40 0 L 120 -420 L -120 -420 Z" fill="url(#ill-beam)" className="auth-ill__beam" />
        <g transform="translate(0 -58)">
          <ellipse cx="0" cy="0" rx="46" ry="62" className="auth-ill__ring" />
          <ellipse cx="0" cy="0" rx="34" ry="50" className="auth-ill__ring-in" />
          <ellipse cx="0" cy="0" rx="30" ry="46" fill="url(#ill-orb)" />
        </g>
        <Pine x={-98} h={52} w={21} />
        <Pine x={-70} h={34} w={15} />
        <Crystal x={84} h={52} w={12} tilt={8} alt />
        <Crystal x={106} h={34} w={9} tilt={16} />
      </Island>

      {/* small satellite islands */}
      <Island x={420} y={640} scale={0.38} delay={-5}>
        <Crystal x={0} h={90} w={20} />
        <Pine x={-60} h={46} w={19} />
      </Island>
      <Island x={1040} y={150} scale={0.32} delay={-2}>
        <Pine x={-30} h={50} w={20} />
        <Crystal x={40} h={70} w={17} alt />
      </Island>

      {/* mid + near hills with village lights */}
      <path
        d="M0 720 C 140 680 260 690 380 720 C 520 756 640 700 780 690 C 940 680 1040 750 1190 730 C 1290 716 1370 690 1440 700 L1440 900 L0 900 Z"
        fill="url(#ill-hill-mid)"
      />
      <path
        d="M0 800 C 160 760 300 770 440 800 C 600 836 720 780 880 776 C 1040 772 1180 830 1300 810 C 1360 800 1410 784 1440 780 L1440 900 L0 900 Z"
        fill="url(#ill-hill-near)"
      />
      <g className="auth-ill__lights">
        {[
          [120, 770],
          [160, 780],
          [205, 768],
          [1210, 768],
          [1250, 780],
          [1300, 764],
          [1342, 776],
          [330, 790],
          [1090, 796],
        ].map(([x, y], i) => (
          <circle key={i} cx={x} cy={y} r="2.6" style={{ animationDelay: `${i * 0.7}s` }} />
        ))}
      </g>
    </svg>
  )
}
