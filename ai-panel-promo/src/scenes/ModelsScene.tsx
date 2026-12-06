import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

const models = [
  { id: "claude-sonnet-4", inP: "$4.5", outP: "$22.5", ok: 100 },
  { id: "claude-opus-4", inP: "$22.5", outP: "$112.5", ok: 98 },
  { id: "gpt-4o", inP: "$3.0", outP: "$12.0", ok: 99 },
  { id: "deepseek-chat", inP: "$0.04", outP: "$0.08", ok: 97 },
  { id: "kimi-k2.5", inP: "$0.6", outP: "$2.4", ok: 96 },
  { id: "gemini-2.0-flash", inP: "$0.11", outP: "$0.44", ok: 99 },
];

export const ModelsScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const highlight = Math.min(
    models.length - 1,
    Math.floor(
      interpolate(frame, [24, 90], [0, models.length - 0.01], {
        extrapolateLeft: "clamp",
        extrapolateRight: "clamp",
      }),
    ),
  );

  return (
    <SceneShell mark="04 / CATALOG" pad={80}>
      <FadeUp>
        <div
          style={{
            fontFamily: fonts.mono,
            fontSize: 18,
            letterSpacing: 4,
            color: colors.accent,
            marginBottom: 12,
            fontWeight: 700,
          }}
        >
          MODEL OPS
        </div>
      </FadeUp>
      <FadeUp delay={4}>
        <div style={{ fontSize: 56, fontWeight: 800, letterSpacing: -1 }}>
          模型运营台
        </div>
      </FadeUp>
      <FadeUp delay={8}>
        <div style={{ marginTop: 8, fontSize: 24, color: colors.muted }}>
          目录 · 分组 · 卖价 · 健康度 — 真实控制台
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 32,
          display: "grid",
          gridTemplateColumns: "repeat(3, 1fr)",
          gap: 14,
        }}
      >
        {models.map((m, i) => {
          const t = spring({
            frame: frame - (10 + i * 4),
            fps,
            config: { damping: 18 },
          });
          const active = i === highlight;
          return (
            <div
              key={m.id}
              style={{
                opacity: t,
                transform: `translateY(${interpolate(t, [0, 1], [18, 0])}px)`,
                background: colors.panel,
                border: `2px solid ${active ? colors.accent : colors.panelBorder}`,
                borderRadius: 2,
                padding: 18,
              }}
            >
              <div
                style={{
                  fontFamily: fonts.mono,
                  fontSize: 18,
                  fontWeight: 700,
                }}
              >
                {m.id}
              </div>
              <div style={{ marginTop: 14, fontSize: 20, fontWeight: 700 }}>
                In {m.inP} · Out {m.outP}
              </div>
              <div
                style={{
                  marginTop: 14,
                  fontFamily: fonts.mono,
                  fontSize: 16,
                  color: colors.ok,
                }}
              >
                {m.ok.toFixed(2)}% uptime
              </div>
            </div>
          );
        })}
      </div>
    </SceneShell>
  );
};
