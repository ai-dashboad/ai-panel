import { Button, Space, Typography, message } from 'antd'
import {
  CodeOutlined,
  CopyOutlined,
  DesktopOutlined,
  DownloadOutlined,
} from '@ant-design/icons'
import {
  claudeSettingsJson,
  codexSnippet,
  cursorSnippet,
  downloadTextFile,
  installScript,
  shellEnvFile,
  siteUrls,
} from '@/lib/clientOnboard'
import './ClientOnboardPanel.scss'

type Props = {
  apiKey: string
  compact?: boolean
}

export default function ClientOnboardPanel({ apiKey, compact }: Props) {
  const urls = siteUrls()

  const copy = async (text: string, ok: string) => {
    try {
      await navigator.clipboard.writeText(text)
      message.success(ok)
    } catch {
      message.error('复制失败，请改用下载')
    }
  }

  if (!apiKey) {
    return (
      <Typography.Text type="secondary">
        完整 Key 仅在创建或重新生成时可见。请先新建 / 重新生成后再下载配置。
      </Typography.Text>
    )
  }

  return (
    <div className={`client-onboard${compact ? ' compact' : ''}`}>
      <p className="onboard-lead">
        无需手填官方 OpenAI / Anthropic Key。用本站 <code>sk-...</code> 即可接入编程客户端。
      </p>

      <div className="onboard-grid">
        <article className="onboard-card">
          <header>
            <CodeOutlined />
            <div>
              <h3>Claude Code</h3>
              <p>下载 settings.json，或一键安装脚本写入 ~/.claude/</p>
            </div>
          </header>
          <Space wrap size={[8, 8]}>
            <Button
              icon={<DownloadOutlined />}
              onClick={() =>
                downloadTextFile(
                  'claude-settings.json',
                  claudeSettingsJson(apiKey, urls),
                  'application/json;charset=utf-8',
                )
              }
            >
              下载 settings.json
            </Button>
            <Button
              icon={<CopyOutlined />}
              onClick={() => copy(claudeSettingsJson(apiKey, urls), 'Claude 配置已复制')}
            >
              复制 JSON
            </Button>
            <Button
              type="primary"
              icon={<DownloadOutlined />}
              onClick={() =>
                downloadTextFile('ai-panel-setup.sh', installScript(apiKey, urls), 'text/x-shellscript')
              }
            >
              下载安装脚本
            </Button>
          </Space>
          <Typography.Paragraph type="secondary" className="hint">
            脚本会备份已有配置，写入 <code>~/.claude/settings.json</code> 与{' '}
            <code>~/.claude/ai-panel.env</code>。执行：
            <code> bash ~/Downloads/ai-panel-setup.sh</code>
          </Typography.Paragraph>
        </article>

        <article className="onboard-card">
          <header>
            <DesktopOutlined />
            <div>
              <h3>Cursor</h3>
              <p>Settings → Models → OpenAI Compatible / Override Base URL</p>
            </div>
          </header>
          <Space wrap size={[8, 8]}>
            <Button
              type="primary"
              icon={<CopyOutlined />}
              onClick={() => copy(cursorSnippet(apiKey, urls), 'Cursor 配置已复制')}
            >
              一键复制配置
            </Button>
            <Button
              icon={<DownloadOutlined />}
              onClick={() => downloadTextFile('ai-panel-cursor.txt', cursorSnippet(apiKey, urls))}
            >
              下载说明
            </Button>
          </Space>
          <div className="kv">
            <div>
              <span>Base URL</span>
              <code>{urls.openaiBase}</code>
            </div>
            <div>
              <span>API Key</span>
              <code>
                {apiKey.slice(0, 10)}…{apiKey.slice(-4)}
              </code>
            </div>
          </div>
        </article>

        <article className="onboard-card">
          <header>
            <CodeOutlined />
            <div>
              <h3>Codex / Shell</h3>
              <p>环境变量，适合 CLI 与脚本</p>
            </div>
          </header>
          <Space wrap size={[8, 8]}>
            <Button
              icon={<CopyOutlined />}
              onClick={() => copy(codexSnippet(apiKey, urls), 'Codex 环境变量已复制')}
            >
              复制 Codex
            </Button>
            <Button
              icon={<DownloadOutlined />}
              onClick={() => downloadTextFile('ai-panel.env', shellEnvFile(apiKey, urls))}
            >
              下载 .env
            </Button>
          </Space>
        </article>
      </div>
    </div>
  )
}
