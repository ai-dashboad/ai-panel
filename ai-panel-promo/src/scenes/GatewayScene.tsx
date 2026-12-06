import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

export const GatewayScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const line = spring({ frame: frame - 20, fps, config: { damping: 200 } });

  return (
    <SceneShell>
      <FadeUp>
        <div style={{ fontSize: 64, fontWeight: 800 }}>统一网关接入</div>
      </FadeUp>
      <FadeUp delay={8}>
        <div style={{ marginTop: 12, fontSize: 30, color: colors.muted }}>
          客户端只用 Panel Key；上游厂商 Key 由你在 Providers 配置
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 56,
          display: "grid",
          gridTemplateColumns: "1fr 180px 1fr",
          alignItems: "center",
          gap: 20,
        }}
      >
        <FadeUp delay={16}>
          <Panel title="客户端">
            {["Cursor", "Claude Code", "内部业务系统"].map((t) => (
              <Row key={t}>{t}</Row>
            ))}
          </Panel>
        </FadeUp>

        <div style={{ textAlign: "center" }}>
          <div
            style={{
              height: 4,
              borderRadius: 99,
              background: `linear-gradient(90deg, transparent, ${colors.accent}, transparent)`,
              opacity: line,
              transform: `scaleX(${line})`,
              marginBottom: 16,
            }}
          />
          <div
            style={{
              display: "inline-block",
              padding: "14px 18px",
              borderRadius: 14,
              background: colors.accent,
              color: "#042F2E",
              fontWeight: 800,
              fontSize: 22,
              opacity: interpolate(frame, [24, 40], [0, 1], {
                extrapolateLeft: "clamp",
                extrapolateRight: "clamp",
              }),
            }}
          >
            Gateway
          </div>
          <div
            style={{
              height: 4,
              borderRadius: 99,
              background: `linear-gradient(90deg, transparent, ${colors.accent}, transparent)`,
              opacity: line,
              transform: `scaleX(${line})`,
              marginTop: 16,
            }}
          />
        </div>

        <FadeUp delay={28}>
          <Panel title="上游模型">
            {["OpenAI / Azure", "Anthropic", "DeepSeek / Kimi / GLM"].map(
              (t) => (
                <Row key={t}>{t}</Row>
              ),
            )}
          </Panel>
        </FadeUp>
      </div>

      <FadeUp delay={42}>
        <div
          style={{
            marginTop: 40,
            padding: "20px 24px",
            borderRadius: 14,
            background: colors.panel,
            border: `1px solid ${colors.panelBorder}`,
            fontFamily: fonts.mono,
            fontSize: 22,
            color: colors.accent,
          }}
        >
          POST /v1/chat/completions &nbsp;·&nbsp; Authorization: Bearer sk-***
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
      border: `1px solid ${colors.panelBorder}`,
      borderRadius: 20,
      padding: 24,
      minHeight: 260,
    }}
  >
    <div
      style={{
        fontSize: 20,
        color: colors.muted,
        marginBottom: 16,
        fontWeight: 600,
      }}
    >
      {title}
    </div>
    <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
      {children}
    </div>
  </div>
);

const Row: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <div
    style={{
      padding: "14px 16px",
      borderRadius: 12,
      background: colors.card,
      fontSize: 24,
      fontWeight: 600,
    }}
  >
    {children}
  </div>
);
