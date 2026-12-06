import React from "react";
import { AbsoluteFill, interpolate, useCurrentFrame } from "remotion";
import { colors, fonts } from "../theme";

/** Swiss Pulse shell: near-black field, hairline grid, registration marks. */
export const SceneShell: React.FC<{
  children: React.ReactNode;
  pad?: number;
  mark?: string;
}> = ({ children, pad = 96, mark = "AI PANEL" }) => {
  const frame = useCurrentFrame();
  const breath = interpolate(Math.sin(frame / 48), [-1, 1], [0.9, 1]);

  return (
    <AbsoluteFill
      style={{
        backgroundColor: colors.bg,
        color: colors.text,
        fontFamily: fonts.sans,
        padding: pad,
        overflow: "hidden",
      }}
    >
      {/* Soft localized glow — not full-screen linear gradient */}
      <div
        style={{
          position: "absolute",
          width: 720,
          height: 520,
          left: -80,
          top: -120,
          borderRadius: "50%",
          background: `radial-gradient(circle, rgba(0,102,255,${0.16 * breath}) 0%, transparent 70%)`,
          pointerEvents: "none",
        }}
      />

      {/* 12-col feel via sparse grid */}
      <div
        style={{
          position: "absolute",
          inset: 0,
          backgroundImage:
            "linear-gradient(rgba(255,255,255,0.035) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,0.035) 1px, transparent 1px)",
          backgroundSize: "160px 160px",
          pointerEvents: "none",
        }}
      />

      {/* Registration marks */}
      <Corner x={48} y={48} />
      <Corner x={1920 - 48} y={48} flipX />
      <Corner x={48} y={1080 - 48} flipY />
      <Corner x={1920 - 48} y={1080 - 48} flipX flipY />

      <div
        style={{
          position: "absolute",
          top: 36,
          left: 96,
          fontFamily: fonts.mono,
          fontSize: 14,
          letterSpacing: 3,
          color: colors.muted,
          textTransform: "uppercase",
        }}
      >
        {mark}
      </div>
      <div
        style={{
          position: "absolute",
          top: 36,
          right: 96,
          fontFamily: fonts.mono,
          fontSize: 14,
          letterSpacing: 3,
          color: colors.accent,
        }}
      >
        1920×1080
      </div>

      <div style={{ position: "relative", width: "100%", height: "100%" }}>
        {children}
      </div>
    </AbsoluteFill>
  );
};

const Corner: React.FC<{
  x: number;
  y: number;
  flipX?: boolean;
  flipY?: boolean;
}> = ({ x, y, flipX, flipY }) => (
  <div
    style={{
      position: "absolute",
      left: x,
      top: y,
      width: 18,
      height: 18,
      borderLeft: flipX ? "none" : `2px solid ${colors.hairline}`,
      borderRight: flipX ? `2px solid ${colors.hairline}` : "none",
      borderTop: flipY ? "none" : `2px solid ${colors.hairline}`,
      borderBottom: flipY ? `2px solid ${colors.hairline}` : "none",
      transform: `translate(${flipX ? "-100%" : "0"}, ${flipY ? "-100%" : "0"})`,
      pointerEvents: "none",
    }}
  />
);
