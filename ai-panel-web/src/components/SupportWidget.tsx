import { useEffect } from 'react'
import { supportApi } from '@/api/support'
import { startChatwoot } from '@/lib/chatwoot'
import { useUserStore } from '@/stores/user'

/** Mounts the Chatwoot live-chat bubble for the signed-in user when support is configured. */
export default function SupportWidget() {
  const uid = useUserStore((s) => s.userInfo?.id)
  const token = useUserStore((s) => s.token)

  useEffect(() => {
    if (!token || !uid) return
    let stop: (() => void) | undefined
    let cancelled = false
    supportApi
      .widget()
      .then((res) => {
        if (cancelled || !res.data?.enabled) return
        window.$chatwoot?.toggleBubbleVisibility('show')
        stop = startChatwoot(res.data)
      })
      .catch(() => undefined) // support is optional: never disturb the console
    return () => {
      cancelled = true
      stop?.()
    }
  }, [token, uid])

  return null
}
