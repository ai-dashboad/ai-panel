import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

const steps = [
  "鉴权 API Key",
  "限流检查",
  "模型路由",
  "熔断 / Fallback",
  "上游响应",
  "用量记账",
];

export const RequestScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const active = Math.min(
    steps.length - 1,
    Math.floor(
      interpolate(frame, [20, 110], [0, steps.length - 0.01], {
        extrapolateLeft: "clamp",
        extrapolateRight: "clamp",
      }),
    ),
  );

  return (
    <SceneShell>
      <FadeUp>
        <div style={{ fontSize: 64, fontWeight: 800 }}>请求一路丝滑</div>
      </FadeUp>
      <FadeUp delay={8}>
        <div style={{ marginTop: 12, fontSize: 30, color: colors.muted }}>
          鉴权 → 限流 → 路由 → 降级 → 计费，全自动闭环
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 64,
          display: "flex",
          gap: 14,
          alignItems: "stretch",
        }}
      >
        {steps.map((step, i) => {
          const t = spring({
            frame: frame - (16 + i * 6),
            fps,
            config: { damping: 16 },
          });
          const on = i <= active;
          return (
            <React.Fragment key={step}>
              <div
                style={{
                  flex: 1,
                  opacity: t,
                  transform: `translateY(${interpolate(t, [0, 1], [18, 0])}px)`,
                  background: on ? colors.accentSoft : colors.panel,
                  border: `1px solid ${on ? colors.accent : colors.panelBorder}`,
                  borderRadius: 18,
                  padding: "22px 16px",
                  textAlign: "center",
                  minHeight: 140,
                  display: "flex",
                  flexDirection: "column",
                  justifyContent: "center",
                }}
              >
                <div
                  style={{
                    width: 36,
                    height: 36,
                    borderRadius: "50%",
                    margin: "0 auto 12px",
                    background: on ? colors.accent : colors.card,
                    color: on ? "#042F2E" : colors.muted,
                    display: "grid",
                    placeItems: "center",
                    fontWeight: 800,
                  }}
                >
                  {i + 1}
                </div>
                <div style={{ fontSize: 22, fontWeight: 700 }}>{step}</div>
              </div>
              {i < steps.length - 1 ? (
                <div
                  style={{
                    width: 18,
                    alignSelf: "center",
                    height: 3,
                    borderRadius: 99,
                    background: i < active ? colors.accent : colors.panelBorder,
                  }}
                />
              ) : null}
            </React.Fragment>
          );
        })}
      </div>

      <FadeUp delay={50}>
        <div
          style={{
            marginTop: 40,
            background: "#07111F",
            borderRadius: 16,
            border: `1px solid ${colors.panelBorder}`,
            padding: 24,
            fontFamily: fonts.mono,
            fontSize: 20,
            lineHeight: 1.7,
            color: colors.muted,
          }}
        >
          <div>
            <span style={{ color: colors.accent }}>200</span> OK · model=
            <span style={{ color: colors.text }}>claude-sonnet-4</span>
          </div>
          <div>
            latency=<span style={{ color: colors.ok }}>1.18s</span> · tokens=
            <span style={{ color: colors.text }}>1,284</span> · fallback=
            <span style={{ color: colors.warn }}>false</span>
          </div>
        </div>
      </FadeUp>
    </SceneShell>
  );
};
