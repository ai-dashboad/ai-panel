import React from "react";
import {
  AbsoluteFill,
  OffthreadVideo,
  interpolate,
  staticFile,
  useCurrentFrame,
} from "remotion";
import { colors, fonts } from "../theme";
import { ParticleOverlay, type ParticleType } from "./ParticleOverlay";
import {
  BeatProgress,
  BeatWhoosh,
  HudTicker,
  Scanlines,
  TransitionFlash,
} from "./FxLayers";

export type Beat = {
  id: string;
  title: string;
  visual: "graphic" | "footage" | string;
  footage: string | null;
  durationInFrames: number;
};

type Props = {
  beat: Beat;
  children?: React.ReactNode;
  caption?: string;
  particles?: ParticleType;
  showHud?: boolean;
};

/** Real UI footage (or graphic children) + lower-third, particles, flash. */
export const BeatShell: React.FC<Props> = ({
  beat,
  children,
  caption,
  particles = "sparkles",
  showHud = true,
}) => {
  const frame = useCurrentFrame();
  const labelOpacity = interpolate(
    frame,
    [0, 12, Math.max(24, beat.durationInFrames - 18), beat.durationInFrames],
    [0, 1, 1, 0],
    { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
  );

  // Ken Burns slow push-in on footage
  const zoom = interpolate(
    frame,
    [0, Math.max(1, beat.durationInFrames)],
    [1, 1.08],
    { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
  );
  const panX = interpolate(
    frame,
    [0, Math.max(1, beat.durationInFrames)],
    [0, -1.5],
    { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
  );

  return (
    <AbsoluteFill style={{ backgroundColor: colors.bg, fontFamily: fonts.sans }}>
      {beat.footage ? (
        <AbsoluteFill style={{ overflow: "hidden" }}>
          <div
            style={{
              width: "100%",
              height: "100%",
              transform: `scale(${zoom}) translateX(${panX}%)`,
              transformOrigin: "center center",
            }}
          >
            <OffthreadVideo
              src={staticFile(`footage/${beat.footage}`)}
              style={{ width: "100%", height: "100%", objectFit: "cover" }}
              muted
            />
          </div>
          <AbsoluteFill
            style={{
              background:
                "linear-gradient(180deg, rgba(8,12,20,0.55) 0%, rgba(8,12,20,0.12) 38%, rgba(8,12,20,0.82) 100%)",
            }}
          />
        </AbsoluteFill>
      ) : null}

      {children}

      <ParticleOverlay
        type={particles}
        color={colors.accent}
        count={particles === "data-bits" ? 28 : 18}
        intensity={beat.footage ? 0.4 : 0.55}
      />
      <Scanlines opacity={0.06} />
      <TransitionFlash />
      <BeatWhoosh />
      {showHud ? <HudTicker label={beat.id} /> : null}
      <BeatProgress durationInFrames={beat.durationInFrames} />

      <div
        style={{
          position: "absolute",
          left: 64,
          bottom: 64,
          opacity: labelOpacity,
          maxWidth: 1180,
        }}
      >
        <div
          style={{
            fontSize: 16,
            letterSpacing: 3.5,
            textTransform: "uppercase",
            color: colors.accent,
            marginBottom: 10,
            fontWeight: 700,
          }}
        >
          {beat.title}
        </div>
        {caption ? (
          <div
            style={{
              fontSize: 38,
              fontWeight: 750,
              color: "#fff",
              lineHeight: 1.32,
              textShadow: "0 4px 28px rgba(0,0,0,0.55)",
            }}
          >
            {caption}
          </div>
        ) : null}
      </div>
    </AbsoluteFill>
  );
};
