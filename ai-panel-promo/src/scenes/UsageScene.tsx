import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

const bars = [42, 58, 51, 73, 66, 88, 79, 94, 86, 110, 98, 120];

export const UsageScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();

  return (
    <SceneShell mark="09 / USAGE">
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
          VISIBILITY
        </div>
      </FadeUp>
      <FadeUp delay={4}>
        <div style={{ fontSize: 56, fontWeight: 800, letterSpacing: -1 }}>
          谁在用，花了多少
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 40,
          display: "grid",
          gridTemplateColumns: "1.4fr 1fr",
          gap: 20,
        }}
      >
        <FadeUp delay={12}>
          <div
            style={{
              background: colors.panel,
              border: `2px solid ${colors.panelBorder}`,
              borderRadius: 2,
              padding: 28,
              height: 360,
            }}
          >
            <div
              style={{
                fontFamily: fonts.mono,
                fontSize: 14,
                letterSpacing: 2,
                color: colors.muted,
                marginBottom: 20,
              }}
            >
              TOKEN / 12H
            </div>
            <div
              style={{
                display: "flex",
                alignItems: "flex-end",
                gap: 10,
                height: 260,
              }}
            >
              {bars.map((h, i) => {
                const t = spring({
                  frame: frame - (16 + i * 3),
                  fps,
                  config: { damping: 16 },
                });
                return (
                  <div
                    key={i}
                    style={{
                      flex: 1,
                      height: h * 1.9 * t,
                      borderRadius: 1,
                      background: i === bars.length - 1 ? colors.accent : "#2A2A2A",
                    }}
                  />
                );
              })}
            </div>
          </div>
        </FadeUp>

        <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
          {[
            ["今日请求", "18,420", colors.accent],
            ["成功率", "99.12%", colors.ok],
            ["员工成本", "¥1,286", colors.warn],
          ].map(([label, value, color], i) => {
            const t = spring({
              frame: frame - (24 + i * 8),
              fps,
              config: { damping: 16 },
            });
            return (
              <div
                key={label}
                style={{
                  opacity: t,
                  transform: `translateX(${interpolate(t, [0, 1], [24, 0])}px)`,
                  background: colors.panel,
                  border: `2px solid ${colors.panelBorder}`,
                  borderRadius: 2,
                  padding: "20px 22px",
                  flex: 1,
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
                  {label}
                </div>
                <div
                  style={{
                    marginTop: 8,
                    fontSize: 48,
                    fontWeight: 800,
                    color: color as string,
                    fontFamily: fonts.mono,
                    letterSpacing: -1,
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
