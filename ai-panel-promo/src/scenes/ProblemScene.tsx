import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors } from "../theme";

const chips = [
  { name: "OpenAI", x: 180, y: 220 },
  { name: "Anthropic", x: 620, y: 180 },
  { name: "DeepSeek", x: 1080, y: 240 },
  { name: "Kimi", x: 360, y: 480 },
  { name: "Gemini", x: 820, y: 520 },
  { name: "GLM", x: 1280, y: 460 },
];

export const ProblemScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();

  return (
    <SceneShell>
      <FadeUp>
        <div style={{ fontSize: 64, fontWeight: 800 }}>痛点：厂商碎片化</div>
      </FadeUp>
      <FadeUp delay={10}>
        <div style={{ marginTop: 14, fontSize: 30, color: colors.muted }}>
          多 Key、多控制台、多计费 —— 员工与运维都很难用
        </div>
      </FadeUp>

      {chips.map((chip, i) => {
        const t = spring({
          frame: frame - (18 + i * 5),
          fps,
          config: { damping: 16 },
        });
        const drift = Math.sin((frame + i * 12) / 18) * 6;
        return (
          <div
            key={chip.name}
            style={{
              position: "absolute",
              left: chip.x,
              top: chip.y + drift,
              opacity: t,
              transform: `scale(${interpolate(t, [0, 1], [0.8, 1])})`,
              padding: "18px 28px",
              borderRadius: 16,
              background: colors.panel,
              border: `1px solid ${colors.panelBorder}`,
              fontSize: 28,
              fontWeight: 700,
              boxShadow: "0 12px 40px rgba(0,0,0,0.25)",
            }}
          >
            {chip.name}
            <div
              style={{
                marginTop: 8,
                fontSize: 16,
                color: colors.danger,
                fontWeight: 500,
              }}
            >
              独立 Key / 独立账单
            </div>
          </div>
        );
      })}
    </SceneShell>
  );
};
