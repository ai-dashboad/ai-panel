import React from "react";
import { AbsoluteFill, interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { Mark } from "../components/Brand";
import { Caption } from "../components/Caption";
import { COPY, type Locale } from "../copy";
import { colors, fonts, gradient } from "../theme";

const CHIPS = ["sk-…7f3a", "gpt-4.1", "claude-sonnet-4-5", "$0.0054", "deepseek-chat", "gemini-2.0-flash", "sk-…c91e", "+80%", "streaming", "1.5×"];

/** Token chips flowing left → right across lanes behind the headline. */
const Flow: React.FC = () => {
  const f = useCurrentFrame();
  const lanes = 7;
  return (
    <AbsoluteFill style={{ overflow: "hidden", opacity: 0.95 }}>
      {Array.from({ length: lanes * 3 }).map((_, i) => {
        const lane = i % lanes;
        const speed = 2.2 + ((i * 7) % 5) * 0.55;
        const x = ((i * 397 + f * speed * 3.2) % 2600) - 420;
        const y = 150 + lane * 118 + ((i * 13) % 30);
        const text = CHIPS[(i * 3 + lane) % CHIPS.length];
        const hot = text.startsWith("$") || text.startsWith("+");
        return (
          <div
            key={i}
            style={{
              position: "absolute",
              left: x,
              top: y,
              padding: "7px 16px",
              borderRadius: 999,
              fontFamily: fonts.mono,
              fontSize: 20,
              color: hot ? "#fff" : colors.muted,
              background: hot ? "rgba(168,85,247,0.35)" : "rgba(255,255,255,0.05)",
              border: `1px solid ${hot ? "rgba(236,72,153,0.6)" : colors.panelBorder}`,
              opacity: 0.35 + (lane % 3) * 0.2,
            }}
          >
            {text}
          </div>
        );
      })}
    </AbsoluteFill>
  );
};

export const HookScene: React.FC<{ locale: Locale }> = ({ locale }) => {
  const c = COPY[locale].hook;
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const s = spring({ frame, fps, config: { damping: 14, stiffness: 120 } });
  const l1 = interpolate(frame, [8, 24], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const l2 = interpolate(frame, [16, 34], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const sub = interpolate(frame, [34, 50], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const zh = locale === "zh";
  return (
    <AbsoluteFill>
      <Flow />
      <AbsoluteFill style={{ background: "radial-gradient(ellipse at 50% 48%, rgba(6,6,12,0.92) 18%, rgba(6,6,12,0) 70%)" }} />
      <AbsoluteFill style={{ alignItems: "center", justifyContent: "center", fontFamily: fonts.sans, textAlign: "center" }}>
        <div style={{ transform: `scale(${0.6 + 0.4 * s})`, opacity: Math.min(1, s * 1.4), marginBottom: 34 }}>
          <Mark size={132} />
        </div>
        <div
          style={{
            opacity: l1,
            transform: `translateY(${(1 - l1) * 24}px)`,
            color: colors.text,
            fontSize: zh ? 118 : 124,
            fontWeight: 800,
            letterSpacing: zh ? 2 : -4,
            lineHeight: 1.05,
          }}
        >
          {c.line1}
        </div>
        <div
          style={{
            opacity: l2,
            transform: `translateY(${(1 - l2) * 24}px)`,
            fontSize: zh ? 118 : 124,
            fontWeight: 800,
            letterSpacing: zh ? 2 : -4,
            lineHeight: 1.1,
            backgroundImage: gradient,
            WebkitBackgroundClip: "text",
            color: "transparent",
          }}
        >
          {c.line2}
        </div>
        <div style={{ opacity: sub, marginTop: 36, color: colors.muted, fontSize: 32, fontWeight: 500 }}>{c.sub}</div>
      </AbsoluteFill>
      <Caption text={c.caption} zh={zh} />
    </AbsoluteFill>
  );
};
