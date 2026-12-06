import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

const chips = [
  { name: "OpenAI", issue: "独立账单" },
  { name: "Anthropic", issue: "独立 Key" },
  { name: "DeepSeek", issue: "各自控制台" },
  { name: "Kimi", issue: "无法分摊" },
  { name: "Gemini", issue: "价格不透明" },
  { name: "GLM", issue: "权限散落" },
];

export const ProblemScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();

  return (
    <SceneShell mark="02 / PAIN">
      <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 64, height: "100%" }}>
        <div style={{ display: "flex", flexDirection: "column", justifyContent: "center" }}>
          <FadeUp>
            <div
              style={{
                fontFamily: fonts.mono,
                fontSize: 18,
                letterSpacing: 4,
                color: colors.danger,
                marginBottom: 20,
                fontWeight: 700,
              }}
            >
              FRAGMENTED
            </div>
          </FadeUp>
          <FadeUp delay={4}>
            <div style={{ fontSize: 72, fontWeight: 800, letterSpacing: -2, lineHeight: 1.05 }}>
              厂商各管各的
              <br />
              团队没法用
            </div>
          </FadeUp>
          <FadeUp delay={12}>
            <div style={{ marginTop: 24, fontSize: 28, color: colors.muted, lineHeight: 1.45, maxWidth: 520 }}>
              密钥散落 · 价格不透明 · 成本无法按团队分摊
            </div>
          </FadeUp>
        </div>

        <div
          style={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr",
            gap: 16,
            alignContent: "center",
          }}
        >
          {chips.map((chip, i) => {
            const t = spring({
              frame: frame - (10 + i * 4),
              fps,
              config: { damping: 16, stiffness: 120 },
            });
            return (
              <div
                key={chip.name}
                style={{
                  opacity: t,
                  transform: `translateY(${interpolate(t, [0, 1], [28, 0])}px)`,
                  border: `2px solid ${colors.panelBorder}`,
                  background: colors.panel,
                  padding: "22px 24px",
                  borderRadius: 2,
                }}
              >
                <div style={{ fontSize: 28, fontWeight: 800 }}>{chip.name}</div>
                <div
                  style={{
                    marginTop: 10,
                    fontFamily: fonts.mono,
                    fontSize: 16,
                    color: colors.danger,
                    letterSpacing: 1,
                  }}
                >
                  {chip.issue}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </SceneShell>
  );
};
