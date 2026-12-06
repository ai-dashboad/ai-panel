import React from "react";
import { AbsoluteFill, OffthreadVideo, staticFile, useCurrentFrame, interpolate } from "remotion";
import { colors, fonts } from "../theme";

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
};

/** Real UI footage with lower-third caption synced to the VO beat. */
export const BeatShell: React.FC<Props> = ({ beat, children, caption }) => {
  const frame = useCurrentFrame();
  const labelOpacity = interpolate(
    frame,
    [0, 12, Math.max(24, beat.durationInFrames - 18), beat.durationInFrames],
    [0, 1, 1, 0],
    { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
  );

  return (
    <AbsoluteFill style={{ backgroundColor: colors.bg, fontFamily: fonts.sans }}>
      {beat.footage ? (
        <AbsoluteFill>
          <OffthreadVideo
            src={staticFile(`footage/${beat.footage}`)}
            style={{ width: "100%", height: "100%", objectFit: "cover" }}
            muted
          />
          <AbsoluteFill
            style={{
              background:
                "linear-gradient(180deg, rgba(8,12,20,0.55) 0%, rgba(8,12,20,0.15) 40%, rgba(8,12,20,0.75) 100%)",
            }}
          />
        </AbsoluteFill>
      ) : null}

      {children}

      <div
        style={{
          position: "absolute",
          left: 64,
          bottom: 56,
          opacity: labelOpacity,
          maxWidth: 1100,
        }}
      >
        <div
          style={{
            fontSize: 18,
            letterSpacing: 3,
            textTransform: "uppercase",
            color: colors.accent,
            marginBottom: 8,
            fontWeight: 600,
          }}
        >
          {beat.title}
        </div>
        {caption ? (
          <div
            style={{
              fontSize: 36,
              fontWeight: 700,
              color: "#fff",
              lineHeight: 1.35,
              textShadow: "0 2px 16px rgba(0,0,0,0.45)",
            }}
          >
            {caption}
          </div>
        ) : null}
      </div>
    </AbsoluteFill>
  );
};
