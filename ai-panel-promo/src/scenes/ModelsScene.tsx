import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { SceneShell } from "../components/SceneShell";
import { FadeUp } from "../components/motion";
import { colors, fonts } from "../theme";

const models = [
  { id: "claude-sonnet-4", provider: "A", inP: "$4.5", outP: "$22.5", ok: 100 },
  { id: "claude-opus-4", provider: "A", inP: "$22.5", outP: "$112.5", ok: 98 },
  { id: "gpt-4o", provider: "O", inP: "$3.0", outP: "$12.0", ok: 99 },
  { id: "deepseek-chat", provider: "D", inP: "$0.04", outP: "$0.08", ok: 97 },
  { id: "kimi-k2.5", provider: "K", inP: "$0.6", outP: "$2.4", ok: 96 },
  { id: "gemini-2.0-flash", provider: "G", inP: "$0.11", outP: "$0.44", ok: 99 },
];

export const ModelsScene: React.FC = () => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const highlight = Math.min(
    models.length - 1,
    Math.floor(interpolate(frame, [30, 110], [0, models.length - 0.01], {
      extrapolateLeft: "clamp",
      extrapolateRight: "clamp",
    })),
  );

  return (
    <SceneShell pad={72}>
      <div style={{ display: "grid", gridTemplateColumns: "280px 1fr", gap: 28, height: "100%" }}>
        <FadeUp>
          <aside
            style={{
              background: colors.panel,
              border: `1px solid ${colors.panelBorder}`,
              borderRadius: 18,
              padding: 22,
              height: "100%",
            }}
          >
            <Section title="分组">
              <SideItem active label="Claude-Official" mult="x1.5" />
              <SideItem label="OpenAI-Main" mult="x1.2" />
              <SideItem label="Domestic-Agg" mult="x0.3" />
            </Section>
            <Section title="供应商">
              <SideItem label="Anthropic" count="12" />
              <SideItem label="OpenAI" count="7" />
              <SideItem label="DeepSeek" count="3" />
            </Section>
          </aside>
        </FadeUp>

        <div>
          <FadeUp>
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "end" }}>
              <div>
                <div style={{ fontSize: 52, fontWeight: 800 }}>模型运营台</div>
                <div style={{ marginTop: 8, fontSize: 26, color: colors.muted }}>
                  CC Switch 风格目录 · 实时健康与员工售价
                </div>
              </div>
              <div style={{ fontSize: 22, color: colors.muted }}>6 / 40+</div>
            </div>
          </FadeUp>

          <div
            style={{
              marginTop: 28,
              display: "grid",
              gridTemplateColumns: "repeat(3, 1fr)",
              gap: 16,
            }}
          >
            {models.map((m, i) => {
              const t = spring({
                frame: frame - (12 + i * 4),
                fps,
                config: { damping: 18 },
              });
              const active = i === highlight;
              return (
                <div
                  key={m.id}
                  style={{
                    opacity: t,
                    transform: `translateY(${interpolate(t, [0, 1], [20, 0])}px) scale(${active ? 1.03 : 1})`,
                    background: colors.card,
                    border: `1px solid ${active ? colors.accent : colors.panelBorder}`,
                    borderRadius: 16,
                    padding: 18,
                    boxShadow: active
                      ? "0 0 0 1px rgba(45,212,191,0.35), 0 16px 40px rgba(0,0,0,0.35)"
                      : "none",
                  }}
                >
                  <div style={{ display: "flex", justifyContent: "space-between" }}>
                    <div
                      style={{
                        fontFamily: fonts.mono,
                        fontSize: 18,
                        fontWeight: 700,
                      }}
                    >
                      {m.id}
                    </div>
                    <div
                      style={{
                        width: 26,
                        height: 26,
                        borderRadius: "50%",
                        background: colors.accentSoft,
                        color: colors.accent,
                        display: "grid",
                        placeItems: "center",
                        fontSize: 13,
                        fontWeight: 800,
                      }}
                    >
                      {m.provider}
                    </div>
                  </div>
                  <div style={{ marginTop: 14, fontSize: 15, color: colors.muted }}>
                    Dynamic pricing
                  </div>
                  <div style={{ marginTop: 4, fontSize: 17, fontWeight: 600 }}>
                    In {m.inP} / 1M · Out {m.outP} / 1M
                  </div>
                  <div
                    style={{
                      marginTop: 14,
                      display: "flex",
                      gap: 2,
                      height: 8,
                    }}
                  >
                    {Array.from({ length: 18 }).map((_, s) => (
                      <i
                        key={s}
                        style={{
                          flex: 1,
                          borderRadius: 1,
                          background:
                            s > 15 && i % 3 === 1 ? colors.danger : colors.ok,
                          display: "block",
                        }}
                      />
                    ))}
                  </div>
                  <div
                    style={{
                      marginTop: 10,
                      display: "flex",
                      justifyContent: "space-between",
                      fontSize: 14,
                      color: colors.muted,
                    }}
                  >
                    <span>{m.ok.toFixed(2)}%</span>
                    <span>1.2s</span>
                    <span>72t/s</span>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </SceneShell>
  );
};

const Section: React.FC<{ title: string; children: React.ReactNode }> = ({
  title,
  children,
}) => (
  <div style={{ marginBottom: 22 }}>
    <div
      style={{
        fontSize: 14,
        color: colors.muted,
        letterSpacing: 1,
        textTransform: "uppercase",
        marginBottom: 10,
      }}
    >
      {title}
    </div>
    <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
      {children}
    </div>
  </div>
);

const SideItem: React.FC<{
  label: string;
  mult?: string;
  count?: string;
  active?: boolean;
}> = ({ label, mult, count, active }) => (
  <div
    style={{
      display: "flex",
      justifyContent: "space-between",
      padding: "10px 12px",
      borderRadius: 10,
      background: active ? colors.accentSoft : "transparent",
      color: active ? colors.accent : colors.text,
      fontSize: 16,
      fontWeight: active ? 700 : 500,
    }}
  >
    <span>
      {label}{" "}
      {mult ? (
        <span style={{ color: colors.accent, marginLeft: 4 }}>{mult}</span>
      ) : null}
    </span>
    <span style={{ color: colors.muted }}>{count}</span>
  </div>
);
