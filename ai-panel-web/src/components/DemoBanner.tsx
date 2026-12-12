import { useEffect } from 'react'
import { useI18n } from '@/i18n/useI18n'
import { useDemoStore, useIsDemo } from '@/stores/demo'
import './DemoBanner.scss'

/**
 * Slim persistent banner shown only when GET /api/v1/system/mode reports "demo".
 * Publishes its height as --demo-banner-h so full-height layouts can subtract it.
 */
export default function DemoBanner() {
  const { t } = useI18n(['demo'])
  const load = useDemoStore((s) => s.load)
  const docsUrl = useDemoStore((s) => s.info.docsUrl)
  const isDemo = useIsDemo()

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    if (!isDemo) return undefined
    document.documentElement.style.setProperty('--demo-banner-h', '36px')
    return () => {
      document.documentElement.style.setProperty('--demo-banner-h', '0px')
    }
  }, [isDemo])

  if (!isDemo) return null

  return (
    <div className="demo-banner" role="status" data-testid="demo-banner">
      <span className="demo-banner__badge">Demo</span>
      <span className="demo-banner__text">
        {t('demo.banner.text')} · <span className="demo-banner__hint">{t('demo.banner.hint')}</span>
      </span>
      <a className="demo-banner__cta" href={docsUrl} target="_blank" rel="noreferrer">
        {t('demo.banner.cta')} →
      </a>
    </div>
  )
}
