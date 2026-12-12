---
title: Console tour
description: What each console area does — dashboard, model pool, MCP, skills, prompts, sessions, alerts and more.
---

The console is a React app served by the same container. It supports English, 简体中文 and 日本語, and follows your system light / dark theme.

| Area | What it is for |
| --- | --- |
| **Dashboard** | Pool budget, balances and recent usage at a glance. |
| **Providers** | Upstream channels, API key pools, discovery, health. |
| **Models** | Catalog, prices, peak / off-peak, groups and multipliers. |
| **API Keys** | Create, regenerate, revoke Panel keys; client config downloads. |
| **Usage** | Per-call history with tokens and the charged amount. |
| **Users & Quota** (admin) | Users, roles, status, allocate balance, billing rate. |
| **Model Pool** (admin) | Total budget and what has been allocated / consumed. |
| **Top-up** | Request a top-up (CNY SKUs). |
| **Delivery** (admin) | Platforms, SKUs and orders for top-up fulfilment. |
| **Alerts** (admin) | Thresholds and webhook. |
| **MCP / Skills / Prompts / Sessions** | Stored configuration and history, below. |
| **Subscription requests** | A request / approval workflow for service plans (not a billing engine). |
| **Settings** | Profile, password, language and theme. |

## Alerts

Admins can configure thresholds for:

- **Model pool** remaining allocatable budget,
- **Provider** key quota remaining (percentage of daily quota) and providers with no active keys,
- **Employee** low balances,

plus an optional **webhook URL**. The gateway evaluates them every five minutes (and on demand with **Check now**), records events, and posts to the webhook when enabled.

## MCP, skills, prompts and sessions

- **MCP** — keep entries for MCP servers your team uses, with enable / disable toggles.
- **Skills** — store skills (agent instructions) and toggle them.
- **Prompts** — a reusable prompt library with toggles.
- **Sessions** — import or create conversation sessions (including from call logs), browse and delete them.

These are management and storage features alongside the gateway. They don't change how `/v1/*` requests are routed.

## Languages and themes

Switch language and theme from the console header or Settings. The preference is stored per browser.
