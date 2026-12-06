import React from "react";
import { AbsoluteFill } from "remotion";
import { colors, fonts } from "../theme";

/** README / landing hero still — 1920×1080 */
export const HeroStill: React.FC = () => {
  return (
    <AbsoluteFill
      style={{
        background: `radial-gradient(1100px 640px at 18% -10%, #1A3348 0%, ${colors.bg} 50%, #060A12 100%)`,
        color: colors.text,
        fontFamily: fonts.sans,
        padding: 80,
      }}
    >
      <div
        style={{
          position: "absolute",
          inset: 0,
          backgroundImage:
            "linear-gradient(rgba(148,163,184,0.06) 1px, transparent 1px), linear-gradient(90deg, rgba(148,163,184,0.06) 1px, transparent 1px)",
          backgroundSize: "56px 56px",
          opacity: 0.4,
        }}
      />
      <div
        style={{
          position: "relative",
          height: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "center",
          maxWidth: 1200,
        }}
      >
        <div
          style={{
            display: "inline-flex",
            alignItems: "center",
            gap: 14,
            marginBottom: 28,
          }}
        >
          <div
            style={{
              width: 64,
              height: 64,
              borderRadius: 18,
              background: `linear-gradient(145deg, ${colors.accent}, #0F766E)`,
              display: "grid",
              placeItems: "center",
              fontWeight: 800,
              fontSize: 28,
            }}
          >
            AI
          </div>
          <div style={{ fontSize: 28, fontWeight: 700, letterSpacing: 0.5 }}>
            AI Panel
          </div>
        </div>
        <div
          style={{
            fontSize: 72,
            fontWeight: 800,
            letterSpacing: -1.5,
            lineHeight: 1.12,
            marginBottom: 22,
          }}
        >
          Self-hosted AI API gateway
        </div>
        <div
          style={{
            fontSize: 30,
            color: colors.muted,
            lineHeight: 1.45,
            maxWidth: 980,
            marginBottom: 36,
          }}
        >
          One OpenAI / Anthropic endpoint for your team. Bring your own upstream
          keys. Issue Panel <span style={{ color: colors.accent }}>sk-…</span>{" "}
          keys. Claude Code & Cursor one-click config. Per-user billing rate.
        </div>
        <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
          {["BYOK upstream", "Panel sk-…", "Billing rate", "Docker / Coolify"].map(
            (t) => (
              <div
                key={t}
                style={{
                  padding: "10px 18px",
                  borderRadius: 999,
                  border: `1px solid ${colors.panelBorder}`,
                  background: colors.panel,
                  fontSize: 20,
                  fontWeight: 600,
                }}
              >
                {t}
              </div>
            ),
          )}
        </div>
        <div
          style={{
            marginTop: 48,
            fontFamily: fonts.mono,
            fontSize: 22,
            color: colors.accent,
          }}
        >
          ai.dtok.io · github.com/ai-dashboad/ai-panel
        </div>
      </div>
    </AbsoluteFill>
  );
};
