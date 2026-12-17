import type { CSSProperties } from 'react'

type Badge = {
  href: string
  src: string
  alt: string
  rel: string
  title?: string
  height?: number
  width?: number
  imgStyle?: CSSProperties
  launchpadly?: string
  launchpadlyVariant?: string
}

const badges: Badge[] = [
  {
    href: 'https://webspot.app',
    src: 'https://webspot.app/featured-light.svg',
    alt: 'Featured on Webspot',
    rel: 'noopener noreferrer',
    height: 40,
  },
  {
    href: 'https://aihubs.ai',
    src: 'https://aihubs.ai/badge/featured-on-aihubs.svg',
    alt: 'Featured on AiHubs',
    rel: 'noopener',
    title: 'AiHubs - Discover The Best AI Tools',
    height: 40,
  },
  {
    href: 'https://fastlaunch.io',
    src: 'https://fastlaunch.io/images/badges/featured-light.svg',
    alt: 'Featured on FastLaunch',
    rel: 'noopener',
    height: 40,
  },
  {
    href: 'https://www.launchvault.dev',
    src: 'https://www.launchvault.dev/images/badges/launch-vault-badge.svg',
    alt: 'Featured on LaunchVault',
    rel: 'noopener',
    title: 'Featured on LaunchVault',
    height: 40,
  },
  {
    href: 'https://aihuntlist.com/tool/ai-panel',
    src: 'https://aihuntlist.com/badge-light.svg',
    alt: 'Featured on aihuntlist.com',
    rel: 'noopener noreferrer',
    height: 40,
  },
  {
    href: 'https://www.direct2app.com',
    src: 'https://www.direct2app.com/featured-light.svg',
    alt: 'Featured On Direct2App',
    rel: 'noopener',
    height: 40,
  },
  {
    href: 'https://startupbase.io/products/ai?utm_source=startupbase&utm_medium=badge&utm_campaign=launch-badge-light',
    src: 'https://statics.startupbase.io/site/badges/launched-on-sb.svg',
    alt: 'Launched on StartupBase',
    rel: 'noopener noreferrer',
    height: 40,
  },
  {
    href: 'https://askaiforit.com/tools/ai-panel',
    src: 'https://askaiforit.com/badges/badge-3.svg',
    alt: 'Listed on Ask AI For It',
    rel: 'noopener',
    height: 40,
  },
  {
    href: 'https://findyouragent.ai',
    src: 'https://findyouragent.ai/embed-badge-gradient.svg',
    alt: 'FindYourAgent',
    rel: 'noopener',
    height: 40,
  },
  {
    href: 'https://unitelist.com/product/ai-panel',
    src: 'https://unitelist.com/assets/images/badge.png',
    alt: 'Listed on Unite List',
    rel: 'noopener',
    height: 54,
  },
  {
    href: 'https://startupvessel.com/product/ai-panel',
    src: 'https://startupvessel.com/assets/images/badge.png',
    alt: 'Listed on Startup Vessel',
    rel: 'noopener',
    height: 54,
  },
  {
    href: 'https://launchpadly.co/startup/ai-panel?ref=badge',
    src: 'https://launchpadly.co/embed/badges/startup/ai-panel.svg?variant=listed-on',
    alt: 'Launchpadly Startup Directory',
    rel: 'noopener noreferrer',
    width: 260,
    height: 48,
    imgStyle: { display: 'block', border: 0 },
    launchpadly: 'ai-panel',
    launchpadlyVariant: 'listed-on',
  },
  {
    href: 'https://toolrain.com/item/ai-panel',
    src: 'https://toolrain.com/badges/badge-listed-light.svg',
    alt: 'Listed on ToolRain',
    rel: 'noopener noreferrer',
    imgStyle: { height: 60, width: 'auto' },
  },
]

const links: [string, string][] = [
  ['AI Agents Directory', 'https://aiagentsdirectory.com/'],
  ['Neeed Directory', 'https://neeed.directory/'],
  ['Toolpilot', 'https://www.toolpilot.ai/'],
  ['Turbo0', 'https://turbo0.com/'],
  ['Dang.ai', 'https://dang.ai/'],
  ['AI for Developers', 'https://aifordevelopers.org/'],
  ['Fazier', 'https://fazier.com/'],
  ['StartupFame', 'https://startupfa.me/'],
  ['Altern.ai', 'https://altern.ai/'],
  ['OpenI AI时代', 'https://openi.cn/'],
  ['DeepLaunch', 'https://deeplaunch.io/'],
  ['FirstLook Tools', 'https://firstlook.tools/'],
  ['Dofollow.Tools', 'https://dofollow.tools/'],
  ['Self-Hosted Directory', 'https://self-hosted.directory/'],
  ['ShowMeBest AI', 'https://showmebest.ai/'],
  ['OpenHunts', 'https://openhunts.com/'],
  ['FoundrList', 'https://foundrlist.com/'],
  ['ShapelessAI', 'https://shapelessai.com/'],
  ['YourHack.ai', 'https://yourhack.ai/'],
  ['Uno Directory', 'https://uno.directory/'],
  ['Huzzler', 'https://huzzler.so/'],
  ['StartupTrusted', 'https://startuptrusted.com/'],
  ['Shipybara', 'https://shipybara.com/'],
  ['Realistic AI', 'https://realisticai.io/'],
  ['Okei AI Tools', 'https://okeiai.com/'],
  ['AiHeron', 'https://www.aiheron.com/'],
  ['T0 AI Tools Directory', 'https://t0ai.com'],
  ['AIMonstr', 'https://www.aimonstr.com'],
]

export default function FeaturedOn({ label }: { label: string }) {
  return (
    <section className="public-featured" aria-label={label}>
      <p className="public-featured__label">{label}</p>
      <div className="public-featured__badges">
        {badges.map((b) => (
          <a
            key={b.href}
            href={b.href}
            target="_blank"
            rel={b.rel}
            title={b.title}
            data-launchpadly-badge={b.launchpadly}
            data-launchpadly-badge-variant={b.launchpadlyVariant}
          >
            <img src={b.src} alt={b.alt} height={b.height} width={b.width} style={b.imgStyle} />
          </a>
        ))}
      </div>
      <ul className="public-featured__pills">
        {links.map(([name, href]) => (
          <li key={href}>
            <a href={href} target="_blank" rel="noopener">
              {name}
            </a>
          </li>
        ))}
      </ul>
    </section>
  )
}
