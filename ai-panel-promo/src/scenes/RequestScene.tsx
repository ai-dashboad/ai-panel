import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

const steps = ["鉴权", "限流", "路由", "降级", "响应", "计费"];

export const RequestScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const active = Math.min(
    steps.length - 1,
    Math.floor(
      interpolate(frame, [16, 90], [0, steps.length - 0.01], {
        extrapolateLeft: "clamp",
        extrapolateRight: "clamp",
      }),
    ),
  );

  return (
    <SceneShell mark="08 / PATH">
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
          REQUEST LIFECYCLE
        </div>
      </FadeUp>
      <FadeUp delay={4}>
        <div style={{ fontSize: 64, fontWeight: 800, letterSpacing: -1 }}>
          一次请求，闭环跑完
        </div>
      </FadeUp>

      <div
        style={{
          marginTop: 56,
          display: "flex",
          gap: 12,
          alignItems: "stretch",
        }}
      >
        {steps.map((step, i) => {
          const t = spring({
            frame: frame - (12 + i * 5),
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
                  border: `2px solid ${on ? colors.accent : colors.panelBorder}`,
                  borderRadius: 2,
                  padding: "28px 14px",
                  textAlign: "center",
                  minHeight: 150,
                }}
              >
                <div
                  style={{
                    fontFamily: fonts.mono,
                    fontSize: 18,
                    color: on ? colors.accent : colors.muted,
                    marginBottom: 12,
                    fontWeight: 800,
                  }}
                >
                  0{i + 1}
                </div>
                <div style={{ fontSize: 26, fontWeight: 800 }}>{step}</div>
              </div>
              {i < steps.length - 1 ? (
                <div
                  style={{
                    width: 16,
                    alignSelf: "center",
                    height: 2,
                    background: i < active ? colors.accent : colors.panelBorder,
                  }}
                />
              ) : null}
            </React.Fragment>
          );
        })}
      </div>

      <FadeUp delay={48}>
        <div
          style={{
            marginTop: 40,
            background: colors.panel,
            borderRadius: 2,
            border: `2px solid ${colors.panelBorder}`,
            padding: 24,
            fontFamily: fonts.mono,
            fontSize: 22,
            lineHeight: 1.7,
            color: colors.muted,
          }}
        >
          <span style={{ color: colors.ok }}>200</span> OK · model=
          <span style={{ color: colors.text }}>claude-sonnet-4</span> · latency=
          <span style={{ color: colors.accent }}>1.18s</span>
        </div>
      </FadeUp>
    </SceneShell>
  );
};
