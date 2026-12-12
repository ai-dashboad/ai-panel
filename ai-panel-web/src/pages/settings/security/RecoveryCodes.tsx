import { useState } from 'react'
import { Alert, Button, Checkbox, Space, message } from 'antd'
import { CopyOutlined, DownloadOutlined } from '@ant-design/icons'
import { useI18n } from '@/i18n/useI18n'

interface Props {
  codes: string[]
  /** Called once the user confirms they stored the codes. */
  onDone: () => void
}

/** Recovery codes are returned exactly once by the server: make saving them hard to skip. */
export default function RecoveryCodes({ codes, onDone }: Props) {
  const { t } = useI18n(['security'])
  const [saved, setSaved] = useState(false)
  const text = codes.join('\n')

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      message.success(t('security.recoveryCopied'))
    } catch {
      message.error(t('security.recoveryCopyFail'))
    }
  }

  const download = () => {
    const blob = new Blob([`${text}\n`], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'ai-panel-recovery-codes.txt'
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
  }

  return (
    <div data-testid="recovery-codes">
      <Alert type="warning" showIcon title={t('security.recoveryOnce')} style={{ marginBottom: 16 }} />
      <ol className="sec-codes" aria-label={t('security.recoveryTitle')}>
        {codes.map((c) => (
          <li key={c}>
            <code>{c}</code>
          </li>
        ))}
      </ol>
      <Space wrap style={{ marginBottom: 16 }}>
        <Button icon={<CopyOutlined />} onClick={() => void copy()} data-testid="recovery-copy">
          {t('security.recoveryCopy')}
        </Button>
        <Button icon={<DownloadOutlined />} onClick={download} data-testid="recovery-download">
          {t('security.recoveryDownload')}
        </Button>
      </Space>
      <div>
        <Checkbox checked={saved} onChange={(e) => setSaved(e.target.checked)} data-testid="recovery-saved">
          {t('security.recoverySaved')}
        </Checkbox>
      </div>
      <div style={{ marginTop: 16, textAlign: 'right' }}>
        <Button type="primary" disabled={!saved} onClick={onDone} data-testid="recovery-done">
          {t('security.recoveryDone')}
        </Button>
      </div>
    </div>
  )
}
