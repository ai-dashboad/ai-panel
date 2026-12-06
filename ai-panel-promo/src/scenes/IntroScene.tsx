import React from "react";
import { interpolate, useCurrentFrame } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp, ScaleIn } from "../components/motion";
import { colors } from "../theme";

export const IntroScene: React.FC = () => {
  const frame = useCurrentFrame();
  const glow = interpolate(frame, [0, 60], [0.25, 0.55], {
    extrapolateRight: "clamp",
  });

  return (
    <SceneShell>
      <div
        style={{
          position: "absolute",
          width: 520,
          height: 520,
          borderRadius: "50%",
          background: `radial-gradient(circle, rgba(45,212,191,${glow}) 0%, transparent 70%)`,
          left: "50%",
          top: "38%",
          transform: "translate(-50%, -50%)",
          filter: "blur(8px)",
        }}
      />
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
        <ScaleIn delay={0}>
          <div
            style={{
              width: 88,
              height: 88,
              borderRadius: 24,
              background: `linear-gradient(145deg, ${colors.accent}, #0F766E)`,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 42,
              fontWeight: 800,
              marginBottom: 28,
              boxShadow: "0 20px 60px rgba(45,212,191,0.35)",
            }}
          >
            AI
          </div>
        </ScaleIn>
        <FadeUp delay={2}>
          <div style={{ fontSize: 92, fontWeight: 800, letterSpacing: -2 }}>
            AI Panel
          </div>
        </FadeUp>
        <FadeUp delay={8}>
          <div
            style={{
              marginTop: 18,
              fontSize: 36,
              color: colors.muted,
              maxWidth: 900,
              lineHeight: 1.35,
            }}
          >
            自托管 AI 网关：一个 OpenAI / Anthropic 兼容入口
          </div>
        </FadeUp>
        <FadeUp delay={16}>
          <div
            style={{
              marginTop: 36,
              padding: "12px 22px",
              borderRadius: 999,
              border: `1px solid ${colors.panelBorder}`,
              background: colors.accentSoft,
              color: colors.accent,
              fontSize: 22,
              fontWeight: 600,
            }}
          >
            BYOK 上游 · Panel sk-… · Claude / Cursor 一键配置
          </div>
        </FadeUp>
      </div>
    </SceneShell>
  );
};
