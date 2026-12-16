import { useEffect, useMemo, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { Alert, Button, Card, Input, Radio, Segmented, Select, Spin, Tabs, Tag, Tooltip, message } from 'antd'
import {
  ApiOutlined,
  CheckCircleFilled,
  CloseCircleFilled,
  CodeOutlined,
  CopyOutlined,
  DesktopOutlined,
  KeyOutlined,
  MessageOutlined,
  RobotOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons'
import type { ReactNode } from 'react'
import ChannelCardHead from '@/components/ChannelCardHead'
import { connectApi, type ConnectFamily, type ConnectMeta, type ConnectModel } from '@/api/connect'
import { useApiKeyStore } from '@/stores/apiKeys'
import { useIsDemo } from '@/stores/demo'
import { useI18n } from '@/i18n/useI18n'
import {
  CODEX_PROVIDER_ID,
  DEMO_PLACEHOLDER_KEY,
  KEY_ENV,
  claudeSettingsJson,
  claudeVars,
  codexToml,
  curlAnthropic,
  curlOpenAI,
  envExports,
  envPersist,
  geminiVars,
  guiFields,
  looksLikePanelKey,
  maskKey,
  mcpServersJson,
  nodeAnthropic,
  nodeOpenAI,
  opencodeJson,
  opencodeLegacyJson,
  pythonAnthropic,
  pythonOpenAI,
  runConnectionTest,
  type ConnectCtx,
  type ShellOs,
  type TestProtocol,
  type TestResult,
} from '@/lib/connect'
import { mcpApi, type MCPServer } from '@/api/mcp'
import { ccSwitchForApp, type CcSwitchApp } from '@/lib/ccswitch'
import Snippet from './Snippet'
import './ConnectPage.scss'

/** Navigation state from the API Keys page. Lives only in router memory; cleared right after read. */
export interface ConnectLocationState {
  apiKey?: string
  keyId?: string
}

const PLACEHOLDER_KEY = 'sk-YOUR_API_KEY'
const FAMILIES = ['claude', 'openai', 'gemini', 'other'] as const

function defaultOs(): ShellOs {
  return typeof navigator !== 'undefined' && /win/i.test(navigator.platform || navigator.userAgent) ? 'windows' : 'unix'
}

export default function ConnectPage() {
  const { t } = useI18n(['connect', 'common'])
  const location = useLocation()
  const navigate = useNavigate()
  const isDemo = useIsDemo()
  const { keys, fetchKeys } = useApiKeyStore()

  // Read the handed-over key exactly once (initial render) into component memory only.
  const [initial] = useState<ConnectLocationState>(() => (location.state as ConnectLocationState | null) ?? {})
  const [pasted, setPasted] = useState(initial.apiKey ?? '')
  const [fromRouter] = useState(Boolean(initial.apiKey))
  const [keyId, setKeyId] = useState<string | undefined>(initial.keyId)
  const [os, setOs] = useState<ShellOs>(defaultOs)
  const [hideKey, setHideKey] = useState(false)

  const [metaState, setMetaState] = useState<{ forKey?: string; tick: number; meta?: ConnectMeta; error?: string } | null>(
    null,
  )
  const [reloadTick, setReloadTick] = useState(0)
  const [chosen, setChosen] = useState<Partial<Record<(typeof FAMILIES)[number], string>>>({})
  const [mcpServers, setMcpServers] = useState<MCPServer[]>([])

  // Scrub the key out of the history entry so it is not kept in session history / on reload.
  useEffect(() => {
    if (location.state && (location.state as ConnectLocationState).apiKey) {
      navigate(location.pathname, { replace: true, state: null })
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    void fetchKeys().catch(() => undefined)
  }, [fetchKeys])

  useEffect(() => {
    void mcpApi
      .list()
      .then((res) => setMcpServers((res.data || []).filter((s) => s.enabled !== false)))
      .catch(() => setMcpServers([]))
  }, [])

  const trimmed = pasted.trim()
  const keyValid = isDemo || looksLikePanelKey(trimmed)
  const apiKey = isDemo ? DEMO_PLACEHOLDER_KEY : keyValid ? trimmed : PLACEHOLDER_KEY
  const hasRealKey = !isDemo && keyValid

  // Auto-match a pasted key to one of the user's keys by the public prefix/suffix (client-side only).
  const matchedKeyId = useMemo(() => {
    if (!hasRealKey) return undefined
    return keys.find((k) => {
      const m = /^(sk-[^.]+)\.\.\.(.+)$/.exec(k.keyPrefix)
      return !!m && trimmed.startsWith(m[1]) && trimmed.endsWith(m[2])
    })?.id
  }, [hasRealKey, trimmed, keys])
  const effectiveKeyId = keyId ?? matchedKeyId

  useEffect(() => {
    let cancelled = false
    connectApi
      .meta(effectiveKeyId)
      .then((res) => {
        if (cancelled) return
        setMetaState({ forKey: effectiveKeyId, tick: reloadTick, meta: res.data })
        setChosen({})
      })
      .catch((e: unknown) => {
        if (cancelled) return
        setMetaState({ forKey: effectiveKeyId, tick: reloadTick, error: e instanceof Error ? e.message : String(e) })
      })
    return () => {
      cancelled = true
    }
  }, [effectiveKeyId, reloadTick])

  const metaLoading = !metaState || metaState.forKey !== effectiveKeyId || metaState.tick !== reloadTick
  const meta = metaLoading ? null : (metaState?.meta ?? null)
  const metaError = metaLoading ? '' : (metaState?.error ?? '')

  const familyMap = useMemo(() => {
    const m = new Map<string, ConnectFamily>()
    meta?.families.forEach((f) => m.set(f.family, f))
    return m
  }, [meta])

  const allModels: ConnectModel[] = useMemo(() => meta?.families.flatMap((f) => f.models) ?? [], [meta])

  /** Options per selector. Claude Code may also use any Anthropic-protocol model from other families. */
  const optionsFor = (fam: (typeof FAMILIES)[number]): ConnectModel[] => {
    if (fam === 'claude') {
      return allModels.filter((m) => familyMap.get('claude')?.models.some((x) => x.id === m.id) || m.anthropicCompatible)
    }
    return familyMap.get(fam)?.models ?? []
  }
  const recommendedFor = (fam: (typeof FAMILIES)[number]): string => {
    const rec = familyMap.get(fam)?.recommended ?? ''
    if (rec || fam !== 'claude') return rec
    return optionsFor('claude')[0]?.id ?? ''
  }
  const modelFor = (fam: (typeof FAMILIES)[number]) => chosen[fam] ?? recommendedFor(fam)

  const ctx: ConnectCtx | null = meta
    ? {
        baseUrl: meta.baseUrl,
        openaiBase: meta.openaiBase,
        anthropicBase: meta.anthropicBase,
        apiKey,
        models: {
          claude: modelFor('claude'),
          openai: modelFor('openai'),
          gemini: modelFor('gemini'),
          other: modelFor('other'),
          tiers: meta.claudeTiers,
        },
      }
    : null

  const maskRaw = hideKey && hasRealKey ? apiKey : undefined

  // ---------- render ----------
  const header = (
    <header className="cn-hero">
      <div>
        <p className="cn-eyebrow">{t('connect.eyebrow')}</p>
        <h1>{t('connect.title')}</h1>
        <p className="cn-lede">{t('connect.lede')}</p>
      </div>
      <Button icon={<KeyOutlined />} onClick={() => navigate('/api-keys')}>
        {t('connect.manageKeys')}
      </Button>
    </header>
  )

  return (
    <div className="connect-page">
      {header}

      {isDemo && <Alert className="cn-block" type="info" showIcon title={t('connect.demo.notice')} />}

      <Card className="cn-card" title={t('connect.key.title')} size="small">
        {!isDemo && (
          <>
            {fromRouter && hasRealKey && (
              <Alert className="cn-block" type="success" showIcon title={t('connect.key.fromCreate')} />
            )}
            <div className="cn-keyrow">
              <Input.Password
                data-testid="connect-key-input"
                value={pasted}
                onChange={(e) => setPasted(e.target.value)}
                placeholder={t('connect.key.placeholder')}
                prefix={<KeyOutlined />}
                autoComplete="off"
                spellCheck={false}
                status={trimmed && !keyValid ? 'error' : undefined}
                aria-label={t('connect.key.pasteLabel')}
              />
              {pasted && (
                <Button onClick={() => setPasted('')}>{t('connect.key.clear')}</Button>
              )}
            </div>
            {trimmed && !keyValid && <p className="cn-error">{t('connect.key.invalid')}</p>}
            {!trimmed && <p className="cn-hint">{t('connect.key.hint')}</p>}
            <div className="cn-keyrow cn-keyrow--select">
              <span>{t('connect.key.scope')}</span>
              <Select
                allowClear
                style={{ minWidth: 260 }}
                placeholder={t('connect.key.scopePlaceholder')}
                value={effectiveKeyId}
                onChange={(v) => setKeyId(v)}
                options={keys.map((k) => ({ value: k.id, label: `${k.name} · ${k.keyPrefix}` }))}
              />
            </div>
          </>
        )}
        <p className="cn-hint cn-hint--secure">
          <CheckCircleFilled /> {t('connect.key.security')}
        </p>
      </Card>

      {metaLoading && (
        <div className="cn-center">
          <Spin />
        </div>
      )}
      {metaError && (
        <Alert
          className="cn-block"
          type="error"
          showIcon
          title={t('connect.meta.error')}
          description={metaError}
          action={<Button size="small" onClick={() => setReloadTick((n) => n + 1)}>{t('connect.meta.retry')}</Button>}
        />
      )}

      {meta && ctx && (
        <>
          <Card className="cn-card" title={t('connect.endpoints.title')} size="small">
            <div className="cn-fields">
              <CopyField label={t('connect.endpoints.openai')} value={meta.openaiBase} testId="connect-openai-base" />
              <CopyField
                label={t('connect.endpoints.anthropic')}
                value={meta.anthropicBase}
                testId="connect-anthropic-base"
              />
            </div>
            <p className="cn-hint">
              {t(`connect.endpoints.source.${meta.baseUrlSource}`)}
              {meta.baseUrlSource !== 'env' && ` ${t('connect.endpoints.sourceTip')}`}
            </p>
          </Card>

          <Card className="cn-card" title={t('connect.models.title')} size="small">
            {meta.keyRestricted && (
              <Alert className="cn-block" type="info" showIcon title={t('connect.models.restricted')} />
            )}
            <div className="cn-models">
              {FAMILIES.map((fam) => {
                const opts = optionsFor(fam)
                return (
                  <div key={fam} className="cn-model-col">
                    <label>
                      {t(`connect.models.${fam}`)}
                      <Tag className="cn-count">{opts.length}</Tag>
                    </label>
                    <Select
                      showSearch
                      disabled={opts.length === 0}
                      value={modelFor(fam) || undefined}
                      placeholder={t('connect.models.none')}
                      onChange={(v) => setChosen((c) => ({ ...c, [fam]: v }))}
                      options={opts.map((m) => ({
                        value: m.id,
                        label: m.id === recommendedFor(fam) ? `${m.id} · ${t('connect.models.recommended')}` : m.id,
                      }))}
                      data-testid={`connect-model-${fam}`}
                    />
                  </div>
                )
              })}
            </div>
          </Card>

          <OutputBudgetCard
            models={allModels}
            selectedId={modelFor('claude') || modelFor('openai') || modelFor('other') || ''}
          />

          {mcpServers.length > 0 && (
            <Card className="cn-card" title={t('connect.mcp.title')} size="small" data-testid="connect-mcp">
              <p className="cn-hint">{t('connect.mcp.hint')}</p>
              <Snippet
                title={t('connect.mcp.file')}
                target="mcp.json"
                code={mcpServersJson(mcpServers)}
                language="json"
                testId="snippet-mcp"
              />
            </Card>
          )}

          <Alert
            className="cn-block"
            type="info"
            showIcon
            message={t('connect.notifyTip')}
            action={
              <Button size="small" onClick={() => navigate('/settings/notifications')}>
                {t('connect.notifyTipAction')}
              </Button>
            }
            data-testid="connect-notify-tip"
          />

          <div className="cn-toolbar">
            <Segmented
              value={os}
              onChange={(v) => setOs(v as ShellOs)}
              options={[
                { value: 'unix', label: t('connect.os.unix') },
                { value: 'windows', label: t('connect.os.windows') },
              ]}
            />
            {hasRealKey && (
              <Button size="small" type={hideKey ? 'primary' : 'default'} onClick={() => setHideKey((v) => !v)}>
                {hideKey ? t('connect.preview.show') : t('connect.preview.hide')}
              </Button>
            )}
            {!hasRealKey && !isDemo && <Tag color="warning">{t('connect.key.placeholderTag')}</Tag>}
          </div>

          <Tabs
            className="cn-tabs"
            items={[
              {
                key: 'claude',
                label: 'Claude Code',
                children: <ClaudeTab ctx={ctx} os={os} mask={maskRaw} meta={meta} isDemo={isDemo} />,
              },
              {
                key: 'codex',
                label: 'Codex CLI',
                children: <CodexTab ctx={ctx} os={os} mask={maskRaw} isDemo={isDemo} />,
              },
              {
                key: 'gemini',
                label: 'Gemini CLI',
                children: <GeminiTab ctx={ctx} os={os} mask={maskRaw} meta={meta} isDemo={isDemo} />,
              },
              {
                key: 'opencode',
                label: 'OpenCode',
                children: <OpenCodeTab ctx={ctx} os={os} mask={maskRaw} />,
              },
              {
                key: 'gui',
                label: t('connect.tabs.gui'),
                children: <GuiTab ctx={ctx} mask={maskRaw} />,
              },
              {
                key: 'sdk',
                label: 'SDK / curl',
                children: <SdkTab ctx={ctx} os={os} mask={maskRaw} />,
              },
            ]}
          />

          <TestCard ctx={ctx} meta={meta} models={allModels} enabled={hasRealKey} isDemo={isDemo} />
        </>
      )}
    </div>
  )
}

/* ------------------------------------------------------------------ */

function CopyField({
  label,
  value,
  secret,
  testId,
}: {
  label: string
  value: string
  secret?: boolean
  testId?: string
}) {
  const { t } = useI18n(['connect'])
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      message.success(t('connect.copy.done'))
    } catch {
      message.error(t('connect.copy.failed'))
    }
  }
  return (
    <div className="cn-field">
      <span className="cn-field__label">{label}</span>
      <code className="cn-field__value" data-testid={testId}>
        {secret ? maskKey(value) : value}
      </code>
      <Tooltip title={t('connect.copy.action')}>
        <Button size="small" type="text" icon={<CopyOutlined />} onClick={copy} aria-label={`${t('connect.copy.action')} ${label}`} />
      </Tooltip>
    </div>
  )
}

interface TabProps {
  ctx: ConnectCtx
  os: ShellOs
  mask?: string
}

function CcSwitchButton({
  app,
  ctx,
  disabled,
  reason,
}: {
  app: CcSwitchApp
  ctx: ConnectCtx
  disabled?: boolean
  reason?: string
}) {
  const { t } = useI18n(['connect'])
  const href = ccSwitchForApp(app, ctx, 'AI Panel')
  const btn = (
    <Button
      icon={<ThunderboltOutlined />}
      href={disabled ? undefined : href}
      disabled={disabled}
      data-testid={`ccswitch-${app}`}
    >
      {t('connect.ccswitch.button')}
    </Button>
  )
  return (
    <div className="cn-ccswitch">
      {disabled && reason ? <Tooltip title={reason}>{btn}</Tooltip> : btn}
      <span className="cn-hint">{t('connect.ccswitch.hint')}</span>
    </div>
  )
}

function ClaudeTab({
  ctx,
  os,
  mask,
  meta,
  isDemo,
}: TabProps & { meta: ConnectMeta; isDemo: boolean }) {
  const { t } = useI18n(['connect'])
  const [withModels, setWithModels] = useState(true)
  const vars = claudeVars(ctx, withModels)
  const noClaude = !ctx.models.claude
  return (
    <div className="cn-tab">
      <p className="cn-desc">{t('connect.claude.desc')}</p>
      {noClaude && <Alert className="cn-block" type="warning" showIcon title={t('connect.claude.noModel')} />}
      <Radio.Group
        className="cn-block"
        value={withModels}
        onChange={(e) => setWithModels(e.target.value)}
        options={[
          { value: true, label: t('connect.claude.withModels') },
          { value: false, label: t('connect.claude.minimal') },
        ]}
      />
      <Snippet
        title={t('connect.claude.envTitle')}
        target={os === 'windows' ? 'PowerShell' : 'bash / zsh'}
        code={envExports(os, vars)}
        language={os === 'windows' ? 'powershell' : 'bash'}
        maskKey={mask}
        testId="snippet-claude-env"
      />
      <Snippet
        title={t('connect.claude.settingsTitle')}
        target={os === 'windows' ? '%USERPROFILE%\\.claude\\settings.json' : '~/.claude/settings.json'}
        code={claudeSettingsJson(ctx, withModels)}
        language="json"
        maskKey={mask}
        testId="snippet-claude-settings"
      />
      <Snippet
        title={t('connect.claude.persistTitle')}
        code={envPersist(os, vars)}
        language={os === 'windows' ? 'powershell' : 'bash'}
        maskKey={mask}
      />
      <Alert className="cn-block" type="info" showIcon title={t('connect.claude.authNote')} />
      <CcSwitchButton app="claude" ctx={ctx} disabled={isDemo || !meta} />
    </div>
  )
}

function CodexTab({ ctx, os, mask, isDemo }: TabProps & { isDemo: boolean }) {
  const { t } = useI18n(['connect'])
  return (
    <div className="cn-tab">
      <p className="cn-desc">{t('connect.codex.desc', { id: CODEX_PROVIDER_ID })}</p>
      <Snippet
        title={t('connect.codex.tomlTitle')}
        target={os === 'windows' ? '%USERPROFILE%\\.codex\\config.toml' : '~/.codex/config.toml'}
        code={codexToml(ctx)}
        language="toml"
        testId="snippet-codex-toml"
      />
      <Snippet
        title={t('connect.codex.envTitle', { env: KEY_ENV })}
        target={os === 'windows' ? 'PowerShell' : 'bash / zsh'}
        code={envExports(os, { [KEY_ENV]: ctx.apiKey })}
        language={os === 'windows' ? 'powershell' : 'bash'}
        maskKey={mask}
        testId="snippet-codex-env"
      />
      <Snippet
        title={t('connect.codex.persistTitle')}
        code={envPersist(os, { [KEY_ENV]: ctx.apiKey })}
        language={os === 'windows' ? 'powershell' : 'bash'}
        maskKey={mask}
      />
      <Alert className="cn-block" type="info" showIcon title={t('connect.codex.note')} />
      <CcSwitchButton app="codex" ctx={ctx} disabled={isDemo} />
    </div>
  )
}

function GeminiTab({ ctx, os, mask, meta, isDemo }: TabProps & { meta: ConnectMeta; isDemo: boolean }) {
  const { t } = useI18n(['connect'])
  const unsupported = !meta.geminiNative
  return (
    <div className="cn-tab">
      <p className="cn-desc">{t('connect.gemini.desc')}</p>
      {unsupported && (
        <Alert
          className="cn-block"
          type="warning"
          showIcon
          title={t('connect.gemini.unsupportedTitle')}
          description={t('connect.gemini.unsupported')}
        />
      )}
      <Snippet
        title={t('connect.gemini.envTitle')}
        target={os === 'windows' ? 'PowerShell' : 'bash / zsh'}
        code={envExports(os, geminiVars(ctx))}
        language={os === 'windows' ? 'powershell' : 'bash'}
        maskKey={mask}
        testId="snippet-gemini-env"
      />
      <Alert className="cn-block" type="info" showIcon title={t('connect.gemini.httpsNote')} />
      <CcSwitchButton
        app="gemini"
        ctx={ctx}
        disabled={isDemo || unsupported}
        reason={unsupported ? t('connect.gemini.ccDisabled') : undefined}
      />
    </div>
  )
}

function OpenCodeTab({ ctx, os, mask }: TabProps) {
  const { t } = useI18n(['connect'])
  const [legacy, setLegacy] = useState(false)
  return (
    <div className="cn-tab">
      <p className="cn-desc">{t('connect.opencode.desc')}</p>
      <Radio.Group
        className="cn-block"
        value={legacy}
        onChange={(e) => setLegacy(e.target.value)}
        options={[
          { value: false, label: t('connect.opencode.current') },
          { value: true, label: t('connect.opencode.legacy') },
        ]}
      />
      <Snippet
        title="opencode.json"
        target={os === 'windows' ? '%USERPROFILE%\\.config\\opencode\\opencode.json' : '~/.config/opencode/opencode.json'}
        code={legacy ? opencodeLegacyJson(ctx) : opencodeJson(ctx)}
        language="json"
        testId="snippet-opencode"
      />
      <Snippet
        title={t('connect.opencode.envTitle', { env: KEY_ENV })}
        code={envExports(os, { [KEY_ENV]: ctx.apiKey })}
        language={os === 'windows' ? 'powershell' : 'bash'}
        maskKey={mask}
      />
      <Alert className="cn-block" type="info" showIcon title={t('connect.opencode.note')} />
    </div>
  )
}

const GUI_CLIENTS = ['cursor', 'cline', 'roo', 'cherry', 'chatbox', 'openwebui'] as const
type GuiClient = (typeof GUI_CLIENTS)[number]

const GUI_BRAND: Record<GuiClient, { icon: ReactNode; accent: string; ink?: 'light' | 'dark' }> = {
  cursor: { icon: <CodeOutlined aria-hidden />, accent: '#f0f6fc', ink: 'dark' },
  cline: { icon: <RobotOutlined aria-hidden />, accent: '#7c3aed' },
  roo: { icon: <ThunderboltOutlined aria-hidden />, accent: '#f59e0b', ink: 'dark' },
  cherry: { icon: <MessageOutlined aria-hidden />, accent: '#ec4899' },
  chatbox: { icon: <DesktopOutlined aria-hidden />, accent: '#0ea5e9' },
  openwebui: { icon: <ApiOutlined aria-hidden />, accent: '#10b981' },
}

function GuiTab({ ctx, mask }: { ctx: ConnectCtx; mask?: string }) {
  const { t } = useI18n(['connect'])
  const rows = guiFields(ctx)
  return (
    <div className="cn-tab">
      <p className="cn-desc">{t('connect.gui.desc')}</p>
      <div className="cn-gui-grid">
        {GUI_CLIENTS.map((c) => {
          const brand = GUI_BRAND[c]
          return (
            <Card
              key={c}
              size="small"
              className="cn-gui-card"
              title={
                <ChannelCardHead
                  title={t(`connect.gui.${c}.name`)}
                  subtitle={c}
                  icon={brand.icon}
                  accent={brand.accent}
                  ink={brand.ink}
                />
              }
              data-testid={`gui-${c}`}
            >
              <p className="cn-hint">{t(`connect.gui.${c}.steps`)}</p>
              {rows.map((r) => (
                <CopyFieldRaw
                  key={r.labelKey}
                  label={t(`connect.fields.${r.labelKey}`)}
                  value={r.value}
                  display={r.secret && mask ? maskKey(r.value) : r.value}
                />
              ))}
            </Card>
          )
        })}
      </div>
      <Alert className="cn-block" type="info" showIcon title={t('connect.gui.note')} />
    </div>
  )
}

function CopyFieldRaw({ label, value, display }: { label: string; value: string; display: string }) {
  const { t } = useI18n(['connect'])
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      message.success(t('connect.copy.done'))
    } catch {
      message.error(t('connect.copy.failed'))
    }
  }
  return (
    <div className="cn-field">
      <span className="cn-field__label">{label}</span>
      <code className="cn-field__value">{display}</code>
      <Button size="small" type="text" icon={<CopyOutlined />} onClick={copy} aria-label={`${t('connect.copy.action')} ${label}`} />
    </div>
  )
}

