import { useState } from 'react'
import { Button, Card, Popconfirm, message } from 'antd'
import { DiscordOutlined, GithubOutlined, GoogleOutlined, LinkOutlined } from '@ant-design/icons'
import { authApi } from '@/api/auth'
import { useI18n } from '@/i18n/useI18n'
import { describeError } from '@/pages/auth/authHelpers'
import type { AuthOAuthProvider, SecurityOverview } from '@/types/auth'

/** Where the backend returns to after the provider round trip. */
export const LINK_REDIRECT = '/settings/security'

function icon(id: string) {
  if (id === 'github') return <GithubOutlined aria-hidden />
  if (id === 'google') return <GoogleOutlined aria-hidden />
  if (id === 'discord') return <DiscordOutlined aria-hidden />
  return <LinkOutlined aria-hidden />
}

interface Props {
  overview: SecurityOverview
  providers: AuthOAuthProvider[]
  onChanged: () => void
}

export default function OAuthSection({ overview, providers, onChanged }: Props) {
  const { t } = useI18n(['security', 'demo'])
  const [busy, setBusy] = useState<string | null>(null)
  const linkedIds = new Set(overview.oauth.map((o) => o.provider))
  const available = providers.filter((p) => !linkedIds.has(p.id))
  const nameOf = (id: string) => providers.find((p) => p.id === id)?.name

  if (overview.oauth.length === 0 && providers.length === 0) return null

  const link = async (id: string) => {
    setBusy(`link:${id}`)
    try {
      const res = await authApi.oauthLinkStart(id, LINK_REDIRECT)
      window.location.assign(res.data.url)
    } catch (e) {
      message.error(describeError(e).demoReadOnly ? t('demo.readOnly.toast') : t('security.oauthLinkFail'))
      setBusy(null)
    }
  }

  const unlink = async (id: string) => {
    setBusy(`unlink:${id}`)
    try {
      await authApi.oauthUnlink(id)
      message.success(t('security.oauthUnlinked'))
      onChanged()
    } catch (e) {
      const info = describeError(e)
      message.error(
        info.demoReadOnly
          ? t('demo.readOnly.toast')
          : info.code === 409
            ? t('security.lastMethod')
            : t('security.oauthUnlinkFail'),
      )
    } finally {
      setBusy(null)
    }
  }

  return (
    <Card className="sec-card" title={t('security.oauthTitle')}>
      <p className="sec-desc">{t('security.oauthDesc')}</p>
      {overview.oauth.length === 0 ? (
        <p className="sec-empty">{t('security.oauthNone')}</p>
      ) : (
        <ul className="sec-list" data-testid="oauth-list">
          {overview.oauth.map((o) => {
            const name = o.displayName || nameOf(o.provider) || o.provider
            return (
              <li key={o.provider}>
                <span className="sec-list__icon">{icon(o.provider)}</span>
                <div className="sec-list__body">
                  <strong>{name}</strong>
                  {o.linkedAt && (
                    <span>{t('security.oauthLinkedAt', { time: new Date(o.linkedAt).toLocaleString() })}</span>
                  )}
                </div>
                <Popconfirm
                  title={t('security.oauthUnlinkConfirm', { name })}
                  okText={t('security.oauthUnlink')}
                  cancelText={t('security.cancel')}
                  okButtonProps={{ danger: true }}
                  onConfirm={() => void unlink(o.provider)}
                >
                  <Button danger type="text" loading={busy === `unlink:${o.provider}`} data-testid={`oauth-unlink-${o.provider}`}>
                    {t('security.oauthUnlink')}
                  </Button>
                </Popconfirm>
              </li>
            )
          })}
        </ul>
      )}
      {available.length > 0 && (
        <div className="sec-actions">
          {available.map((p) => (
            <Button
              key={p.id}
              icon={icon(p.id)}
              loading={busy === `link:${p.id}`}
              onClick={() => void link(p.id)}
              data-testid={`oauth-link-${p.id}`}
            >
              {t('security.oauthLink', { name: p.name || p.id })}
            </Button>
          ))}
        </div>
      )}
    </Card>
  )
}
