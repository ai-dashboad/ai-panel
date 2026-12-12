---
title: 备份与恢复
description: 备份与恢复 SQLite 数据卷，以及还需要妥善保管什么。
---

默认情况下，所有数据 —— 用户、Panel 密钥、渠道密钥、目录、用量、订单 —— 都在 `/data` 卷里的一个 SQLite 文件中。备份它，其余都可以重建。

## 使用辅助命令

```bash
ai-panel backup          # 短暂停止网关以获得一致的拷贝，然后重启
ai-panel backup --hot    # 不停机（运行中直接拷贝）
ls /opt/ai-panel/backups
```

备份写入 `/opt/ai-panel/backups/ai-panel-data-<时间戳>.tar.gz`（权限 `600`），保留最新十份。`ai-panel upgrade` 会自动备份一次。

恢复（会替换**全部**当前数据）：

```bash
ai-panel restore /opt/ai-panel/backups/ai-panel-data-20261212-081500.tar.gz
```

它会停止网关、替换数据卷内容、修正属主，重新启动并等待健康。

## 定时执行

```text
# /etc/cron.d/ai-panel-backup — 每天 03:15 备份，然后拷到异地
15 3 * * * root /usr/local/bin/ai-panel backup >/dev/null 2>&1 && rclone copy /opt/ai-panel/backups remote:ai-panel-backups
```

只存在同一块磁盘上的备份不算备份。请拷贝到服务器之外。

## 手动方式（不用辅助命令）

```bash
docker compose stop gateway
docker run --rm -v ai-panel_gateway_data:/data:ro -v "$PWD":/backup alpine \
  tar czf /backup/ai-panel-data.tar.gz -C /data .
docker compose start gateway
```

卷名是 `<compose 项目名>_gateway_data`（用 `docker volume ls` 确认）。

## 还要保管什么

- **`.env`** —— 尤其是 `JWT_SECRET`。丢失后所有控制台登录会失效（用户需重新登录）。无需与他人共享。
- **把备份当作机密。**其中含有上游渠道密钥和用户数据。
- **Caddy 证书**（`caddy_data` 卷）丢失后会自动重新签发。

## MySQL 安装

使用常规数据库工具（`mysqldump`、快照）。此时 `/data` 卷里几乎没有重要内容。

## 演练恢复

在需要之前，先在一台临时机器上完整恢复一次。
