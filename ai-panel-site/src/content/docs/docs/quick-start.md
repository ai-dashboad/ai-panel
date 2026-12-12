---
title: Quick start
description: Install AI Panel on a Linux server, add an upstream key, issue a Panel key and make your first call.
---

This takes about five minutes on a fresh Linux VPS with a domain pointing at it. No domain yet? Skip `--domain` and use the server IP over plain HTTP just to evaluate.

## 1. Install

```bash
curl -fsSL https://docs.ai.dtok.io/install.sh | bash -s -- --domain ai.example.com --email you@example.com
```

The installer is idempotent. It will:

- install Docker + the compose plugin if they are missing (`--no-docker-install` to refuse);
- write `/opt/ai-panel/{.env,docker-compose.yml,Caddyfile}` with a random `JWT_SECRET` and a random first-boot admin password;
- start the gateway behind **Caddy** (automatic HTTPS via Let's Encrypt when `--domain` is given) and, unless you pass `--no-watchtower`, **Watchtower** for upgrades;
- install a helper command, `ai-panel`, for status, logs, upgrade, backup, restore and password reset.

:::tip[Read it before you run it]
Piping a script into a shell is a trust decision. Inspect it first: `curl -fsSL https://docs.ai.dtok.io/install.sh | less`. Use `--dry-run` to print every action without changing anything.
:::

At the end it prints the URL, the username `admin` and a **generated password shown only once**. Save it. You can reset it later with `ai-panel passwd`.

<details>
<summary>Prefer Docker Compose by hand?</summary>

See [Deploy](/docs/deploy/#option-b-your-own-docker-compose). The short version:

```bash
mkdir ai-panel && cd ai-panel
cat > .env <<EOF
JWT_SECRET=$(openssl rand -base64 48 | tr -d '\n')
AI_PANEL_ADMIN_PASSWORD=$(openssl rand -base64 18 | tr -d '\n')
EOF
# save docker-compose.yml from the Deploy page, then:
docker compose up -d
```

</details>

## 2. Sign in and add an upstream key

Open your URL and sign in as `admin`. On first login you may land on a short **setup** page; continue to the console.

1. Go to **Providers**.
2. Add (or enable) a provider such as OpenAI, Anthropic or DeepSeek and paste your **upstream API key**. This key stays on your server.
3. Make sure the models you want appear under **Models** and are enabled.

Without an upstream key, completion requests fail with `No upstream key available — configure Providers API keys`. That is expected on a fresh install.

## 3. Give someone quota

The **Model Pool** is the budget you can hand out. Open **Users & Quota** (admin), pick a user (or yourself) and allocate balance. Optionally set that user's **billing rate** (for example `1.5`). See [Users, keys & billing](/docs/users-keys-billing/).

## 4. Create a Panel key

Open **API Keys → Create**. Copy the `sk-…` key. The console can also download a Claude Code `settings.json`, an install script or a Cursor snippet for that key.

## 5. Make a call

```bash
curl https://ai.example.com/v1/chat/completions \
  -H "Authorization: Bearer sk-YOUR_PANEL_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Say hello"}]}'
```

Check **Usage** in the console: the call, its tokens and the charged amount appear there.

## Where to go next

- Connect your tools: [Claude Code](/docs/claude-code/), [Cursor](/docs/cursor/), [Codex CLI](/docs/codex/), [OpenAI SDK](/docs/openai-sdk/).
- Lock it down: [Security checklist](/docs/security/).
- Keep it alive: [Upgrading](/docs/upgrading/) and [Backup & restore](/docs/backup-restore/).
