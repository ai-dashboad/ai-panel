import React from "react";
import { AbsoluteFill } from "remotion";
import { Bg } from "./components/Bg";
import { Mark } from "./components/Brand";
import { BrowserFrame } from "./components/BrowserFrame";
import type { Locale } from "./copy";
import { colors, fonts, gradient } from "./theme";

const T = {
  en: {
    l1: "Open-source",
    l2: "token relay & resale",
    sub: "One OpenAI / Anthropic-compatible endpoint. Bring your own upstream keys, set your own sell price, give every customer a key.",
    pills: ["BYOK upstream", "Sell price = cost × group × rate", "Top-up & orders", "Docker · offline"],
    features: [
      ["01", "One endpoint", "OpenAI + Anthropic compatible, streaming, tools, cross-protocol."],
      ["02", "Bring your keys", "Key pool, health checks, failover. Upstream keys encrypted."],
      ["03", "Set the price", "cost × group × customer rate. Peak, off-peak, cache prices."],
      ["04", "A key per customer", "Own balance, RPM / TPM limits, one-click Claude Code & Cursor config."],
      ["05", "Top-up & orders", "SKUs, orders, manual fulfilment, online payment channels."],
      ["06", "Self-host anywhere", "One-command install, offline bundles, health-gated upgrades."],
    ],
    featTitle: "Everything a token reseller needs",
  },
  zh: {
    l1: "开源",
    l2: "Token 中转与转卖",
    sub: "一个兼容 OpenAI / Anthropic 的入口。上游密钥自备，卖价自己定，每个客户一把密钥。",
    pills: ["上游密钥自备", "卖价 = 成本 × 分组 × 倍率", "充值与订单", "Docker · 离线安装"],
    features: [
      ["01", "一个入口", "兼容 OpenAI + Anthropic，流式、工具调用、跨协议转换。"],
      ["02", "上游自备", "号池、健康检查、自动切换，上游密钥加密存储。"],
      ["03", "卖价自定", "成本 × 分组 × 客户倍率，支持高峰低谷与缓存价。"],
      ["04", "客户独立密钥", "独立余额与 RPM / TPM 限速，Claude Code / Cursor 配置一键下载。"],
      ["05", "充值与订单", "SKU、订单、手动发货，内置在线支付渠道。"],
      ["06", "自建部署", "一条命令安装，支持内网离线包与带回滚的升级。"],
    ],
    featTitle: "转卖 Token 所需要的一切",
  },
};

export const HeroStill: React.FC<{ locale: Locale }> = ({ locale }) => {
  const t = T[locale];
  const zh = locale === "zh";
  return (
    <AbsoluteFill style={{ fontFamily: fonts.sans }}>
      <Bg />
      <div style={{ position: "absolute", left: 96, top: 120, display: "flex", alignItems: "center", gap: 18 }}>
        <Mark size={64} />
        <div style={{ color: colors.text, fontSize: 36, fontWeight: 700 }}>AI Panel</div>
      </div>
      <div style={{ position: "absolute", left: 96, top: 270, width: 860 }}>
        <div style={{ color: colors.text, fontSize: zh ? 100 : 98, fontWeight: 800, letterSpacing: zh ? 2 : -3, lineHeight: 1.05 }}>{t.l1}</div>
        <div
          style={{
            fontSize: zh ? 100 : 98,
            fontWeight: 800,
            letterSpacing: zh ? 2 : -3,
            lineHeight: 1.1,
            backgroundImage: gradient,
            WebkitBackgroundClip: "text",
            color: "transparent",
          }}
        >
          {t.l2}
        </div>
        <div style={{ marginTop: 34, color: colors.muted, fontSize: 30, lineHeight: 1.5, fontWeight: 500 }}>{t.sub}</div>
        <div style={{ marginTop: 40, display: "flex", flexWrap: "wrap", gap: 14 }}>
          {t.pills.map((p) => (
            <div key={p} style={{ padding: "10px 22px", borderRadius: 999, fontSize: 22, color: colors.text, background: colors.panel, border: `1px solid ${colors.panelBorder}`, fontWeight: 600 }}>
              {p}
            </div>
          ))}
        </div>
      </div>
      <div style={{ position: "absolute", left: 980, top: 190, transform: "perspective(2200px) rotateY(-9deg) rotateX(3deg)" }}>
        <BrowserFrame src={`shots/${locale}/01-dashboard.jpg`} width={880} url="ai.example.com/dashboard" kb={{ from: 1, to: 1 }} delay={-40} />
      </div>
      <div style={{ position: "absolute", left: 1060, top: 560, transform: "perspective(2200px) rotateY(-9deg) rotateX(3deg)" }}>
        <BrowserFrame src={`shots/${locale}/05-users.jpg`} width={720} url="ai.example.com/admin/users" kb={{ from: 1, to: 1 }} delay={-40} />
      </div>
      <div style={{ position: "absolute", left: 96, bottom: 70, fontFamily: fonts.mono, fontSize: 24, color: colors.muted }}>
        github.com/ai-dashboad/ai-panel · MIT · ai.dtok.io
      </div>
    </AbsoluteFill>
  );
};