function SdkTab({ ctx, os, mask }: TabProps) {
  const { t } = useI18n(['connect'])
  const [lang, setLang] = useState<'curl' | 'python' | 'node'>('curl')
  const [proto, setProto] = useState<TestProtocol>('openai')
  const code =
    lang === 'curl'
      ? proto === 'openai'
        ? curlOpenAI(ctx, os)
        : curlAnthropic(ctx, os)
      : lang === 'python'
        ? proto === 'openai'
          ? pythonOpenAI(ctx)
          : pythonAnthropic(ctx)
        : proto === 'openai'
          ? nodeOpenAI(ctx)
          : nodeAnthropic(ctx)
  const language = lang === 'curl' ? (os === 'windows' ? 'powershell' : 'bash') : lang === 'python' ? 'python' : 'javascript'
  return (
    <div className="cn-tab">
      <div className="cn-toolbar">
        <Segmented
          value={lang}
          onChange={(v) => setLang(v as typeof lang)}
          options={[
            { value: 'curl', label: 'curl' },
            { value: 'python', label: 'Python' },
            { value: 'node', label: 'Node.js' },
          ]}
        />
        <Segmented
          value={proto}
          onChange={(v) => setProto(v as TestProtocol)}
          options={[
            { value: 'openai', label: 'OpenAI SDK' },
            { value: 'anthropic', label: 'Anthropic SDK' },
          ]}
        />
      </div>
      <Snippet title={t(`connect.sdk.${proto}`)} code={code} language={language} maskKey={mask} testId="snippet-sdk" />
      {proto === 'anthropic' && <Alert className="cn-block" type="info" showIcon title={t('connect.sdk.anthropicNote')} />}
    </div>
  )
}

