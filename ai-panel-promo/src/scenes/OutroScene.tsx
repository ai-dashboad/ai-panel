import React from "react";
import { AbsoluteFill, interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { Mark } from "../components/Brand";
import { Caption } from "../components/Caption";
import { COPY, type Locale } from "../copy";
import { colors, fonts, gradient } from "../theme";

const Pill: React.FC<{ text: string; delay: number }> = ({ text, delay }) => {
  const f = useCurrentFrame();
  const o = interpolate(f - delay, [0, 12], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <div
      style={{
        opacity: o,
        transform: `translateY(${(1 - o) * 18}px)`,
        fontFamily: fonts.mono,
        fontSize: 30,
        color: colors.text,
        padding: "16px 34px",
        borderRadius: 16,
        background: "rgba(255,255,255,0.06)",
        border: `1px solid ${colors.panelBorder}`,
      }}
    >
      {text}
    </div>
  );
};

export const OutroScene: React.FC<{ locale: Locale }> = ({ locale }) => {
  const c = COPY[locale].close;
  const f = useCurrentFrame();
  const { fps } = useVideoConfig();
  const s = spring({ frame: f, fps, config: { damping: 14, stiffness: 110 } });
  const star = interpolate(f, [40, 56], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const glow = 0.5 + 0.5 * Math.sin(f / 9);
  return (
    <AbsoluteFill style={{ alignItems: "center", justifyContent: "center", fontFamily: fonts.sans, textAlign: "center" }}>
      <div style={{ transform: `scale(${0.6 + 0.4 * s})`, opacity: Math.min(1, s * 1.4) }}>
        <Mark size={150} />
      </div>
      <div style={{ marginTop: 30, fontSize: 112, fontWeight: 800, letterSpacing: -3, color: colors.text, opacity: Math.min(1, s * 1.4) }}>{c.title}</div>
      <div style={{ marginTop: 6, fontSize: 44, fontWeight: 600, backgroundImage: gradient, WebkitBackgroundClip: "text", color: "transparent" }}>{c.sub}</div>
      <div style={{ marginTop: 50, display: "flex", gap: 24 }}>
        <Pill text="github.com/ai-dashboad/ai-panel" delay={24} />
        <Pill text="ai.dtok.io" delay={32} />
      </div>
      <div
        style={{
          marginTop: 38,
          opacity: star,
          transform: `scale(${0.9 + 0.1 * star})`,
          padding: "16px 40px",
          borderRadius: 999,
          fontSize: 30,
          fontWeight: 700,
          color: "#fff",
          backgroundImage: gradient,
          boxShadow: `0 0 ${40 + 40 * glow}px rgba(168,85,247,${0.35 + 0.25 * glow})`,
        }}
      >
        ★ {c.star}
      </div>
      <Caption text={c.caption} zh={locale === "zh"} />
    </AbsoluteFill>
  );
};
