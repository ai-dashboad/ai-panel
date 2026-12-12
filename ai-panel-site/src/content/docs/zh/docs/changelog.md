---
title: 更新日志
description: 在哪里查看 AI Panel 的发布说明。
---

权威的更新日志是 [GitHub Releases](https://github.com/ai-dashboad/ai-panel/releases) 列表。每个发布都带有说明，以及可用 `--version` 固定的容器镜像标签。

待带版本号的发布出现后，本页会汇总各版本的重要变化。在此之前：

## 未发布

以下是尚未进入打标签发布的进行中工作 —— 依赖它们之前请先对照仓库核实：

- 一键 VPS 安装脚本：Caddy HTTPS、可选的 Watchtower 自动升级，以及 `ai-panel` 辅助命令。
- 控制台内更新提示与 **Upgrade now**（配合 Watchtower）。
- 加固的首次启动管理员密码（`AI_PANEL_ADMIN_PASSWORD`）与 `admin-reset-password` 命令。
- 在线支付适配器（Stripe、支付宝、微信支付、USDT、易支付兼容），由运营方配置。
- 只读的公开演示模式（`AI_PANEL_MODE=demo`）。

## 更早

更早的里程碑记录在仓库的 [`docs/DELIVERY.md`](https://github.com/ai-dashboad/ai-panel/blob/main/docs/DELIVERY.md) 与 git 历史中。
