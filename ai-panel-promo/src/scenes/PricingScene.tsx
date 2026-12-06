import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

export const PricingScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const group = interpolate(frame, [16, 48], [1, 1.5], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const user = interpolate(frame, [32, 64], [1, 2], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const sell = 3 * group * user;

  return (
    <SceneShell mark="05 / RATE">
      <FadeUp>
        <div
          style={{
            fontFamily: fonts.mono,
            fontSize: 18,
            letterSpacing: 4,
            color: colors.accent,
            marginBottom: 16,
            fontWeight: 700,
          }}
        >
          BILLING MATH
        </div>
      </FadeUp>
      <FadeUp delay={4}>
        <div style={{ fontSize: 56, fontWeight: 800, letterSpacing: -1 }}>
          成本 × 分组 × 用户倍率
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 48,
          display: "grid",
          gridTemplateColumns: "1fr auto 1fr auto 1fr auto 1fr",
          alignItems: "center",
          gap: 14,
        }}
      >
        <PriceCard delay={12} label="成本" value="$3.00" unit="/1M" />
        <Op delay={18}>×</Op>
        <PriceCard delay={22} label="分组" value={`×${group.toFixed(2)}`} unit="pool" accent />
        <Op delay={30}>×</Op>
        <PriceCard delay={34} label="用户" value={`×${user.toFixed(2)}`} unit="rate" accent />
        <Op delay={42}>=</Op>
        <PriceCard delay={46} label="扣费" value={`$${sell.toFixed(2)}`} unit="shown" accent />
      </div>

      <FadeUp delay={58}>
        <div style={{ marginTop: 40, display: "flex", gap: 12, flexWrap: "wrap" }}>
          {[
            ["Claude-Official", "×1.5"],
            ["OpenAI-Main", "×1.2"],
            ["Domestic-Agg", "×0.3"],
          ].map(([name, m], i) => {
            const t = spring({
              frame: frame - (58 + i * 4),
              fps,
              config: { damping: 18 },
            });
            return (
              <div
                key={name}
                style={{
                  opacity: t,
                  padding: "14px 20px",
                  borderRadius: 2,
                  border: `2px solid ${colors.panelBorder}`,
                  background: colors.panel,
                  fontSize: 22,
                  fontWeight: 600,
                }}
              >
                {name}{" "}
                <span style={{ color: colors.accent, fontFamily: fonts.mono, fontWeight: 700 }}>
                  {m}
                </span>
              </div>
            );
          })}
        </div>
      </FadeUp>
    </SceneShell>
  );
};

const PriceCard: React.FC<{
  label: string;
  value: string;
  unit: string;
  delay: number;
  accent?: boolean;
}> = ({ label, value, unit, delay, accent }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const t = spring({ frame: frame - delay, fps, config: { damping: 18 } });
  return (
    <div
      style={{
        opacity: t,
        transform: `translateY(${interpolate(t, [0, 1], [24, 0])}px)`,
        background: colors.panel,
        border: `2px solid ${accent ? colors.accent : colors.panelBorder}`,
        borderRadius: 2,
        padding: 24,
        textAlign: "left",
        minHeight: 168,
      }}
    >
      <div
        style={{
          fontFamily: fonts.mono,
          color: colors.muted,
          fontSize: 14,
          letterSpacing: 2,
        }}
      >
        {label.toUpperCase()}
      </div>
      <div
        style={{
          marginTop: 16,
          fontSize: 52,
          fontWeight: 800,
          color: accent ? colors.accent : colors.text,
          letterSpacing: -1,
          fontFamily: fonts.mono,
        }}
      >
        {value}
      </div>
      <div style={{ marginTop: 8, color: colors.muted, fontSize: 16 }}>{unit}</div>
    </div>
  );
};

const Op: React.FC<{ children: React.ReactNode; delay: number }> = ({
  children,
  delay,
}) => {
  const frame = useCurrentFrame();
  const opacity = interpolate(frame - delay, [0, 10], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  return (
    <div style={{ fontSize: 40, fontWeight: 800, opacity, color: colors.muted }}>
      {children}
    </div>
  );
};
