import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

export const GatewayScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const line = spring({ frame: frame - 16, fps, config: { damping: 200 } });

  return (
    <SceneShell mark="03 / GATEWAY">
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
          ONE ENDPOINT
        </div>
      </FadeUp>
      <FadeUp delay={4}>
        <div style={{ fontSize: 64, fontWeight: 800, letterSpacing: -1.5 }}>
          统一网关 · 一把 Panel Key
        </div>
      </FadeUp>
      <FadeUp delay={10}>
        <div style={{ marginTop: 12, fontSize: 28, color: colors.muted }}>
          客户端只认 Panel；上游厂商 Key 由你在 Providers 配置
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 56,
          display: "grid",
          gridTemplateColumns: "1fr 160px 1fr",
          alignItems: "center",
          gap: 24,
        }}
      >
        <FadeUp delay={14}>
          <Panel title="CLIENTS">
            {["Cursor", "Claude Code", "内部业务系统"].map((t) => (
              <Row key={t}>{t}</Row>
            ))}
          </Panel>
        </FadeUp>

        <div style={{ textAlign: "center" }}>
          <div
            style={{
              height: 3,
              background: colors.accent,
              opacity: line,
              transform: `scaleX(${line})`,
              marginBottom: 18,
            }}
          />
          <div
            style={{
              display: "inline-block",
              padding: "16px 18px",
              borderRadius: 2,
              background: colors.accent,
              color: "#fff",
              fontWeight: 800,
              fontSize: 20,
              letterSpacing: 1,
              opacity: interpolate(frame, [20, 36], [0, 1], {
                extrapolateLeft: "clamp",
                extrapolateRight: "clamp",
              }),
            }}
          >
            GATEWAY
          </div>
          <div
            style={{
              height: 3,
              background: colors.accent,
              opacity: line,
              transform: `scaleX(${line})`,
              marginTop: 18,
            }}
          />
        </div>

        <FadeUp delay={24}>
          <Panel title="UPSTREAM">
            {["OpenAI / Azure", "Anthropic", "DeepSeek / Kimi / GLM"].map((t) => (
              <Row key={t}>{t}</Row>
            ))}
          </Panel>
        </FadeUp>
      </div>

      <FadeUp delay={36}>
        <div
          style={{
            marginTop: 40,
            padding: "20px 24px",
            borderRadius: 2,
            border: `2px solid ${colors.panelBorder}`,
            background: colors.panel,
            fontFamily: fonts.mono,
            fontSize: 22,
            color: colors.accent,
          }}
        >
          POST /v1/chat/completions &nbsp;·&nbsp; Bearer sk-***
        </div>
      </FadeUp>
    </SceneShell>
  );
};

const Panel: React.FC<{ title: string; children: React.ReactNode }> = ({
  title,
  children,
}) => (
  <div
    style={{
      background: colors.panel,
      border: `2px solid ${colors.panelBorder}`,
      borderRadius: 2,
      padding: 24,
      minHeight: 260,
    }}
  >
    <div
      style={{
        fontFamily: fonts.mono,
        fontSize: 14,
        letterSpacing: 3,
        color: colors.muted,
        marginBottom: 16,
        fontWeight: 700,
      }}
    >
      {title}
    </div>
    <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>{children}</div>
  </div>
);

const Row: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <div
    style={{
      padding: "14px 16px",
      borderRadius: 2,
      background: colors.card,
      border: `1px solid ${colors.panelBorder}`,
      fontSize: 24,
      fontWeight: 700,
    }}
  >
    {children}
  </div>
);
