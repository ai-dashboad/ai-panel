import { INSTALL_CMD, IMAGE } from '../../config';

export const composeYaml = `services:
  ai-panel:
    image: ${IMAGE}
    restart: unless-stopped
    ports: ["8080:8080"]
    environment:
      JWT_SECRET: \${JWT_SECRET}
      AI_PANEL_ADMIN_PASSWORD: \${AI_PANEL_ADMIN_PASSWORD}
      DATABASE_DRIVER: sqlite
      DATABASE_DSN: file:/data/ai_panel.db?cache=shared&_fk=1
      AI_PANEL_DEMO_SEED: "0"
      AI_PANEL_DEMO_CHAT: "0"
    volumes:
      - ai_panel_data:/data
volumes:
  ai_panel_data:`;

export const installCmd = INSTALL_CMD;

export const clientSnippets: { lang: string; file: string; code: string }[] = [
  {
    lang: 'json',
    file: '~/.claude/settings.json',
    code: `{
  "env": {
    "ANTHROPIC_BASE_URL": "https://YOUR_HOST",
    "ANTHROPIC_AUTH_TOKEN": "sk-YOUR_PANEL_KEY"
  }
}`,
  },
  {
    lang: 'text',
    file: 'Cursor → Settings → Models',
    code: `OpenAI Base URL: https://YOUR_HOST/v1
OpenAI API Key:  sk-YOUR_PANEL_KEY
Model:           gpt-4o-mini   # any model from your catalog`,
  },
  {
    lang: 'bash',
    file: 'terminal',
    code: `export OPENAI_BASE_URL=https://YOUR_HOST/v1
export OPENAI_API_KEY=sk-YOUR_PANEL_KEY
codex`,
  },
  {
    lang: 'python',
    file: 'app.py',
    code: `from openai import OpenAI

client = OpenAI(
    api_key="sk-YOUR_PANEL_KEY",
    base_url="https://YOUR_HOST/v1",
)

resp = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "Hello"}],
)
print(resp.choices[0].message.content)`,
  },
  {
    lang: 'bash',
    file: 'terminal',
    code: `curl https://YOUR_HOST/v1/chat/completions \\
  -H "Authorization: Bearer sk-YOUR_PANEL_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Hello"}]}'`,
  },
];
