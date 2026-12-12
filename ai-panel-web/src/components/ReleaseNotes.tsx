import type { ReactNode } from 'react'
import { theme as antdTheme } from 'antd'

/** Inline `code`, **bold** and bare URLs — no HTML injection (everything renders as React text). */
function renderInline(text: string, keyPrefix: string): ReactNode[] {
  const out: ReactNode[] = []
  const re = /(`[^`]+`|\*\*[^*]+\*\*|https?:\/\/[^\s)]+)/g
  let last = 0
  let m: RegExpExecArray | null
  let i = 0
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index))
    const tok = m[0]
    const key = `${keyPrefix}-${i++}`
    if (tok.startsWith('`')) out.push(<code key={key}>{tok.slice(1, -1)}</code>)
    else if (tok.startsWith('**')) out.push(<strong key={key}>{tok.slice(2, -2)}</strong>)
    else
      out.push(
        <a key={key} href={tok} target="_blank" rel="noopener noreferrer">
          {tok}
        </a>,
      )
    last = m.index + tok.length
  }
  if (last < text.length) out.push(text.slice(last))
  return out
}

/** Markdown-lite renderer for GitHub release notes: headings, bullets, paragraphs. */
export default function ReleaseNotes({ source }: { source: string }) {
  const { token } = antdTheme.useToken()
  const lines = source.split('\n')
  const blocks: ReactNode[] = []
  let bullets: ReactNode[] = []
  const flush = (k: number) => {
    if (bullets.length) {
      blocks.push(
        <ul key={`ul-${k}`} style={{ margin: '4px 0 8px', paddingInlineStart: 20 }}>
          {bullets}
        </ul>,
      )
      bullets = []
    }
  }
  lines.forEach((raw, idx) => {
    const line = raw.trimEnd()
    const bullet = /^\s*[-*+]\s+(.*)$/.exec(line)
    const heading = /^\s{0,3}(#{1,6})\s+(.*)$/.exec(line)
    if (bullet) {
      bullets.push(<li key={`li-${idx}`}>{renderInline(bullet[1], `li${idx}`)}</li>)
      return
    }
    flush(idx)
    if (heading) {
      blocks.push(
        <div
          key={`h-${idx}`}
          style={{
            fontWeight: 600,
            marginTop: idx === 0 ? 0 : 10,
            fontSize: heading[1].length <= 2 ? token.fontSizeLG : token.fontSize,
          }}
        >
          {renderInline(heading[2], `h${idx}`)}
        </div>,
      )
    } else if (line.trim() === '') {
      return
    } else {
      blocks.push(
        <p key={`p-${idx}`} style={{ margin: '4px 0' }}>
          {renderInline(line, `p${idx}`)}
        </p>,
      )
    }
  })
  flush(lines.length)
  return (
    <div
      style={{
        maxHeight: 260,
        overflow: 'auto',
        padding: '10px 14px',
        borderRadius: token.borderRadius,
        background: token.colorFillQuaternary,
        border: `1px solid ${token.colorBorderSecondary}`,
        color: token.colorText,
        fontSize: token.fontSizeSM + 1,
        lineHeight: 1.6,
        wordBreak: 'break-word',
      }}
    >
      {blocks}
    </div>
  )
}
