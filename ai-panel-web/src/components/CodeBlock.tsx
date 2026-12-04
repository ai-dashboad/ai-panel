import { Button, message } from 'antd'
import { CopyOutlined } from '@ant-design/icons'

export default function CodeBlock({ code, language }: { code: string; language?: string }) {
  return (
    <div className="code-block">
      <div className="code-block__bar">
        <span>{language || 'code'}</span>
        <Button
          size="small"
          type="text"
          icon={<CopyOutlined />}
          onClick={async () => {
            await navigator.clipboard.writeText(code)
            message.success('已复制')
          }}
        >
          复制
        </Button>
      </div>
      <pre>
        <code>{code}</code>
      </pre>
    </div>
  )
}