function TestCard({
  ctx,
  meta,
  models,
  enabled,
  isDemo,
}: {
  ctx: ConnectCtx
  meta: ConnectMeta
  models: ConnectModel[]
  enabled: boolean
  isDemo: boolean
}) {
  const { t } = useI18n(['connect'])
  const [proto, setProto] = useState<TestProtocol>('openai')
  const [model, setModel] = useState<string>('')
  const [running, setRunning] = useState(false)
  const [result, setResult] = useState<TestResult | null>(null)

  const candidates = useMemo(
    () => (proto === 'anthropic' ? models.filter((m) => m.anthropicCompatible) : models),
    [models, proto],
  )
  const fallback =
    proto === 'anthropic'
      ? ctx.models.claude || candidates[0]?.id || ''
      : ctx.models.openai || ctx.models.other || ctx.models.claude || candidates[0]?.id || ''
  const effective = candidates.some((m) => m.id === model) ? model : fallback
  const url = proto === 'openai' ? meta.endpoints.chatCompletions : meta.endpoints.messages

  const run = async () => {
    setRunning(true)
    setResult(null)
    try {
      setResult(await runConnectionTest(ctx, proto, effective))
    } finally {
      setRunning(false)
    }
  }

  return (
    <Card
      className="cn-card"
      size="small"
      title={
        <>
          <ApiOutlined /> {t('connect.test.title')}
        </>
      }
    >
      <p className="cn-desc">{t('connect.test.desc')}</p>
      {isDemo && <Alert className="cn-block" type="info" showIcon title={t('connect.test.demo')} />}
      <div className="cn-toolbar">
        <Radio.Group
          value={proto}
          onChange={(e) => setProto(e.target.value)}
          options={[
            { value: 'openai', label: 'OpenAI /v1/chat/completions' },
            { value: 'anthropic', label: 'Anthropic /v1/messages' },
          ]}
        />
        <Select
          showSearch
          style={{ minWidth: 220 }}
          value={effective || undefined}
          onChange={setModel}
          options={candidates.map((m) => ({ value: m.id, label: m.id }))}
          placeholder={t('connect.models.none')}
          data-testid="connect-test-model"
        />
        <Button
          type="primary"
          loading={running}
          disabled={!enabled || !effective}
          onClick={run}
          data-testid="connect-test-run"
        >
          {t('connect.test.run')}
        </Button>
      </div>
      <p className="cn-hint">{t('connect.test.target', { url })}</p>
      {!enabled && !isDemo && <p className="cn-hint">{t('connect.test.needKey')}</p>}
      {result && <TestResultView result={result} url={url} />}
    </Card>
  )
}

