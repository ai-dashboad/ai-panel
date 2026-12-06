import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp, ScaleIn } from "../components/motion";
import { colors, fonts } from "../theme";

export const IntroScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const rule = interpolate(frame, [8, 28], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const ghost = spring({ frame: frame - 6, fps, config: { damping: 200 } });

  return (
    <SceneShell mark="01 / HOOK">
      {/* Oversized ghost type — video density */}
      <div
        style={{
          position: "absolute",
          right: -40,
          top: "8%",
          fontSize: 420,
          fontWeight: 900,
          letterSpacing: -16,
          color: colors.accent,
          opacity: 0.07 * ghost,
          fontFamily: fonts.display,
          lineHeight: 0.85,
          pointerEvents: "none",
          userSelect: "none",
        }}
      >
        01
      </div>

      <div
        style={{
          height: "100%",
          display: "grid",
          gridTemplateColumns: "1.15fr 0.85fr",
          gap: 48,
          alignItems: "center",
        }}
      >
        <div>
          <FadeUp>
            <div
              style={{
                fontFamily: fonts.mono,
                fontSize: 18,
                letterSpacing: 4,
                color: colors.accent,
                marginBottom: 28,
                fontWeight: 700,
              }}
            >
              SELF-HOSTED AI GATEWAY
            </div>
          </FadeUp>
          <ScaleIn>
            <div
              style={{
                fontSize: 96,
                fontWeight: 800,
                letterSpacing: -3,
                lineHeight: 0.98,
              }}
            >
              一把密钥
              <br />
              <span style={{ color: colors.accent }}>管住所有模型</span>
            </div>
          </ScaleIn>
          <div
            style={{
              marginTop: 32,
              height: 3,
              width: `${rule * 280}px`,
              background: colors.accent,
            }}
          />
          <FadeUp delay={14}>
            <div
              style={{
                marginTop: 28,
                fontSize: 30,
                color: colors.muted,
                maxWidth: 640,
                lineHeight: 1.4,
              }}
            >
              AI Panel · 上游 BYOK · OpenAI / Anthropic 兼容入口
            </div>
          </FadeUp>
        </div>

        <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
          {[
            ["BYOK", "上游密钥自备"],
            ["sk-…", "员工一把 Panel Key"],
            ["× rate", "分组 × 用户计费倍率"],
          ].map(([k, v], i) => {
            const t = spring({
              frame: frame - (18 + i * 6),
              fps,
              config: { damping: 16, stiffness: 120 },
            });
            return (
              <div
                key={k}
                style={{
                  opacity: t,
                  transform: `translateX(${interpolate(t, [0, 1], [40, 0])}px)`,
                  border: `2px solid ${colors.panelBorder}`,
                  background: colors.panel,
                  borderRadius: 2,
                  padding: "22px 24px",
                  display: "flex",
                  justifyContent: "space-between",
                  alignItems: "baseline",
                  gap: 16,
                }}
              >
                <div
                  style={{
                    fontFamily: fonts.mono,
                    fontSize: 28,
                    fontWeight: 800,
                    color: colors.accent,
                  }}
                >
                  {k}
                </div>
                <div style={{ fontSize: 22, color: colors.muted, textAlign: "right" }}>
                  {v}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </SceneShell>
  );
};
