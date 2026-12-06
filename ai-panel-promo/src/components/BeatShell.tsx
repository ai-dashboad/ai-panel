import React from "react";
import {
  AbsoluteFill,
  OffthreadVideo,
  interpolate,
  staticFile,
  useCurrentFrame,
} from "remotion";
import { colors, fonts } from "../theme";
import { BeatProgress, CaptionBar, Grain, TransitionFlash } from "./FxLayers";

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

/** Footage or graphic + Swiss caption bar. No particle spam. */
export const BeatShell: React.FC<Props> = ({ beat, children, caption }) => {
  const frame = useCurrentFrame();
  const labelOpacity = interpolate(
    frame,
    [0, 10, Math.max(20, beat.durationInFrames - 14), beat.durationInFrames],
    [0, 1, 1, 0],
    { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
  );

  const zoom = interpolate(
    frame,
    [0, Math.max(1, beat.durationInFrames)],
    [1, 1.05],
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
              transform: `scale(${zoom})`,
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
                "linear-gradient(180deg, rgba(10,10,10,0.45) 0%, rgba(10,10,10,0.08) 42%, rgba(10,10,10,0.88) 100%)",
            }}
          />
        </AbsoluteFill>
      ) : null}

      {children}

      <Grain />
      <TransitionFlash />
      <BeatProgress durationInFrames={beat.durationInFrames} />
      <CaptionBar title={beat.title} caption={caption} opacity={labelOpacity} />
    </AbsoluteFill>
  );
};
