---
title: 安全加固清单
description: 在真实流量进入你的 AI Panel 之前，需要修改和核对的事项。
---

网关会看到每一条提示词，并持有你的上游密钥。邀请用户之前请逐项过一遍。

## 首次使用前

- [ ] **设置强管理员密码。**首次启动时用 `AI_PANEL_ADMIN_PASSWORD`，或用 `ai-panel passwd` 重置。如果当初没设置，种子 `admin` 账号使用的是公开的默认密码 —— 请立即修改。
- [ ] **设置 `JWT_SECRET`** 为至少 32 个随机字节（`openssl rand -base64 48`），绝不使用内置回退值。
- [ ] **只走 HTTPS。**安装脚本加 `--domain` 即可。使用自己的代理时，把 HTTP 重定向到 HTTPS，并考虑 HSTS。
- [ ] **关闭演示开关。**`AI_PANEL_DEMO_SEED=0`、`AI_PANEL_DEMO_CHAT=0`，且不设置 `AI_PANEL_MODE`。演示数据会写入示例账号，演示对话会返回预置回复而不调用任何上游。
- [ ] **清理示例账号。**如果实例是以默认管理员密码初始化的，可能存在一个密码公开的演示 `employee` 账号，请在 **Users** 中禁用或删除。演示模式下按设计存在公开的 `demo` 账号 —— 真实数据绝不要用演示模式。

## 网络

- [ ] 只开放 80/443（以及 SSH）。使用自己的代理时，把网关的 `8080` 绑定到 `127.0.0.1`。
- [ ] Docker socket 只挂给 Watchtower，别的容器不需要。不想让容器持有 socket 就跳过 Watchtower（`--no-watchtower`）。
- [ ] 在代理层对 `/api/v1/auth/login` 做限速；若 `/v1/*` 暴露在公网，同样限速。
- [ ] API 默认返回宽松的 CORS 头。如果只服务自家浏览器页面，请在代理层限制来源。

## 密钥与数据

- [ ] `.env` 权限为 `chmod 600`，属主 root，且不要提交到仓库。
- [ ] 把数据库备份当作机密（里面有渠道密钥）。
- [ ] 每个工具或每个人使用独立的 Panel 密钥，泄露时只需作废一把。
- [ ] 用分组倍率、计费倍率和用户额度限制风险敞口；配置低余额和模型池告警及 Webhook。
- [ ] 在服务商支持时，为上游密钥设置其自带的消费上限。

## 运维

- [ ] 保持更新 —— 见[升级](/zh/docs/upgrading/)，并订阅 GitHub 发布。
- [ ] 定时并演练[备份](/zh/docs/backup-restore/)。
- [ ] 留意 `docker logs ai-panel-gateway` 中的启动警告（例如默认密码警告）。
- [ ] 可选：导出 OpenTelemetry 数据，见[配置](/zh/docs/configuration/#可观测性可选)。

## 报告安全漏洞

请在 [GitHub](https://github.com/ai-dashboad/ai-panel/security) 上提交私有安全公告，而不是公开 issue。
