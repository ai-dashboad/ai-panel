import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp, TypeLine } from "../components/motion";
import { colors, fonts } from "../theme";

export const ApiKeyScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const btn = spring({ frame: frame - 28, fps, config: { damping: 16 } });
  const reveal = interpolate(frame, [48, 70], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <SceneShell>
      <FadeUp>
        <div style={{ fontSize: 64, fontWeight: 800 }}>创建员工 API Key</div>
      </FadeUp>
      <FadeUp delay={8}>
        <div style={{ marginTop: 12, fontSize: 30, color: colors.muted }}>
          创建后下载 Claude settings / 安装脚本 · 一键复制 Cursor 配置
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 56,
          display: "grid",
          gridTemplateColumns: "1.1fr 0.9fr",
          gap: 28,
        }}
      >
        <FadeUp delay={16}>
          <div
            style={{
              background: colors.panel,
              border: `1px solid ${colors.panelBorder}`,
              borderRadius: 20,
              padding: 28,
            }}
          >
            <Field label="Key 名称" value="engineering-default" />
            <Field label="所属分组" value="Claude-Official · x1.5" />
            <Field label="月度配额" value="2,000,000 tokens" />
            <div
              style={{
                marginTop: 28,
                display: "inline-flex",
                opacity: btn,
                transform: `scale(${interpolate(btn, [0, 1], [0.9, 1])})`,
                background: colors.accent,
                color: "#042F2E",
                fontWeight: 800,
                fontSize: 24,
                padding: "16px 28px",
                borderRadius: 14,
              }}
            >
              生成 API Key
            </div>
          </div>
        </FadeUp>

        <div
          style={{
            opacity: reveal,
            transform: `translateY(${interpolate(reveal, [0, 1], [24, 0])}px)`,
            background: "#07111F",
            border: `1px solid ${colors.accent}`,
            borderRadius: 20,
            padding: 28,
            boxShadow: "0 0 40px rgba(45,212,191,0.2)",
          }}
        >
          <div style={{ color: colors.ok, fontSize: 20, fontWeight: 700 }}>
            已创建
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
            <TypeLine
              text="sk-aip_7f3c9e2b1d884a0c9b6e..."
              delay={52}
            />
          </div>
          <div style={{ marginTop: 24, color: colors.muted, fontSize: 18 }}>
            复制一次后妥善保存，可立即调用 /v1
          </div>
        </div>
      </div>
    </SceneShell>
  );
};

const Field: React.FC<{ label: string; value: string }> = ({ label, value }) => (
  <div style={{ marginBottom: 20 }}>
    <div style={{ color: colors.muted, fontSize: 18, marginBottom: 8 }}>
      {label}
    </div>
    <div
      style={{
        background: colors.card,
        borderRadius: 12,
        padding: "14px 16px",
        fontSize: 24,
        fontWeight: 600,
      }}
    >
      {value}
    </div>
  </div>
);
