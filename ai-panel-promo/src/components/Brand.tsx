import React from "react";
import { colors, fonts } from "../theme";

/** The AI Panel mark: a relay node fanning out to upstreams. Same drawing as assets/ai-panel-mark.svg. */
export const Mark: React.FC<{ size?: number }> = ({ size = 56 }) => (
  <svg width={size} height={size} viewBox="0 0 200 200" role="img" aria-label="AI Panel">
    <defs>
      <linearGradient id="mk" x1="0" y1="0" x2="1" y2="1">
        <stop offset="0" stopColor={colors.indigo} />
        <stop offset="0.55" stopColor={colors.violet} />
        <stop offset="1" stopColor={colors.pink} />
      </linearGradient>
    </defs>
    <rect width="200" height="200" rx="46" fill="url(#mk)" />
    <g stroke="#fff" strokeWidth="9" strokeLinecap="round" fill="none" opacity="0.95">
      <path d="M50 100 H98" />
      <path d="M98 100 C124 100 122 62 150 62" />
      <path d="M98 100 C124 100 122 138 150 138" />
    </g>
    <circle cx="50" cy="100" r="13" fill="#fff" />
    <circle cx="100" cy="100" r="19" fill="#fff" />
    <circle cx="152" cy="62" r="13" fill="#fff" />
    <circle cx="152" cy="138" r="13" fill="#fff" />
  </svg>
);

export const TopBar: React.FC<{ right: string }> = ({ right }) => (
  <div
    style={{
      position: "absolute",
      left: 80,
      right: 80,
      top: 44,
      height: 64,
      display: "flex",
      alignItems: "center",
      justifyContent: "space-between",
      fontFamily: fonts.sans,
    }}
  >
    <div style={{ display: "flex", alignItems: "center", gap: 16 }}>
      <Mark size={44} />
      <div style={{ color: colors.text, fontSize: 28, fontWeight: 700, letterSpacing: -0.4 }}>AI Panel</div>
    </div>
    <div
      style={{
        color: colors.muted,
        fontFamily: fonts.mono,
        fontSize: 18,
        letterSpacing: 1,
        padding: "8px 18px",
        borderRadius: 999,
        border: `1px solid ${colors.panelBorder}`,
        background: colors.panel,
      }}
    >
      {right}
    </div>
  </div>
);
