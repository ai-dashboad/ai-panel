import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp, TypeLine } from "../components/motion";
import { colors, fonts } from "../theme";

export const ApiKeyScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const btn = spring({ frame: frame - 24, fps, config: { damping: 16 } });
  const reveal = interpolate(frame, [42, 62], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <SceneShell mark="07 / KEYS">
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
          EMPLOYEE KEYS
        </div>
      </FadeUp>
      <FadeUp delay={4}>
        <div style={{ fontSize: 56, fontWeight: 800, letterSpacing: -1 }}>
          签发可控 API Key
        </div>
      </FadeUp>
      <FadeUp delay={8}>
        <div style={{ marginTop: 10, fontSize: 26, color: colors.muted }}>
          Claude / Cursor 一键带走配置
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 48,
          display: "grid",
          gridTemplateColumns: "1.1fr 0.9fr",
          gap: 24,
        }}
      >
        <FadeUp delay={12}>
          <div
            style={{
              background: colors.panel,
              border: `2px solid ${colors.panelBorder}`,
              borderRadius: 2,
              padding: 28,
            }}
          >
            <Field label="名称" value="engineering-default" />
            <Field label="分组" value="Claude-Official · ×1.5" />
            <Field label="配额" value="2,000,000 tokens / mo" />
            <div
              style={{
                marginTop: 24,
                display: "inline-flex",
                opacity: btn,
                transform: `scale(${interpolate(btn, [0, 1], [0.92, 1])})`,
                background: colors.accent,
                color: "#fff",
                fontWeight: 800,
                fontSize: 22,
                padding: "14px 24px",
                borderRadius: 2,
              }}
            >
              生成 API Key
            </div>
          </div>
        </FadeUp>

        <div
          style={{
            opacity: reveal,
            transform: `translateY(${interpolate(reveal, [0, 1], [20, 0])}px)`,
            background: colors.panel,
            border: `2px solid ${colors.accent}`,
            borderRadius: 2,
            padding: 28,
          }}
        >
          <div
            style={{
              fontFamily: fonts.mono,
              color: colors.ok,
              fontSize: 16,
              letterSpacing: 2,
              fontWeight: 700,
            }}
          >
            CREATED
          </div>
          <div
            style={{
              marginTop: 18,
              fontFamily: fonts.mono,
              fontSize: 22,
              wordBreak: "break-all",
              lineHeight: 1.5,
            }}
          >
            <TypeLine text="sk-aip_7f3c9e2b1d884a0c9b6e..." delay={46} />
          </div>
          <div style={{ marginTop: 20, color: colors.muted, fontSize: 18 }}>
            复制一次 · 即可调用 /v1
          </div>
        </div>
      </div>
    </SceneShell>
  );
};

const Field: React.FC<{ label: string; value: string }> = ({ label, value }) => (
  <div style={{ marginBottom: 18 }}>
    <div
      style={{
        fontFamily: fonts.mono,
        color: colors.muted,
        fontSize: 14,
        letterSpacing: 2,
        marginBottom: 8,
      }}
    >
      {label}
    </div>
    <div
      style={{
        background: colors.card,
        borderRadius: 2,
        border: `1px solid ${colors.panelBorder}`,
        padding: "12px 14px",
        fontSize: 22,
        fontWeight: 700,
      }}
    >
      {value}
    </div>
  </div>
);
