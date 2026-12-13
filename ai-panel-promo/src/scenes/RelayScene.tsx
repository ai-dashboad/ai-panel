import React from "react";
import { AbsoluteFill, interpolate, useCurrentFrame } from "remotion";
import { Chapter } from "../components/Chapter";
import { Caption } from "../components/Caption";
import { Mark } from "../components/Brand";
import { COPY, type Locale } from "../copy";
import { colors, fonts, gradient } from "../theme";

const CLIENTS = ["Claude Code", "Cursor", "Codex CLI", "OpenAI SDK", "curl"];
const PROVIDERS = ["OpenAI", "Anthropic", "Google", "DeepSeek", "OpenRouter"];

const X0 = 880; // client column (left edge)
const XH = 1270; // hub centre
const X1 = 1560; // provider column (left edge)
const W = 250;
const Y0 = 215;
const GAP = 112;
const YC = Y0 + 2 * GAP + 36;

const yOf = (i: number) => Y0 + i * GAP;

const Chip: React.FC<{ x: number; y: number; text: string; delay: number; accent?: boolean }> = ({ x, y, text, delay, accent }) => {
  const f = useCurrentFrame();
  const o = interpolate(f - delay, [0, 12], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <div
      style={{
        position: "absolute",
        left: x,
        top: y,
        width: W,
        height: 72,
        borderRadius: 18,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        fontFamily: fonts.sans,
        fontSize: 27,
        fontWeight: 600,
        color: colors.text,
        background: accent ? "rgba(99,102,241,0.16)" : colors.panel,
        border: `1px solid ${accent ? "rgba(99,102,241,0.55)" : colors.panelBorder}`,
        opacity: o,
        transform: `translateX(${(1 - o) * (x < XH ? -24 : 24)}px)`,
      }}
    >
      {text}
    </div>
  );
};

export const RelayScene: React.FC<{ locale: Locale }> = ({ locale }) => {
  const c = COPY[locale];
  const f = useCurrentFrame();
  const zh = locale === "zh";
  const hubIn = interpolate(f, [10, 30], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });

  // dots travelling client → hub, then hub → provider
  const dot = (i: number, k: number, from: [number, number], to: [number, number]) => {
    const p = (((f * 0.018 + i * 0.37 + k * 0.21) % 1) + 1) % 1;
    return { x: from[0] + (to[0] - from[0]) * p, y: from[1] + (to[1] - from[1]) * p, o: Math.sin(p * Math.PI) };
  };
  const lineStyle = { stroke: "rgba(168,85,247,0.35)", strokeWidth: 2, fill: "none" } as const;
  return (
    <AbsoluteFill>
      <div style={{ position: "absolute", left: 96, top: 160 }}>
        <Chapter c={c.relay} zh={zh} width={700} />
      </div>
      <div
        style={{
          position: "absolute",
          left: X0,
          top: 160,
          width: 960,
          color: colors.dim,
          fontFamily: fonts.mono,
          fontSize: 17,
          letterSpacing: 3,
        }}
      >
        <span style={{ position: "absolute", left: 0 }}>{c.labels.clients.toUpperCase()}</span>
        <span style={{ position: "absolute", left: X1 - X0 }}>{c.labels.providers.toUpperCase()}</span>
      </div>
      <svg width={1920} height={1080} style={{ position: "absolute", left: 0, top: 0 }}>
        {CLIENTS.map((_, i) => (
          <path key={`a${i}`} d={`M ${X0 + W} ${yOf(i) + 36} C ${X0 + W + 110} ${yOf(i) + 36}, ${XH - 190} ${YC}, ${XH - 100} ${YC}`} {...lineStyle} />
        ))}
        {PROVIDERS.map((_, i) => (
          <path key={`b${i}`} d={`M ${XH + 100} ${YC} C ${XH + 190} ${YC}, ${X1 - 110} ${yOf(i) + 36}, ${X1} ${yOf(i) + 36}`} {...lineStyle} />
        ))}
        {CLIENTS.map((_, i) => {
          const d = dot(i, 0, [X0 + W, yOf(i) + 36], [XH - 100, YC]);
          return <circle key={`da${i}`} cx={d.x} cy={d.y} r={6} fill={colors.indigo} opacity={d.o * hubIn} />;
        })}
        {PROVIDERS.map((_, i) => {
          const d = dot(i, 1, [XH + 100, YC], [X1, yOf(i) + 36]);
          return <circle key={`db${i}`} cx={d.x} cy={d.y} r={6} fill={colors.pink} opacity={d.o * hubIn} />;
        })}
      </svg>
      {CLIENTS.map((t, i) => (
        <Chip key={t} x={X0} y={yOf(i)} text={t} delay={6 + i * 5} />
      ))}
      {PROVIDERS.map((t, i) => (
        <Chip key={t} x={X1} y={yOf(i)} text={t} delay={26 + i * 5} />
      ))}
      <div
        style={{
          position: "absolute",
          left: XH - 100,
          top: YC - 100,
          width: 200,
          height: 200,
          borderRadius: 44,
          opacity: hubIn,
          transform: `scale(${0.85 + 0.15 * hubIn})`,
          background: "rgba(14,14,26,0.9)",
          border: `1px solid rgba(168,85,247,0.55)`,
          boxShadow: "0 0 120px rgba(168,85,247,0.35)",
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          gap: 12,
        }}
      >
        <Mark size={84} />
        <div style={{ fontFamily: fonts.sans, color: colors.text, fontSize: 24, fontWeight: 700 }}>{c.labels.panel}</div>
      </div>
      <div
        style={{
          position: "absolute",
          left: X0,
          top: 800,
          opacity: interpolate(f, [46, 62], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" }),
          fontFamily: fonts.mono,
          fontSize: 25,
          color: colors.text,
          padding: "16px 26px",
          borderRadius: 14,
          background: "rgba(8,8,16,0.85)",
          border: `1px solid ${colors.panelBorder}`,
        }}
      >
        <span style={{ color: colors.dim }}>$ </span>
        <span style={{ color: colors.cyan }}>export</span> OPENAI_BASE_URL=
        <span style={{ backgroundImage: gradient, WebkitBackgroundClip: "text", color: "transparent", fontWeight: 700 }}>
          https://ai.example.com/v1
        </span>
      </div>
      <Caption text={c.relay.caption} zh={zh} />
    </AbsoluteFill>
  );
};
