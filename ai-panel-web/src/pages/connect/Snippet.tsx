import { Button, message } from 'antd'
import { CheckOutlined, CopyOutlined } from '@ant-design/icons'
import { useState } from 'react'
import { maskInText } from '@/lib/connect'
import { useI18n } from '@/i18n/useI18n'

interface Props {
  title?: string
  /** Where the text goes (file path / "terminal"). Shown as a caption. */
  target?: string
  code: string
  language?: string
  /** Raw key to mask in the visible preview only; Copy always copies the real text. */
  maskKey?: string
  testId?: string
}

export default function Snippet({ title, target, code, language, maskKey, testId }: Props) {
  const { t } = useI18n(['connect'])
  const [copied, setCopied] = useState(false)
  const shown = maskKey ? maskInText(code, maskKey) : code

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
      message.success(t('connect.copy.done'))
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      message.error(t('connect.copy.failed'))
    }
  }

  return (
    <div className="cn-snippet" data-testid={testId}>
      <div className="cn-snippet__bar">
        <span className="cn-snippet__title">
          {title}
          {target && <code className="cn-snippet__target">{target}</code>}
        </span>
        <span className="cn-snippet__lang">{language}</span>
        <Button
          size="small"
          type="text"
          icon={copied ? <CheckOutlined /> : <CopyOutlined />}
          onClick={copy}
          aria-label={t('connect.copy.action')}
        >
          {copied ? t('connect.copy.done') : t('connect.copy.action')}
        </Button>
      </div>
      <pre>
        <code>{shown}</code>
      </pre>
    </div>
  )
}
