import React from "react";
import { AbsoluteFill, useCurrentFrame } from "remotion";
import { colors } from "../theme";

/** Persistent backdrop: slow drifting glows over a faint grid. Lives outside the per-beat sequences. */
export const Bg: React.FC = () => {
  const f = useCurrentFrame();
  const a = Math.sin(f / 150);
  const b = Math.cos(f / 190);
  return (
    <AbsoluteFill style={{ backgroundColor: colors.bg }}>
      <div
        style={{
          position: "absolute",
          width: 1100,
          height: 1100,
          left: -260 + a * 70,
          top: -420 + b * 50,
          borderRadius: "50%",
          background: "radial-gradient(circle, rgba(99,102,241,0.30) 0%, rgba(99,102,241,0) 66%)",
        }}
      />
      <div
        style={{
          position: "absolute",
          width: 1200,
          height: 1200,
          right: -380 - a * 60,
          bottom: -560 + b * 60,
          borderRadius: "50%",
          background: "radial-gradient(circle, rgba(236,72,153,0.20) 0%, rgba(168,85,247,0.10) 40%, rgba(168,85,247,0) 68%)",
        }}
      />
      <AbsoluteFill
        style={{
          opacity: 0.5,
          backgroundImage:
            "linear-gradient(rgba(255,255,255,0.035) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,0.035) 1px, transparent 1px)",
          backgroundSize: "64px 64px",
          maskImage: "radial-gradient(ellipse at 50% 45%, #000 20%, transparent 78%)",
          WebkitMaskImage: "radial-gradient(ellipse at 50% 45%, #000 20%, transparent 78%)",
        }}
      />
    </AbsoluteFill>
  );
};