function OutputBudgetCard({
  models,
  selectedId,
}: {
  models: ConnectModel[]
  selectedId: string
}) {
  const { t } = useI18n(['connect'])
  const m = models.find((x) => x.id === selectedId) ?? models.find((x) => !!x.maxOutputTokens) ?? models[0]
  const n = m?.maxOutputTokens
  if (!n || n <= 0) return null
  const envLine = `export MAX_OUTPUT_TOKENS=${n}`
  return (
    <Card className="cn-card" title={t('connect.budget.title')} size="small" data-testid="connect-output-budget">
      <p className="cn-hint">
        {t('connect.budget.hint', { model: m.id, n })}
      </p>
      <div className="cn-fields">
        <CopyField label={t('connect.budget.envLabel')} value={envLine} testId="connect-budget-env" />
      </div>
      <p className="cn-hint">{t('connect.budget.note')}</p>
    </Card>
  )
}

function TestResultView({ result, url }: { result: TestResult; url: string }) {
  const { t } = useI18n(['connect'])
  if (result.ok) {
    return (
      <Alert
        className="cn-block"
        type="success"
        showIcon
        icon={<CheckCircleFilled />}
        data-testid="connect-test-result"
        title={t('connect.test.ok', { ms: result.latencyMs, status: result.status })}
        description={result.reply ? t('connect.test.reply', { reply: result.reply }) : undefined}
      />
    )
  }
  const hint =
    result.kind === 'network'
      ? t('connect.test.hint.network', { url })
      : result.kind === 'timeout'
        ? t('connect.test.hint.timeout')
        : result.kind === 'http' && result.status === 401
          ? t('connect.test.hint.unauthorized')
          : result.kind === 'http' && result.status === 402
            ? t('connect.test.hint.quota')
            : result.kind === 'business'
            ? t('connect.test.hint.business')
            : result.kind === 'parse'
              ? t('connect.test.hint.parse')
              : t('connect.test.hint.http')
  return (
    <Alert
      className="cn-block"
      type="error"
      showIcon
      icon={<CloseCircleFilled />}
      data-testid="connect-test-result"
      title={t('connect.test.fail', { kind: t(`connect.test.kind.${result.kind}`), ms: result.latencyMs })}
      description={
        <div>
          {result.status ? <div>HTTP {result.status}</div> : null}
          {result.detail ? <code className="cn-detail">{result.detail}</code> : null}
          <div className="cn-hint">{hint}</div>
        </div>
      }
    />
  )
}
