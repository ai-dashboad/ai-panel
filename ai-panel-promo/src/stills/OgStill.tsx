import React from "react";
import { AbsoluteFill } from "remotion";
import { colors, fonts } from "../theme";

/** Open Graph / social share — 1200×630 */
export const OgStill: React.FC = () => {
  return (
    <AbsoluteFill
      style={{
        background: `linear-gradient(135deg, #0B1220 0%, #122033 45%, #0A1628 100%)`,
        color: colors.text,
        fontFamily: fonts.sans,
        padding: "48px 56px",
      }}
    >
      <div
        style={{
          position: "absolute",
          width: 420,
          height: 420,
          right: -40,
          top: -80,
          borderRadius: "50%",
          background: "radial-gradient(circle, rgba(45,212,191,0.28), transparent 70%)",
        }}
      />
      <div style={{ position: "relative", height: "100%", display: "flex", flexDirection: "column", justifyContent: "center" }}>
        <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 20 }}>
          <div
            style={{
              width: 48,
              height: 48,
              borderRadius: 14,
              background: `linear-gradient(145deg, ${colors.accent}, #0F766E)`,
              display: "grid",
              placeItems: "center",
              fontWeight: 800,
              fontSize: 20,
            }}
          >
            AI
          </div>
          <span style={{ fontSize: 24, fontWeight: 700 }}>AI Panel</span>
        </div>
        <div style={{ fontSize: 48, fontWeight: 800, letterSpacing: -1, lineHeight: 1.15, maxWidth: 900 }}>
          Self-hosted OpenAI / Anthropic gateway
        </div>
        <div style={{ marginTop: 16, fontSize: 24, color: colors.muted, maxWidth: 860, lineHeight: 1.4 }}>
          BYOK upstream · Panel keys · billing rate · Claude / Cursor setup
        </div>
        <div
          style={{
            marginTop: 28,
            fontFamily: fonts.mono,
            fontSize: 18,
            color: colors.accent,
          }}
        >
          ai.dtok.io
        </div>
      </div>
    </AbsoluteFill>
  );
};
