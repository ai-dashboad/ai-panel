import React from "react";
import { interpolate, useCurrentFrame } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp, ScaleIn } from "../components/motion";
import { colors } from "../theme";

export const OutroScene: React.FC = () => {
  const frame = useCurrentFrame();
  const pulse = interpolate(Math.sin(frame / 10), [-1, 1], [0.9, 1.05]);

  return (
    <SceneShell>
      <div
        style={{
          height: "100%",
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          textAlign: "center",
        }}
      >
        <ScaleIn>
          <div
            style={{
              width: 96,
              height: 96,
              borderRadius: 28,
              background: `linear-gradient(145deg, ${colors.accent}, #0F766E)`,
              display: "grid",
              placeItems: "center",
              fontSize: 40,
              fontWeight: 800,
              transform: `scale(${pulse})`,
              boxShadow: "0 20px 60px rgba(45,212,191,0.35)",
            }}
          >
            AI
          </div>
        </ScaleIn>
        <FadeUp delay={10}>
          <div style={{ marginTop: 28, fontSize: 72, fontWeight: 800 }}>
            自托管 · 自备上游 Key · 员工一把 sk-
          </div>
        </FadeUp>
        <FadeUp delay={22}>
          <div
            style={{
              marginTop: 18,
              fontSize: 32,
              color: colors.muted,
              maxWidth: 980,
              lineHeight: 1.4,
            }}
          >
            ai.dtok.io · Docker / Coolify · MIT · docs/DELIVERY.md
          </div>
        </FadeUp>
        <FadeUp delay={36}>
          <div
            style={{
              marginTop: 40,
              display: "flex",
              gap: 16,
            }}
          >
            <Pill>OpenAI / Anthropic</Pill>
            <Pill>Billing rate</Pill>
            <Pill>Claude · Cursor</Pill>
          </div>
        </FadeUp>
      </div>
    </SceneShell>
  );
};

const Pill: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <div
    style={{
      padding: "12px 20px",
      borderRadius: 999,
      border: `1px solid ${colors.panelBorder}`,
      background: colors.panel,
      fontSize: 22,
      fontWeight: 600,
    }}
  >
    {children}
  </div>
);
