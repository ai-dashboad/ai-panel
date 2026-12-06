import React from "react";
import { AbsoluteFill } from "remotion";
import { colors, fonts } from "../theme";

const cards = [
  {
    title: "Unified API",
    body: "/v1/chat/completions · /v1/messages · embeddings · images",
  },
  {
    title: "BYOK Providers",
    body: "You paste upstream keys. Employees never hold vendor keys.",
  },
  {
    title: "One-click clients",
    body: "Download Claude settings / install script · copy Cursor config",
  },
  {
    title: "Billing rate",
    body: "charge = cost × group × userRate — shown amounts include markup",
  },
];

/** Feature grid still for README — 1920×1080 */
export const FeatureStill: React.FC = () => {
  return (
    <AbsoluteFill
      style={{
        background: colors.bg,
        color: colors.text,
        fontFamily: fonts.sans,
        padding: 72,
      }}
    >
      <div style={{ fontSize: 44, fontWeight: 800, marginBottom: 12 }}>
        What ships today
      </div>
      <div style={{ fontSize: 24, color: colors.muted, marginBottom: 40 }}>
        Honest delivery — software ready; live models need your upstream keys
      </div>
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "1fr 1fr",
          gap: 24,
        }}
      >
        {cards.map((c) => (
          <div
            key={c.title}
            style={{
              background: colors.panel,
              border: `1px solid ${colors.panelBorder}`,
              borderRadius: 20,
              padding: "28px 30px",
              minHeight: 200,
            }}
          >
            <div
              style={{
                color: colors.accent,
                fontSize: 18,
                fontWeight: 700,
                marginBottom: 12,
                letterSpacing: 0.4,
              }}
            >
              {c.title}
            </div>
            <div style={{ fontSize: 28, fontWeight: 700, lineHeight: 1.35 }}>
              {c.body}
            </div>
          </div>
        ))}
      </div>
    </AbsoluteFill>
  );
};
