import React from "react";
import { AbsoluteFill, interpolate, useCurrentFrame } from "remotion";
import { Chapter } from "../components/Chapter";
import { Caption } from "../components/Caption";
import { COPY, type Locale } from "../copy";
import { colors, fonts, gradient } from "../theme";

const CMD = "curl -fsSL https://docs.ai.dtok.io/install.sh | sudo bash";

export const InstallScene: React.FC<{ locale: Locale }> = ({ locale }) => {
  const c = COPY[locale].install;
  const f = useCurrentFrame();
  const zh = locale === "zh";
  const typed = Math.floor(interpolate(f, [20, 78], [0, CMD.length], { extrapolateLeft: "clamp", extrapolateRight: "clamp" }));
  const done = f > 84;
  const steps = zh
    ? ["Docker 已就绪", "管理员密码已生成（只显示一次）", "HTTPS 已通过 Caddy 配置", "网关健康检查通过"]
    : ["Docker ready", "Admin password generated (shown once)", "HTTPS configured with Caddy", "Gateway healthy"];
  const offline = "sudo bash install.sh --offline --domain ai.corp.local --cert server.crt --key server.key";
  const off = interpolate(f, [150, 168], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <AbsoluteFill>
      <div style={{ position: "absolute", left: 96, top: 160 }}>
        <Chapter c={c} zh={zh} />
      </div>
      <div
        style={{
          position: "absolute",
          left: 760,
          top: 190,
          width: 1080,
          borderRadius: 18,
          overflow: "hidden",
          background: "#0a0a12",
          border: `1px solid ${colors.panelBorder}`,
          boxShadow: "0 40px 120px rgba(0,0,0,0.65), 0 0 90px rgba(99,102,241,0.18)",
        }}
      >
        <div style={{ height: 42, display: "flex", alignItems: "center", gap: 9, padding: "0 18px", background: "#12121c", borderBottom: `1px solid ${colors.panelBorder}` }}>
          {["#ff5f57", "#febc2e", "#28c840"].map((x) => (
            <span key={x} style={{ width: 12, height: 12, borderRadius: 6, background: x }} />
          ))}
          <span style={{ marginLeft: 16, color: colors.dim, fontFamily: fonts.mono, fontSize: 14 }}>root@your-server — bash</span>
        </div>
        <div style={{ padding: "30px 36px 36px", fontFamily: fonts.mono, fontSize: 26, lineHeight: 1.7, minHeight: 520 }}>
          <div style={{ color: colors.text }}>
            <span style={{ color: colors.ok }}>$ </span>
            {CMD.slice(0, typed)}
            {!done && <span style={{ background: colors.text, color: colors.text, marginLeft: 2 }}>▌</span>}
          </div>
          {steps.map((s, i) => {
            const o = interpolate(f, [88 + i * 12, 98 + i * 12], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
            return (
              <div key={s} style={{ opacity: o, color: "#cbd5e1", transform: `translateX(${(1 - o) * 14}px)` }}>
                <span style={{ color: colors.ok }}>✓ </span>
                {s}
              </div>
            );
          })}
          <div
            style={{
              marginTop: 18,
              opacity: interpolate(f, [140, 152], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" }),
              fontWeight: 700,
              backgroundImage: gradient,
              WebkitBackgroundClip: "text",
              color: "transparent",
            }}
          >
            AI Panel is running → https://ai.example.com
          </div>
          <div style={{ marginTop: 30, opacity: off, color: colors.muted, fontSize: 22 }}>
            <div style={{ color: colors.dim }}># {zh ? "内网 / 离线" : "intranet / offline"}</div>
            <div style={{ color: colors.text }}>
              <span style={{ color: colors.ok }}>$ </span>
              {offline}
            </div>
          </div>
        </div>
      </div>
      <Caption text={c.caption} zh={zh} />
    </AbsoluteFill>
  );
};
