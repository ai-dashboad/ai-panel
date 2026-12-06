import React from "react";
import { interpolate, useCurrentFrame } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp, ScaleIn } from "../components/motion";
import { colors, fonts } from "../theme";

export const OutroScene: React.FC = () => {
  const frame = useCurrentFrame();
  const rule = interpolate(frame, [10, 30], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <SceneShell mark="10 / CTA">
      <div
        style={{
          height: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "center",
          maxWidth: 1400,
        }}
      >
        <ScaleIn>
          <div
            style={{
              fontFamily: fonts.mono,
              fontSize: 18,
              letterSpacing: 4,
              color: colors.accent,
              marginBottom: 24,
              fontWeight: 700,
            }}
          >
            START HERE
          </div>
        </ScaleIn>
        <FadeUp delay={4}>
          <div
            style={{
              fontSize: 80,
              fontWeight: 800,
              letterSpacing: -2,
              lineHeight: 1.05,
            }}
          >
            自托管 · 自备上游
            <br />
            <span style={{ color: colors.accent }}>员工一把 sk-</span>
          </div>
        </FadeUp>
        <div
          style={{
            marginTop: 32,
            height: 3,
            width: `${rule * 240}px`,
            background: colors.accent,
          }}
        />
        <FadeUp delay={18}>
          <div
            style={{
              marginTop: 28,
              fontSize: 30,
              color: colors.muted,
              lineHeight: 1.45,
            }}
          >
            ai.dtok.io · Docker / Coolify · MIT
          </div>
        </FadeUp>
        <FadeUp delay={28}>
          <div style={{ marginTop: 36, display: "flex", gap: 12 }}>
            {["OpenAI / Anthropic", "Billing rate", "Claude · Cursor"].map((t) => (
              <div
                key={t}
                style={{
                  padding: "12px 18px",
                  borderRadius: 2,
                  border: `2px solid ${colors.panelBorder}`,
                  background: colors.panel,
                  fontSize: 20,
                  fontWeight: 600,
                }}
              >
                {t}
              </div>
            ))}
          </div>
        </FadeUp>
      </div>
    </SceneShell>
  );
};
