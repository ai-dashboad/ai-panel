import React from "react";
import {
  AbsoluteFill,
  Audio,
  interpolate,
  staticFile,
  useCurrentFrame,
  useVideoConfig,
} from "remotion";
import { colors, fonts } from "../theme";

/** Brief white/teal flash at beat start — cut polish. */
export const TransitionFlash: React.FC<{ frames?: number }> = ({
  frames = 10,
}) => {
  const frame = useCurrentFrame();
  const opacity = interpolate(frame, [0, 2, frames], [0.55, 0.22, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <AbsoluteFill
      style={{
        pointerEvents: "none",
        background: `radial-gradient(ellipse at 50% 40%, rgba(45,212,191,${opacity}) 0%, rgba(8,12,20,${opacity * 0.35}) 60%, transparent 100%)`,
      }}
    />
  );
};

/** Subtle CRT / HUD scanlines. */
export const Scanlines: React.FC<{ opacity?: number }> = ({ opacity = 0.08 }) => {
  const frame = useCurrentFrame();
  const drift = (frame % 120) / 120;

  return (
    <AbsoluteFill
      style={{
        pointerEvents: "none",
        opacity,
        backgroundImage:
          "repeating-linear-gradient(0deg, transparent, transparent 2px, rgba(0,0,0,0.35) 3px)",
        backgroundPosition: `0 ${drift * 8}px`,
        mixBlendMode: "multiply",
      }}
    />
  );
};

/** Top-right live telemetry strip — “produced, not generated” density. */
export const HudTicker: React.FC<{ label: string }> = ({ label }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const opacity = interpolate(frame, [0, 12], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const sec = (frame / fps).toFixed(1);

  return (
    <div
      style={{
        position: "absolute",
        top: 36,
        right: 48,
        opacity,
        fontFamily: fonts.mono,
        fontSize: 14,
        color: colors.accent,
        letterSpacing: 1.5,
        textAlign: "right",
        lineHeight: 1.6,
        textShadow: "0 2px 12px rgba(0,0,0,0.5)",
      }}
    >
      <div style={{ opacity: 0.7 }}>AI-PANEL · LIVE</div>
      <div>{label.toUpperCase()}</div>
      <div style={{ color: colors.muted }}>T+{sec}s</div>
    </div>
  );
};

/** Soft whoosh at beat start (optional asset). */
export const BeatWhoosh: React.FC = () => {
  const frame = useCurrentFrame();
  if (frame > 20) return null;
  return (
    <Audio src={staticFile("audio/sfx-whoosh.wav")} volume={0.35} startFrom={0} />
  );
};

/** Progress rail at bottom edge. */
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
        left: 0,
        right: 0,
        bottom: 0,
        height: 4,
        background: "rgba(148,163,184,0.15)",
      }}
    >
      <div
        style={{
          width: `${p * 100}%`,
          height: "100%",
          background: `linear-gradient(90deg, ${colors.accent}, #5EEAD4)`,
          boxShadow: `0 0 12px ${colors.accent}`,
        }}
      />
    </div>
  );
};
