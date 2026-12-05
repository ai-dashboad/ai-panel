/** Generate client config snippets for Claude Code / Cursor / Codex. */

export type OnboardUrls = {
  /** Site origin, e.g. https://ai.dtok.io */
  origin: string
  /** OpenAI-compatible root, e.g. https://ai.dtok.io/v1 */
  openaiBase: string
  /** Anthropic-compatible root (no /v1), e.g. https://ai.dtok.io */
  anthropicBase: string
}

export const DEFAULT_MODELS = {
  openaiChat: 'gpt-4o-mini',
  claude: 'claude-sonnet-4',
  claudeOpus: 'claude-opus-4',
  claudeHaiku: 'claude-3-5-haiku-20241022',
} as const

export function siteUrls(origin = typeof window !== 'undefined' ? window.location.origin : ''): OnboardUrls {
  const o = origin.replace(/\/$/, '')
  return {
    origin: o,
    openaiBase: `${o}/v1`,
    anthropicBase: o,
  }
}

export function claudeSettingsJson(apiKey: string, urls: OnboardUrls = siteUrls()): string {
  return JSON.stringify(
    {
      env: {
        ANTHROPIC_BASE_URL: urls.anthropicBase,
        ANTHROPIC_AUTH_TOKEN: apiKey,
        ANTHROPIC_MODEL: DEFAULT_MODELS.claude,
        ANTHROPIC_DEFAULT_OPUS_MODEL: DEFAULT_MODELS.claudeOpus,
        ANTHROPIC_DEFAULT_SONNET_MODEL: DEFAULT_MODELS.claude,
        ANTHROPIC_DEFAULT_HAIKU_MODEL: DEFAULT_MODELS.claudeHaiku,
        CLAUDE_CODE_SUBAGENT_MODEL: DEFAULT_MODELS.claude,
      },
    },
    null,
    2,
  )
}

export function cursorSnippet(apiKey: string, urls: OnboardUrls = siteUrls()): string {
  return [
    '# Cursor → Settings → Models → OpenAI Compatible / Override',
    `OpenAI Base URL: ${urls.openaiBase}`,
    `OpenAI API Key:  ${apiKey}`,
    `推荐模型:         ${DEFAULT_MODELS.openaiChat}`,
    '',
    '# 或在终端（当前会话）:',
    `export OPENAI_BASE_URL=${urls.openaiBase}`,
    `export OPENAI_API_KEY=${apiKey}`,
  ].join('\n')
}

export function codexSnippet(apiKey: string, urls: OnboardUrls = siteUrls()): string {
  return [
    `export OPENAI_BASE_URL=${urls.openaiBase}`,
    `export OPENAI_API_KEY=${apiKey}`,
    `# 指定本站模型，例如: ${DEFAULT_MODELS.openaiChat}`,
  ].join('\n')
}

export function shellEnvFile(apiKey: string, urls: OnboardUrls = siteUrls()): string {
  return [
    `# AI Panel client env — source this file or copy into your shell profile`,
    `export OPENAI_BASE_URL=${urls.openaiBase}`,
    `export OPENAI_API_KEY=${apiKey}`,
    `export ANTHROPIC_BASE_URL=${urls.anthropicBase}`,
    `export ANTHROPIC_AUTH_TOKEN=${apiKey}`,
    `export ANTHROPIC_MODEL=${DEFAULT_MODELS.claude}`,
    '',
  ].join('\n')
}

/** One-shot installer: writes Claude settings + prints Cursor steps. */
export function installScript(apiKey: string, urls: OnboardUrls = siteUrls()): string {
  const settings = claudeSettingsJson(apiKey, urls)
  const envBody = shellEnvFile(apiKey, urls).trimEnd()
  // Heredoc terminators must not appear in payload.
  if (settings.includes('AI_PANEL_CLAUDE_EOF') || envBody.includes('AI_PANEL_ENV_EOF')) {
    throw new Error('refusing to embed unexpected heredoc marker')
  }
  return `#!/usr/bin/env bash
# AI Panel — one-shot client setup (Claude Code + env hints for Cursor/Codex)
set -euo pipefail

ORIGIN=${JSON.stringify(urls.origin)}
OPENAI_BASE=${JSON.stringify(urls.openaiBase)}
API_KEY=${JSON.stringify(apiKey)}

CLAUDE_DIR="\${HOME}/.claude"
SETTINGS="\${CLAUDE_DIR}/settings.json"

mkdir -p "\${CLAUDE_DIR}"
if [[ -f "\${SETTINGS}" ]]; then
  BACKUP="\${SETTINGS}.bak.\$(date +%Y%m%d%H%M%S)"
  cp "\${SETTINGS}" "\${BACKUP}"
  echo "已备份现有 Claude 配置 → \${BACKUP}"
fi

cat > "\${SETTINGS}" <<'AI_PANEL_CLAUDE_EOF'
${settings}
AI_PANEL_CLAUDE_EOF

ENV_FILE="\${CLAUDE_DIR}/ai-panel.env"
cat > "\${ENV_FILE}" <<'AI_PANEL_ENV_EOF'
${envBody}
AI_PANEL_ENV_EOF

echo ""
echo "✅ Claude Code 已写入: \${SETTINGS}"
echo "✅ 环境变量文件:     \${ENV_FILE}"
echo "   需要时可执行: source \${ENV_FILE}"
echo ""
echo "—— Cursor ——"
echo "Settings → Models → 打开 OpenAI Compatible / Override Base URL"
echo "  Base URL: \${OPENAI_BASE}"
echo "  API Key:  \${API_KEY}"
echo "  Model:    ${DEFAULT_MODELS.openaiChat}"
echo ""
echo "—— Codex CLI ——"
echo "  export OPENAI_BASE_URL=\${OPENAI_BASE}"
echo "  export OPENAI_API_KEY=\${API_KEY}"
echo ""
echo "文档: \${ORIGIN}/docs"
`
}

export function downloadTextFile(filename: string, content: string, mime = 'text/plain;charset=utf-8') {
  const blob = new Blob([content], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
