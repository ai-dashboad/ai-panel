import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors } from "../theme";

const bars = [42, 58, 51, 73, 66, 88, 79, 94, 86, 110, 98, 120];

export const UsageScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();

  return (
    <SceneShell>
      <FadeUp>
        <div style={{ fontSize: 64, fontWeight: 800 }}>用量与成本可见</div>
      </FadeUp>
      <FadeUp delay={8}>
        <div style={{ marginTop: 12, fontSize: 30, color: colors.muted }}>
          团队消耗、模型占比、成功率一目了然
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 48,
          display: "grid",
          gridTemplateColumns: "1.4fr 1fr",
          gap: 24,
        }}
      >
        <FadeUp delay={16}>
          <div
            style={{
              background: colors.panel,
              border: `1px solid ${colors.panelBorder}`,
              borderRadius: 20,
              padding: 28,
              height: 360,
            }}
          >
            <div style={{ fontSize: 22, color: colors.muted, marginBottom: 20 }}>
              近 12 小时 Token 消耗
            </div>
            <div
              style={{
                display: "flex",
                alignItems: "flex-end",
                gap: 12,
                height: 250,
              }}
            >
              {bars.map((h, i) => {
                const t = spring({
                  frame: frame - (20 + i * 3),
                  fps,
                  config: { damping: 16 },
                });
                const height = h * 1.8 * t;
                return (
                  <div
                    key={i}
                    style={{
                      flex: 1,
                      height,
                      borderRadius: 10,
                      background: `linear-gradient(180deg, ${colors.accent}, #0F766E)`,
                    }}
                  />
                );
              })}
            </div>
          </div>
        </FadeUp>

        <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
          {[
            ["今日请求", "18,420", colors.accent],
            ["成功率", "99.12%", colors.ok],
            ["员工成本", "¥ 1,286", colors.warn],
          ].map(([label, value, color], i) => {
            const t = spring({
              frame: frame - (28 + i * 8),
              fps,
              config: { damping: 16 },
            });
            return (
              <div
                key={label}
                style={{
                  opacity: t,
                  transform: `translateX(${interpolate(t, [0, 1], [30, 0])}px)`,
                  background: colors.panel,
                  border: `1px solid ${colors.panelBorder}`,
                  borderRadius: 18,
                  padding: "22px 24px",
                  flex: 1,
                }}
              >
                <div style={{ color: colors.muted, fontSize: 20 }}>{label}</div>
                <div
                  style={{
                    marginTop: 8,
                    fontSize: 48,
                    fontWeight: 800,
                    color: color as string,
                  }}
                >
                  {value}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </SceneShell>
  );
};
