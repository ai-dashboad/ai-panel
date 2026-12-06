import React from "react";
import { AbsoluteFill, interpolate, useCurrentFrame } from "remotion";
import { colors, fonts } from "../theme";

/** Brief accent wipe at beat start — Swiss hard-cut polish, no white flash spam. */
export const TransitionFlash: React.FC = () => {
  const frame = useCurrentFrame();
  const opacity = interpolate(frame, [0, 4, 12], [0.35, 0.12, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const width = interpolate(frame, [0, 12], [100, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <AbsoluteFill style={{ pointerEvents: "none" }}>
      <div
        style={{
          position: "absolute",
          left: 0,
          top: 0,
          bottom: 0,
          width: `${width}%`,
          background: `linear-gradient(90deg, rgba(0,102,255,${opacity}) 0%, transparent 100%)`,
        }}
      />
    </AbsoluteFill>
  );
};

/** Film grain — subtle, replaces CRT scanlines. */
export const Grain: React.FC = () => {
  const frame = useCurrentFrame();
  const shift = (frame * 17) % 100;
  return (
    <AbsoluteFill
      style={{
        pointerEvents: "none",
        opacity: 0.045,
        backgroundImage:
          "url(\"data:image/svg+xml,%3Csvg viewBox='0 0 200 200' xmlns='http://www.w3.org/2000/svg'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='3' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E\")",
        backgroundPosition: `${shift}% ${shift}%`,
        mixBlendMode: "overlay",
      }}
    />
  );
};

/** Thin progress hairline. */
export const BeatProgress: React.FC<{ durationInFrames: number }> = ({
  durationInFrames,
}) => {
  const frame = useCurrentFrame();
  const p = interpolate(frame, [0, Math.max(1, durationInFrames - 1)], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  return (
    <div
      style={{
        position: "absolute",
        left: 96,
        right: 96,
        bottom: 36,
        height: 2,
        background: "rgba(255,255,255,0.08)",
      }}
    >
      <div
        style={{
          width: `${p * 100}%`,
          height: "100%",
          background: colors.accent,
        }}
      />
    </div>
  );
};

export const CaptionBar: React.FC<{
  title: string;
  caption?: string;
  opacity: number;
}> = ({ title, caption, opacity }) => (
  <div
    style={{
      position: "absolute",
      left: 96,
      bottom: 64,
      opacity,
      maxWidth: 1200,
      borderLeft: `3px solid ${colors.accent}`,
      paddingLeft: 28,
    }}
  >
    <div
      style={{
        fontFamily: fonts.mono,
        fontSize: 15,
        letterSpacing: 4,
        textTransform: "uppercase",
        color: colors.accent,
        marginBottom: 10,
        fontWeight: 700,
      }}
    >
      {title}
    </div>
    {caption ? (
      <div
        style={{
          fontFamily: fonts.display,
          fontSize: 40,
          fontWeight: 700,
          color: colors.text,
          lineHeight: 1.25,
          letterSpacing: -0.5,
        }}
      >
        {caption}
      </div>
    ) : null}
  </div>
);
