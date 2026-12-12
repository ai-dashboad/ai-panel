---
title: Changelog
description: Where to find release notes for AI Panel.
---

The authoritative changelog is the list of [GitHub Releases](https://github.com/ai-dashboad/ai-panel/releases). Each release carries notes and the container image tag you can pin with `--version`.

This page will summarise notable changes per release once versioned releases are published. Until then:

## Unreleased

Work in progress that is not yet in a tagged release — verify against the repository before relying on it:

- One-click VPS installer with Caddy HTTPS, optional Watchtower auto-upgrade and the `ai-panel` helper command.
- In-console update notice and **Upgrade now** (with Watchtower).
- Hardened first-boot admin password (`AI_PANEL_ADMIN_PASSWORD`) and `admin-reset-password` command.
- Online payment adapters (Stripe, Alipay, WeChat Pay, USDT, Epay-compatible), operator-configured.
- Read-only public demo mode (`AI_PANEL_MODE=demo`).

## Earlier

Earlier milestones are tracked in the repository's [`docs/DELIVERY.md`](https://github.com/ai-dashboad/ai-panel/blob/main/docs/DELIVERY.md) and git history.
