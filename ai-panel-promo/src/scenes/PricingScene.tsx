import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors } from "../theme";

export const PricingScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const group = interpolate(frame, [20, 55], [1, 1.5], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const user = interpolate(frame, [40, 75], [1, 2], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const sell = 3 * group * user;

  return (
    <SceneShell>
      <FadeUp>
        <div style={{ fontSize: 64, fontWeight: 800 }}>分组倍率 · 用户计费倍率</div>
      </FadeUp>
      <FadeUp delay={8}>
        <div style={{ marginTop: 12, fontSize: 30, color: colors.muted }}>
          成本 × 分组倍率 × 用户倍率 = 员工扣费与展示金额
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 56,
          display: "grid",
          gridTemplateColumns: "1fr auto 1fr auto 1fr auto 1fr",
          alignItems: "center",
          gap: 16,
        }}
      >
        <PriceCard delay={16} label="成本" value="$3.00" unit="/ 1M" />
        <Op delay={24}>×</Op>
        <PriceCard
          delay={30}
          label="分组"
          value={`×${group.toFixed(2)}`}
          unit="Claude pool"
          accent
        />
        <Op delay={40}>×</Op>
        <PriceCard
          delay={46}
          label="用户"
          value={`×${user.toFixed(2)}`}
          unit="billing rate"
          accent
        />
        <Op delay={56}>=</Op>
        <PriceCard
          delay={62}
          label="员工扣费"
          value={`$${sell.toFixed(2)}`}
          unit="/ 1M shown"
          accent
        />
      </div>

      <FadeUp delay={70}>
        <div
          style={{
            marginTop: 48,
            display: "flex",
            gap: 14,
            flexWrap: "wrap",
          }}
        >
          {[
            ["Claude-Official", "x1.5"],
            ["OpenAI-Main", "x1.2"],
            ["Domestic-Agg", "x0.3"],
            ["Welfare", "x0.07"],
          ].map(([name, m], i) => {
            const t = spring({
              frame: frame - (70 + i * 4),
              fps,
              config: { damping: 18 },
            });
            return (
              <div
                key={name}
                style={{
                  opacity: t,
                  padding: "14px 20px",
                  borderRadius: 999,
                  border: `1px solid ${colors.panelBorder}`,
                  background: colors.panel,
                  fontSize: 22,
                }}
              >
                {name}{" "}
                <span style={{ color: colors.accent, fontWeight: 700 }}>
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
        border: `1px solid ${accent ? colors.accent : colors.panelBorder}`,
        borderRadius: 22,
        padding: 28,
        textAlign: "center",
        minHeight: 180,
      }}
    >
      <div style={{ color: colors.muted, fontSize: 20 }}>{label}</div>
      <div
        style={{
          marginTop: 18,
          fontSize: 56,
          fontWeight: 800,
          color: accent ? colors.accent : colors.text,
        }}
      >
        {value}
      </div>
      <div style={{ marginTop: 10, color: colors.muted, fontSize: 18 }}>
        {unit}
      </div>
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
    <div style={{ fontSize: 48, fontWeight: 800, opacity, color: colors.muted }}>
      {children}
    </div>
  );
};
