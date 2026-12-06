import React from "react";
import { AbsoluteFill } from "remotion";
import { colors, fonts } from "../theme";

export const SceneShell: React.FC<{
  children: React.ReactNode;
  pad?: number;
}> = ({ children, pad = 100 }) => {
  return (
    <AbsoluteFill
      style={{
        background: `radial-gradient(1200px 700px at 20% 0%, #152038 0%, ${colors.bg} 55%, #070B14 100%)`,
        color: colors.text,
        fontFamily: fonts.sans,
        padding: pad,
        overflow: "hidden",
      }}
    >
      <div
        style={{
          position: "absolute",
          inset: 0,
          backgroundImage:
            "linear-gradient(rgba(148,163,184,0.05) 1px, transparent 1px), linear-gradient(90deg, rgba(148,163,184,0.05) 1px, transparent 1px)",
          backgroundSize: "48px 48px",
          opacity: 0.35,
          pointerEvents: "none",
        }}
      />
      <div style={{ position: "relative", width: "100%", height: "100%" }}>
        {children}
      </div>
    </AbsoluteFill>
  );
};
