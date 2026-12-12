---
title: 升级
description: 通过 Watchtower 与控制台更新提示自动升级，或手动 docker compose pull。
---

AI Panel 通过拉取更新的容器镜像来升级。数据位于 `/data` 卷中，升级容器不会动它。

:::tip
升级前请先[备份](/zh/docs/backup-restore/)。`ai-panel upgrade` 会自动帮你做。
:::

## 自动升级（安装脚本默认）

默认运行安装脚本会加入 **Watchtower**，且仅作用于网关容器（只处理带有 `com.centurylinklabs.watchtower.enable=true` 标签的容器）。

- 它按间隔检查是否有新镜像（默认每 6 小时，即 `/opt/ai-panel/.env` 中的 `AI_PANEL_UPDATE_INTERVAL` 秒），发现后重建网关。
- 当 GitHub 上有更新的发布版本时，控制台会显示**更新提示**。管理员可点击 **Upgrade now** 立即触发 Watchtower。（Watchtower API 只在内部 Docker 网络中可达，并由生成的令牌保护。）
- 安装时加 `--no-watchtower` 可关闭，或设置 `AI_PANEL_WATCHTOWER=0` 后重跑安装脚本。
- 仅关闭版本检查：`AI_PANEL_UPDATE_CHECK=0`。

### 通道

| 通道 | 跟随什么 |
| --- | --- |
| `latest`（默认） | 每个新发布。 |
| `stable` | 当前 `X.Y` 版本线，只升补丁。用 `--channel stable` 选择。 |

用 `--version v0.2.0` 固定到确切版本。

## 辅助命令

```bash
ai-panel upgrade             # 拉取你当前标签的新镜像，备份数据，重启
ai-panel upgrade --no-backup
ai-panel version             # 当前运行版本
```

回滚或固定版本：

```bash
AI_PANEL_VERSION=v0.2.0 ai-panel upgrade
```

## 手动（任意 compose 环境）

```bash
cd /opt/ai-panel            # 或你的 compose 文件所在目录
docker compose pull
docker compose up -d
docker image prune -f       # 可选清理
curl -fsS https://YOUR_HOST/healthz
```

新版本启动时会自动执行数据库迁移。

## Coolify 与其他平台

请在平台里重新部署。控制台的 **Upgrade now** 依赖 Watchtower，在这些平台上不可用。

## 发布说明

新版本会发布在 [GitHub Releases](https://github.com/ai-dashboad/ai-panel/releases)。控制台里的更新提示依赖这些 release 的存在。
