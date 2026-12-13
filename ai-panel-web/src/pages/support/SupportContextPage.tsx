import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Alert, Skeleton, Tag } from 'antd'
import { supportApi, type CustomerContext } from '@/api/support'
import { useI18n } from '@/i18n/useI18n'
import { useResolvedTheme } from '@/theme/useResolvedTheme'
import './SupportContextPage.scss'

/** Chatwoot posts this to the iframe after we ask for it. */
interface ChatwootContext {
  contact?: { identifier?: string | null; email?: string | null }
}

function parseMessage(raw: unknown): ChatwootContext | null {
  try {
    const data = typeof raw === 'string' ? JSON.parse(raw) : raw
    const obj = data as { event?: string; data?: ChatwootContext }
    return obj && obj.event === 'appContext' ? (obj.data ?? null) : null
  } catch {
    return null
  }
}

const money = (n?: number) => `$${(n ?? 0).toFixed(2)}`

/**
 * Customer-360 panel embedded as a Chatwoot Dashboard App (docs/SUPPORT.md 4.2). No session: it is
 * authorised only by the `key` in the URL; the browser's own Chatwoot postMessage tells it which contact is open.
 */
export default function SupportContextPage() {
  const { t } = useI18n(['support'])
  useResolvedTheme()
  const [params] = useSearchParams()
  const key = params.get('key') ?? ''
  const [contact, setContact] = useState<{ identifier?: string; email?: string } | null>(() => {
    // direct visits / tests can pass the contact in the URL
    const identifier = params.get('identifier') ?? undefined
    const email = params.get('email') ?? undefined
    return identifier || email ? { identifier, email } : null
  })
  const [ctx, setCtx] = useState<CustomerContext | null>(null)
  const [state, setState] = useState<'idle' | 'loading' | 'forbidden' | 'error'>('idle')

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      const c = parseMessage(e.data)?.contact
      if (c) setContact({ identifier: c.identifier ?? undefined, email: c.email ?? undefined })
    }
    window.addEventListener('message', onMessage)
    // ask Chatwoot for the current conversation (no-op outside an iframe)
    window.parent?.postMessage('chatwoot-dashboard-app:fetch-info', '*')
    return () => window.removeEventListener('message', onMessage)
  }, [])

  useEffect(() => {
    if (!contact || !key) return
    let cancelled = false
    setState('loading')
    supportApi
      .context({ key, identifier: contact.identifier, email: contact.email })
      .then((res) => {
        if (cancelled) return
        setCtx(res.data)
        setState('idle')
      })
      .catch((err: { code?: number; response?: { status?: number } }) => {
        if (cancelled) return
        setState(err?.response?.status === 403 || err?.code === 403 ? 'forbidden' : 'error')
      })
    return () => {
      cancelled = true
    }
  }, [contact, key])

  let body: React.ReactNode
  if (!key || state === 'forbidden') {
    body = <Alert type="error" showIcon message={t('support.context.forbidden')} data-testid="ctx-forbidden" />
  } else if (!contact) {
    body = <p className="ctx__muted">{t('support.context.noContact')}</p>
  } else if (state === 'loading' && !ctx) {
    body = <Skeleton active />
  } else if (state === 'error') {
    body = <Alert type="error" showIcon message={t('support.context.forbidden')} />
  } else if (!ctx?.found || !ctx.user) {
    body = <p className="ctx__muted" data-testid="ctx-notfound">{t('support.context.notFound')}</p>
  } else {
    const u = ctx.user
    body = (
      <>
        {ctx.verified ? (
          <Tag color="success" data-testid="ctx-verified">{t('support.context.verified')}</Tag>
        ) : (
          <Alert type="warning" showIcon message={t('support.context.unverified')} data-testid="ctx-unverified" />
        )}
        <h2 className="ctx__name">{u.username}</h2>
        <div className="ctx__sub">
          {u.email} · {t('support.context.role')}: {u.role} · {t('support.context.since')}: {u.createdAt}
        </div>
        <div className="ctx__grid">
          <div><span>{t('support.context.balance')}</span><b data-testid="ctx-balance">{money(ctx.balance)}</b></div>
          <div><span>{t('support.context.granted')}</span><b>{money(ctx.totalGranted)}</b></div>
          <div><span>{t('support.context.spent')}</span><b>{money(ctx.totalSpent)}</b></div>
          <div><span>{t('support.context.keys')}</span><b>{ctx.activeKeys ?? 0}</b></div>
          <div><span>{t('support.context.requests')}</span><b>{ctx.requests7d ?? 0}</b></div>
          <div><span>{t('support.context.spend')}</span><b>{money(ctx.spend7d)}</b></div>
          <div><span>{t('support.context.telegram')}</span><b>{ctx.telegram ? t('support.context.yes') : t('support.context.no')}</b></div>
        </div>
        <h3 className="ctx__h">{t('support.context.orders')}</h3>
        {ctx.orders?.length ? (
          <ul className="ctx__orders" data-testid="ctx-orders">
            {ctx.orders.map((o) => (
              <li key={o.orderNo}>
                <code>{o.orderNo}</code>
                <span>{o.provider}</span>
                <span>{money(o.amountUsd)}</span>
                <Tag color={o.status === 'paid' ? 'success' : 'default'}>{o.status}</Tag>
                <span className="ctx__muted">{o.paidAt ?? o.createdAt}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="ctx__muted">{t('support.context.noOrders')}</p>
        )}
      </>
    )
  }

  return (
    <main className="ctx" data-testid="support-context">
      {body}
    </main>
  )
}
