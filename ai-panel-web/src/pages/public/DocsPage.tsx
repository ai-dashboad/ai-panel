import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Button, Space, Typography, message } from 'antd'
import { DownloadOutlined } from '@ant-design/icons'
import { fetchPublicModels } from '@/api/publicCatalog'
import type { CatalogModel } from '@/types/model'
import CodeBlock from '@/components/CodeBlock'
import { useI18n } from '@/i18n/useI18n'
import {
  claudeSettingsJson,
  cursorSnippet,
  downloadTextFile,
  installScript,
  shellEnvFile,
  siteUrls,
} from '@/lib/clientOnboard'
import './public.scss'

const PLACEHOLDER_KEY = 'sk-你的密钥'

function protocolLabel(p: string) {
  if (p === 'anthropic') return 'Anthropic'
  if (p === 'wand') return '图像/视频'
  return 'OpenAI'
}

export default function DocsPage() {
  const { t } = useI18n(['docs', 'common'])
  const origin = typeof window !== 'undefined' ? window.location.origin : 'https://ai.dtok.io'
  const [models, setModels] = useState<CatalogModel[]>([])

  useEffect(() => {
    fetchPublicModels()
      .then((list) => setModels(list.filter((m) => m.enabled !== false).slice(0, 24)))
      .catch(() => undefined)
  }, [])

  const urls = useMemo(() => siteUrls(origin), [origin])

  const toc = useMemo(
    () => [
      { id: 'quickstart', label: t('docs.quickstart') },
      { id: 'one-click', label: t('docs.oneClick') },
      { id: 'endpoints', label: t('docs.endpoints') },
      { id: 'models', label: t('docs.models') },
      { id: 'claude-code', label: t('docs.claudeCode') },
      { id: 'cursor', label: t('docs.cursor') },
      { id: 'sdk', label: t('docs.sdk') },
      { id: 'wand', label: t('docs.wand') },
      { id: 'clients', label: '桌面客户端' },
      { id: 'codex', label: 'Codex CLI' },
      { id: 'errors', label: '错误码' },
      { id: 'faq', label: '常见问题' },
    ],
    [t],
  )

  const [activeId, setActiveId] = useState('quickstart')
  useEffect(() => {
    const els = toc.map((i) => document.getElementById(i.id)).filter((e): e is HTMLElement => !!e)
    if (!els.length || typeof IntersectionObserver === 'undefined') return
    const io = new IntersectionObserver(
      (entries) => {
        const hit = entries.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0]
        if (hit) setActiveId(hit.target.id)
      },
      { rootMargin: '-80px 0px -65% 0px' },
    )
    els.forEach((el) => io.observe(el))
    return () => io.disconnect()
  }, [toc])

  const downloadTemplate = (kind: 'claude' | 'script' | 'env' | 'cursor') => {
    message.info(t('docs.placeholderKeyHint'))
    if (kind === 'claude') {
      downloadTextFile(
        'claude-settings.template.json',
        claudeSettingsJson(PLACEHOLDER_KEY, urls),
        'application/json;charset=utf-8',
      )
      return
    }
    if (kind === 'script') {
      downloadTextFile('ai-panel-setup.template.sh', installScript(PLACEHOLDER_KEY, urls), 'text/x-shellscript')
      return
    }
    if (kind === 'env') {
      downloadTextFile('ai-panel.template.env', shellEnvFile(PLACEHOLDER_KEY, urls))
      return
    }
    downloadTextFile('cursor-setup.template.txt', cursorSnippet(PLACEHOLDER_KEY, urls))
  }

  const openaiChat = `curl ${origin}/v1/chat/completions \\
  -H "Authorization: Bearer sk-你的密钥" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "gpt-4o-mini",
    "messages": [{"role":"user","content":"你好"}]
  }'`

  const anthropicMsg = `curl ${origin}/v1/messages \\
  -H "x-api-key: sk-你的密钥" \\
  -H "anthropic-version: 2023-06-01" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "claude-sonnet-4",
    "max_tokens": 1024,
    "messages": [{"role":"user","content":"你好"}]
  }'`

  const openaiSdk = `from openai import OpenAI

client = OpenAI(
    api_key="sk-你的密钥",
    base_url="${origin}/v1",
)

resp = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "你好"}],
)
print(resp.choices[0].message.content)`

  const claudeSettings = `{
  "env": {
    "ANTHROPIC_BASE_URL": "${origin}",
    "ANTHROPIC_AUTH_TOKEN": "sk-你的密钥",
    "ANTHROPIC_MODEL": "claude-sonnet-4",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "claude-opus-4",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "claude-sonnet-4",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "claude-3-5-haiku-20241022",
    "CLAUDE_CODE_SUBAGENT_MODEL": "claude-sonnet-4"
  }
}`

  const wandExample = `curl ${origin}/v1/images/generations \\
  -H "Authorization: Bearer sk-你的密钥" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "seedream-image-v5.5",
    "prompt": "a calm lakeside cabin at dusk",
    "size": "1024x1024"
  }'`

  return (
    <div className="public-page">
      <Typography.Title level={1}>{t('docs.title')}</Typography.Title>
      <p className="lead">
        一个 OpenAI / Anthropic 兼容入口。员工只需本站 <code>sk-…</code> 和 Base URL，即可接入 Claude Code /
        Cursor；上游厂商 Key 由管理员在 Providers 配置（自备）。价格见{' '}
        <Link to="/pricing">模型价格</Link>。
      </p>

      <div className="docs-layout">
        <aside className="docs-toc">
          {toc.map((item) => (
            <a key={item.id} href={`#${item.id}`} className={activeId === item.id ? 'is-active' : undefined} aria-current={activeId === item.id ? 'true' : undefined}>
              {item.label}
            </a>
          ))}
        </aside>

        <div className="docs-content">
          <section id="quickstart">
            <h2>快速开始</h2>
            <ol>
              <li>
                <Link to="/register">注册</Link>并登录账号。
              </li>
              <li>
                在控制台 <Link to="/api-keys">API Keys</Link> 创建密钥（只显示一次，请立即保存）。
              </li>
              <li>
                创建成功后可直接<strong>下载 Claude 配置 / 安装脚本</strong>，或一键复制 Cursor 配置——无需再去官方申请
                OpenAI / Anthropic Key。
              </li>
              <li>
                如需代充会员/额度，前往 <Link to="/recharge">代充</Link> 提交申请（管理员履约，无在线支付）。
              </li>
            </ol>
          </section>

          <section id="one-click">
            <h2>一键配置（推荐）</h2>
            <p>
              登录后在 <Link to="/api-keys">API Keys</Link> 创建密钥，弹窗内即可下载带<strong>真实 Key</strong>
              的配置。下面是公开模板（含占位符），方便先看文件结构：
            </p>
            <Space wrap size={[8, 8]} style={{ marginBottom: 12 }}>
              <Button icon={<DownloadOutlined />} onClick={() => downloadTemplate('claude')}>
                Claude settings.json 模板
              </Button>
              <Button type="primary" icon={<DownloadOutlined />} onClick={() => downloadTemplate('script')}>
                安装脚本模板
              </Button>
              <Button icon={<DownloadOutlined />} onClick={() => downloadTemplate('cursor')}>
                Cursor 说明模板
              </Button>
              <Button icon={<DownloadOutlined />} onClick={() => downloadTemplate('env')}>
                .env 模板
              </Button>
            </Space>
            <p>
              安装脚本会备份已有 <code>~/.claude/settings.json</code>，再写入本站 Base URL 与密钥；Cursor
              需在 Settings → Models 粘贴 Base URL（带 <code>/v1</code>）与 API Key。
            </p>
          </section>

          <section id="endpoints">
            <h2>接口地址</h2>
            <div className="endpoint-grid">
              <div className="endpoint-card">
                <div className="label">OpenAI 兼容</div>
                <code>{origin}/v1</code>
              </div>
              <div className="endpoint-card">
                <div className="label">Anthropic 兼容</div>
                <code>{origin}</code>
              </div>
            </div>
            <p>
              认证：<code>Authorization: Bearer sk-...</code> 或 <code>x-api-key: sk-...</code>
            </p>
            <p>
              支持：<code>/v1/chat/completions</code>、<code>/v1/messages</code>、<code>/v1/embeddings</code>、
              <code>/v1/images/generations</code>、<code>/v1/wand/*</code>、<code>/v1/models</code>
            </p>
          </section>

          <section id="models">
            <h2>模型与接口</h2>
            <p>
              请求里的 <code>model</code> 必须是本站模型名。标有 OpenAI 的可用 OpenAI 兼容接口；标有 Anthropic
              的可用 Anthropic Messages（Claude Code 需要）；标有图像/视频的请走 WAND / images 接口。
            </p>
            <div className="pricing-table-wrap">
              <table className="docs-table">
                <thead>
                  <tr>
                    <th>模型名</th>
                    <th>名称</th>
                    <th>接口</th>
                  </tr>
                </thead>
                <tbody>
                  {models.map((m) => (
                    <tr key={m.id}>
                      <td className="mono">
                        {m.id}
                      </td>
                      <td>{m.displayName}</td>
                      <td>
                        {(m.protocols?.length ? m.protocols : ['openai']).map(protocolLabel).join(' · ')}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p>
              完整价目与峰谷价见 <Link to="/pricing">模型价格</Link>。
            </p>
          </section>

          <section id="claude-code">
            <h2>Claude Code</h2>
            <p>
              接入时把模型换成本站支持 Anthropic 接口的模型。推荐写入
              <code> ~/.claude/settings.json</code>（控制台可一键下载，无需手改）：
            </p>
            <CodeBlock language="json" code={claudeSettings} />
            <p>或仅在当前终端临时设置：</p>
            <CodeBlock
              language="bash"
              code={`export ANTHROPIC_BASE_URL=${origin}
export ANTHROPIC_AUTH_TOKEN=sk-你的密钥
export ANTHROPIC_MODEL=claude-sonnet-4
claude`}
            />
          </section>

          <section id="cursor">
            <h2>Cursor</h2>
            <ol>
              <li>打开 Cursor → Settings → Models</li>
              <li>
                启用 OpenAI Compatible / Override，API Base 填 <code>{origin}/v1</code>
              </li>
              <li>
                API Key 填控制台创建的 <code>sk-...</code>（不是 OpenAI 官网 Key）
              </li>
              <li>
                模型名选本站目录中的，例如 <code>gpt-4o-mini</code>
              </li>
            </ol>
            <CodeBlock language="text" code={cursorSnippet(PLACEHOLDER_KEY, urls)} />
            <p>
              控制台创建 Key 后点「一键复制配置」可直接粘贴以上内容（已填入真实密钥）。
            </p>
          </section>

          <section id="sdk">
            <h2>SDK 示例</h2>
            <p>OpenAI 官方 SDK（修改 base_url）：</p>
            <CodeBlock language="python" code={openaiSdk} />
            <p>cURL · Chat Completions：</p>
            <CodeBlock language="bash" code={openaiChat} />
            <p>cURL · Anthropic Messages：</p>
            <CodeBlock language="bash" code={anthropicMsg} />
          </section>

          <section id="wand">
            <h2>图像与视频（WAND 接口）</h2>
            <p>
              标有「图像/视频」协议的模型可通过 <code>/v1/images/generations</code> 或
              <code> /v1/wand/*</code> 调用，按 token / 任务用量计费。
            </p>
            <CodeBlock language="bash" code={wandExample} />
          </section>

          <section id="clients">
            <h2>桌面客户端（Cherry Studio / Chatbox 等）</h2>
            <ol>
              <li>添加自定义 OpenAI 兼容供应商</li>
              <li>
                API Host 填 <code>{origin}/v1</code>
              </li>
              <li>API Key 填控制台创建的密钥</li>
              <li>
                模型名从 <Link to="/pricing">模型价格</Link> 复制
              </li>
            </ol>
          </section>

          <section id="codex">
            <h2>Codex CLI</h2>
            <p>使用 OpenAI 兼容模式时：</p>
            <CodeBlock
              language="bash"
              code={`export OPENAI_BASE_URL=${origin}/v1
export OPENAI_API_KEY=sk-你的密钥
# 按 CLI 文档指定本站模型名，例如 gpt-4o / gpt-4.1`}
            />
          </section>

          <section id="errors">
            <h2>错误码</h2>
            <ul>
              <li>
                <code>401</code>：密钥无效或未提供
              </li>
              <li>
                <code>403</code>：无权限或模型未授权
              </li>
              <li>
                <code>429</code>：速率限制
              </li>
              <li>
                <code>402</code> / 余额不足：请充值或联系管理员配额
              </li>
              <li>
                <code>5xx</code>：上游或网关异常，可重试
              </li>
            </ul>
          </section>

          <section id="faq">
            <h2>常见问题</h2>
            <ul>
              <li>
                <strong>和官方 API 有什么区别？</strong>
                协议兼容；计费、密钥、路由由本站网关统一管理。
              </li>
              <li>
                <strong>Claude Code 连不上？</strong>
                确认使用 Anthropic Base URL（不带 <code>/v1</code>），且模型支持 Anthropic 协议。可用控制台下载的
                settings.json / 安装脚本避免手误。
              </li>
              <li>
                <strong>Cursor 连不上？</strong>
                Base URL 必须带 <code>/v1</code>；Key 用本站 <code>sk-...</code>。
              </li>
              <li>
                <strong>峰谷价怎么算？</strong>
                以请求到达网关的北京时间为准；详见价格页说明。
              </li>
              <li>
                <strong>代充如何交付？</strong>
                提交申请后由管理员履约，可在代充页查看订单状态。
              </li>
            </ul>
          </section>
        </div>
      </div>
    </div>
  )
}