export const OgStill: React.FC<{ locale: Locale }> = ({ locale }) => {
  const t = T[locale];
  const zh = locale === "zh";
  return (
    <AbsoluteFill style={{ fontFamily: fonts.sans }}>
      <Bg />
      <div style={{ position: "absolute", left: 64, top: 64, display: "flex", alignItems: "center", gap: 14 }}>
        <Mark size={48} />
        <div style={{ color: colors.text, fontSize: 28, fontWeight: 700 }}>AI Panel</div>
      </div>
      <div style={{ position: "absolute", left: 64, top: 190, width: 560 }}>
        <div style={{ color: colors.text, fontSize: zh ? 66 : 70, fontWeight: 800, letterSpacing: zh ? 1 : -2.5, lineHeight: 1.05 }}>{t.l1}</div>
        <div style={{ fontSize: zh ? 66 : 70, fontWeight: 800, letterSpacing: zh ? 1 : -2.5, lineHeight: 1.12, backgroundImage: gradient, WebkitBackgroundClip: "text", color: "transparent" }}>{t.l2}</div>
        <div style={{ marginTop: 22, color: colors.muted, fontSize: 22, lineHeight: 1.45 }}>{t.pills.slice(0, 3).join(" · ")}</div>
      </div>
      <div style={{ position: "absolute", left: 600, top: 120, transform: "perspective(1800px) rotateY(-10deg)" }}>
        <BrowserFrame src={`shots/${locale}/01-dashboard.jpg`} width={580} url="ai.example.com" kb={{ from: 1, to: 1 }} delay={-40} />
      </div>
      <div style={{ position: "absolute", left: 64, bottom: 44, fontFamily: fonts.mono, fontSize: 20, color: colors.muted }}>github.com/ai-dashboad/ai-panel</div>
    </AbsoluteFill>
  );
};

export const FeaturesStill: React.FC<{ locale: Locale }> = ({ locale }) => {
  const t = T[locale];
  return (
    <AbsoluteFill style={{ fontFamily: fonts.sans }}>
      <Bg />
      <div style={{ position: "absolute", left: 96, top: 90, color: colors.text, fontSize: 64, fontWeight: 800, letterSpacing: locale === "zh" ? 1 : -2 }}>{t.featTitle}</div>
      <div style={{ position: "absolute", left: 96, right: 96, top: 230, display: "grid", gridTemplateColumns: "repeat(3, 1fr)", gap: 28 }}>
        {t.features.map(([n, title, body]) => (
          <div key={n} style={{ padding: "34px 36px", borderRadius: 26, background: colors.panel, border: `1px solid ${colors.panelBorder}`, minHeight: 330 }}>
            <div style={{ fontSize: 56, fontWeight: 800, backgroundImage: gradient, WebkitBackgroundClip: "text", color: "transparent", letterSpacing: -2 }}>{n}</div>
            <div style={{ marginTop: 14, color: colors.text, fontSize: 40, fontWeight: 700 }}>{title}</div>
            <div style={{ marginTop: 14, color: colors.muted, fontSize: 25, lineHeight: 1.5 }}>{body}</div>
          </div>
        ))}
      </div>
    </AbsoluteFill>
  );
};
