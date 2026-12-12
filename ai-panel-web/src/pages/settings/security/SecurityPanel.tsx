import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, Button, Skeleton, message } from 'antd'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { authApi } from '@/api/auth'
import { useI18n } from '@/i18n/useI18n'
import { useAuthConfig } from '@/pages/auth/useAuthConfig'
import type { SecurityEvent, SecurityOverview } from '@/types/auth'
import TotpSection from './TotpSection'
import PasskeysSection from './PasskeysSection'
import OAuthSection from './OAuthSection'
import EventsSection from './EventsSection'
import './security.scss'

/** Account security: 2FA, passkeys, linked sign-in providers, recent sign-ins. */
export default function SecurityPanel() {
  const { t } = useI18n(['security'])
  const { config } = useAuthConfig()
  const [overview, setOverview] = useState<SecurityOverview | null>(null)
  const [events, setEvents] = useState<SecurityEvent[]>([])
  const [failed, setFailed] = useState(false)
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const linkResultHandled = useRef(false)

  const load = useCallback(async () => {
    try {
      const res = await authApi.security()
      setFailed(false)
      setOverview({
        hasPassword: res.data.hasPassword,
        totpEnabled: !!res.data.totpEnabled,
        recoveryCodesRemaining: res.data.recoveryCodesRemaining ?? 0,
        passkeys: res.data.passkeys ?? [],
        oauth: res.data.oauth ?? [],
      })
    } catch {
      setFailed(true)
    }
    // The activity list is best-effort: it must not hide the rest of the page.
    authApi
      .securityEvents()
      .then((res) => setEvents(Array.isArray(res.data) ? res.data : []))
      .catch(() => setEvents([]))
  }, [])

  // Return trip of an OAuth link flow: `?oauth_linked=<provider>` or `?oauth_error=<code>`.
  // The mount-time load() above already refreshes /users/me/security; here we only report and clean the URL.
  useEffect(() => {
    if (linkResultHandled.current) return
    const linked = searchParams.get('oauth_linked')
    const err = searchParams.get('oauth_error')
    if (!linked && !err) return
    linkResultHandled.current = true
    if (linked) {
      const name = config.oauth?.find((o) => o.id === linked)?.name || linked
      message.success(t('security.oauthLinkedOk', { name }))
    } else if (err) {
      const known = ['oauth_denied', 'oauth_failed', 'oauth_email_unverified', 'oauth_email_exists', 'oauth_disabled', 'oauth_already_linked']
      message.error(t(`security.oauthLinkError.${known.includes(err) ? err : 'unknown'}`))
    }
    const next = new URLSearchParams(searchParams)
    next.delete('oauth_linked')
    next.delete('oauth_error')
    const search = next.toString()
    navigate({ pathname: window.location.pathname, search: search ? `?${search}` : '' }, { replace: true })
  }, [searchParams, navigate, config.oauth, t])

  useEffect(() => {
    void load()
  }, [load])

  if (failed) {
    return (
      <Alert
        type="error"
        showIcon
        role="alert"
        title={t('security.loadFail')}
        action={<Button size="small" onClick={() => void load()}>{t('security.retry')}</Button>}
      />
    )
  }
  if (!overview) return <Skeleton active paragraph={{ rows: 6 }} />

  return (
    <div className="sec-panel" data-testid="security-panel">
      <h3 className="sec-heading">{t('security.title')}</h3>
      {(config.totp || overview.totpEnabled) && (
        <TotpSection overview={overview} canEnable={!!config.totp} onChanged={() => void load()} />
      )}
      <PasskeysSection overview={overview} enabled={!!config.passkey} onChanged={() => void load()} />
      <OAuthSection overview={overview} providers={config.oauth ?? []} onChanged={() => void load()} />
      <EventsSection events={events} />
    </div>
  )
}
