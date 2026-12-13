import React from "react";
import { Img, interpolate, staticFile, useCurrentFrame } from "remotion";
import { colors, fonts } from "../theme";

export interface KenBurns {
  from?: number;
  to?: number;
  /** focus point (0..1) the zoom drifts toward */
  fx?: number;
  fy?: number;
}

/** A real console screenshot in a browser chrome, with a slow Ken Burns zoom. Viewport is 1.6:1 like the shots. */
export const BrowserFrame: React.FC<{
  src: string;
  width: number;
  url?: string;
  kb?: KenBurns;
  delay?: number;
  style?: React.CSSProperties;
}> = ({ src, width, url = "ai.example.com", kb, delay = 0, style }) => {
  const frame = useCurrentFrame();
  const h = Math.round(width / 1.6);
  const { from = 1.0, to = 1.1, fx = 0.5, fy = 0.35 } = kb ?? {};
  const t = interpolate(frame - delay, [0, 240], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const scale = from + (to - from) * t;
  const enter = interpolate(frame - delay, [0, 16], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <div
      style={{
        width,
        borderRadius: 18,
        overflow: "hidden",
        border: `1px solid ${colors.panelBorder}`,
        background: "#0b0b14",
        boxShadow: "0 40px 120px rgba(0,0,0,0.65), 0 0 0 1px rgba(255,255,255,0.03), 0 0 90px rgba(99,102,241,0.18)",
        opacity: enter,
        transform: `translateY(${(1 - enter) * 30}px)`,
        ...style,
      }}
    >
      <div
        style={{
          height: 42,
          display: "flex",
          alignItems: "center",
          gap: 9,
          padding: "0 18px",
          background: "linear-gradient(180deg, #15151f, #101019)",
          borderBottom: `1px solid ${colors.panelBorder}`,
        }}
      >
        {["#ff5f57", "#febc2e", "#28c840"].map((c) => (
          <span key={c} style={{ width: 12, height: 12, borderRadius: 6, background: c, opacity: 0.9 }} />
        ))}
        <div
          style={{
            marginLeft: 18,
            flex: 1,
            maxWidth: 420,
            height: 24,
            borderRadius: 12,
            background: "rgba(255,255,255,0.06)",
            color: colors.muted,
            fontFamily: fonts.mono,
            fontSize: 13,
            lineHeight: "24px",
            textAlign: "center",
          }}
        >
          {url}
        </div>
      </div>
      <div style={{ width, height: h, overflow: "hidden", position: "relative" }}>
        <Img
          src={staticFile(src)}
          style={{
            width: "100%",
            height: "100%",
            objectFit: "cover",
            transformOrigin: `${fx * 100}% ${fy * 100}%`,
            transform: `scale(${scale})`,
          }}
        />
      </div>
    </div>
  );
};
