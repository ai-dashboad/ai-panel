import React from "react";
import {
  AbsoluteFill,
  interpolate,
  useCurrentFrame,
  useVideoConfig,
} from "remotion";

/** Deterministic PRNG — same seed → same value every frame (Remotion-safe). */
function seededRandom(seed: number): number {
  const x = Math.sin(seed * 12.9898 + seed * 78.233) * 43758.5453;
  return x - Math.floor(x);
}

export type ParticleType =
  | "fireflies"
  | "sparkles"
  | "mist"
  | "light-rays"
  | "data-bits";

type Props = {
  type: ParticleType;
  count?: number;
  color?: string;
  intensity?: number;
};

const Fireflies: React.FC<{
  count: number;
  color: string;
  intensity: number;
}> = ({ count, color, intensity }) => {
  const frame = useCurrentFrame();
  const { fps, durationInFrames } = useVideoConfig();
  const fadeIn = interpolate(frame, [0, fps * 0.6], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
  const fadeOut = interpolate(
    frame,
    [durationInFrames - fps * 0.4, durationInFrames],
    [1, 0],
    { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
  );

  return (
    <AbsoluteFill style={{ pointerEvents: "none" }}>
      {Array.from({ length: count }, (_, i) => {
        const baseX = seededRandom(i * 7 + 1) * 90 + 5;
        const baseY = seededRandom(i * 13 + 2) * 80 + 10;
        const speed = 0.4 + seededRandom(i * 3 + 5) * 1.2;
        const phase = seededRandom(i * 11 + 3) * Math.PI * 2;
        const size = 3 + seededRandom(i * 17 + 4) * 6;
        const t = (frame / fps) * speed;
        const glow = 0.35 + (Math.sin(t * 2.5 + phase) * 0.3 + 0.3);

        return (
          <div
            key={i}
            style={{
              position: "absolute",
              left: `calc(${baseX}% + ${Math.sin(t + phase) * 22}px)`,
              top: `calc(${baseY}% + ${Math.cos(t * 0.7 + phase) * 16}px)`,
              width: size,
              height: size,
              borderRadius: "50%",
              backgroundColor: color,
              opacity: glow * intensity * fadeIn * fadeOut,
              boxShadow: `0 0 ${size * 3}px ${size}px ${color}`,
            }}
          />
        );
      })}
    </AbsoluteFill>
  );
};

const Sparkles: React.FC<{
  count: number;
  color: string;
  intensity: number;
}> = ({ count, color, intensity }) => {
  const frame = useCurrentFrame();
  const { fps, durationInFrames } = useVideoConfig();

  return (
    <AbsoluteFill style={{ pointerEvents: "none" }}>
      {Array.from({ length: count }, (_, i) => {
        const x = seededRandom(i * 7 + 1) * 90 + 5;
        const y = seededRandom(i * 13 + 2) * 85 + 5;
        const size = 6 + seededRandom(i * 17 + 4) * 10;
        const cycleLen = Math.round(fps * (1.1 + seededRandom(i * 23 + 8) * 1.8));
        const offset = Math.round(seededRandom(i * 29 + 9) * durationInFrames);
        const cycleFrame = ((frame - offset) % cycleLen + cycleLen) % cycleLen;
        const alpha = interpolate(
          cycleFrame,
          [0, cycleLen * 0.15, cycleLen * 0.4, cycleLen],
          [0, 1, 0.15, 0],
          { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
        );
        const scale = interpolate(
          cycleFrame,
          [0, cycleLen * 0.25, cycleLen],
          [0.3, 1, 0.55],
          { extrapolateLeft: "clamp", extrapolateRight: "clamp" },
        );

        return (
          <div
            key={i}
            style={{
              position: "absolute",
              left: `${x}%`,
              top: `${y}%`,
              width: size,
              height: size,
              opacity: alpha * intensity,
              transform: `scale(${scale}) rotate(45deg)`,
            }}
          >
            <div
              style={{
                position: "absolute",
                width: "100%",
                height: 2,
                top: "50%",
                marginTop: -1,
                backgroundColor: color,
                boxShadow: `0 0 ${size * 0.8}px ${color}`,
              }}
            />
            <div
              style={{
                position: "absolute",
                width: 2,
                height: "100%",
                left: "50%",
                marginLeft: -1,
                backgroundColor: color,
                boxShadow: `0 0 ${size * 0.8}px ${color}`,
              }}
            />
          </div>
        );
      })}
    </AbsoluteFill>
  );
};

const Mist: React.FC<{
  count: number;
  color: string;
  intensity: number;
}> = ({ count, color, intensity }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const layers = Math.min(count, 5);

  return (
    <AbsoluteFill style={{ pointerEvents: "none", overflow: "hidden" }}>
      {Array.from({ length: layers }, (_, i) => {
        const baseY = 50 + seededRandom(i * 7 + 1) * 40;
        const speed = 0.7 + seededRandom(i * 13 + 2) * 1.1;
        const xDrift = (((frame / fps) * speed * 3) % 200) - 50;
        const pulse = 0.1 + Math.sin((frame / fps) * 0.4 + i * 1.8) * 0.05;

        return (
          <div
            key={i}
            style={{
              position: "absolute",
              left: `${xDrift}%`,
              top: `${baseY}%`,
              width: "160%",
              height: "28%",
              background: `radial-gradient(ellipse at center, ${color}${Math.round(
                pulse * 255,
              )
                .toString(16)
                .padStart(2, "0")} 0%, transparent 70%)`,
              opacity: intensity,
            }}
          />
        );
      })}
    </AbsoluteFill>
  );
};

const LightRays: React.FC<{
  count: number;
  color: string;
  intensity: number;
}> = ({ count, color, intensity }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const rays = Math.min(count, 5);
  const fadeIn = interpolate(frame, [0, fps * 1.0], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });

  return (
    <AbsoluteFill style={{ pointerEvents: "none", overflow: "hidden" }}>
      {Array.from({ length: rays }, (_, i) => {
        const angle = -35 + seededRandom(i * 7 + 1) * 25;
        const xPos = 15 + seededRandom(i * 13 + 2) * 65;
        const beamWidth = 4 + seededRandom(i * 17 + 3) * 8;
        const pulse = 0.08 + Math.sin((frame / fps) * 0.6 + i * 2.2) * 0.05;

        return (
          <div
            key={i}
            style={{
              position: "absolute",
              left: `${xPos}%`,
              top: "-10%",
              width: `${beamWidth}%`,
              height: "120%",
              background: `linear-gradient(180deg, ${color}${Math.round(pulse * 255)
                .toString(16)
                .padStart(2, "0")} 0%, transparent 80%)`,
              transform: `rotate(${angle}deg)`,
              transformOrigin: "top center",
              opacity: intensity * fadeIn,
            }}
          />
        );
      })}
    </AbsoluteFill>
  );
};

/** Falling hex / monospace “telemetry” bits — tech explainer flavor. */
const DataBits: React.FC<{
  count: number;
  color: string;
  intensity: number;
}> = ({ count, color, intensity }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const glyphs = ["0x2D", "sk-", "200", "OK", "JWT", "RPM", "→", "×"];

  return (
    <AbsoluteFill style={{ pointerEvents: "none", overflow: "hidden" }}>
      {Array.from({ length: count }, (_, i) => {
        const x = seededRandom(i * 5 + 1) * 95;
        const speed = 18 + seededRandom(i * 9 + 2) * 40;
        const delay = seededRandom(i * 11 + 3) * 40;
        const y = ((frame - delay) * (speed / fps) + seededRandom(i * 3) * 100) % 120 - 10;
        const glyph = glyphs[i % glyphs.length];
        const alpha =
          interpolate(y, [-10, 10, 90, 110], [0, 1, 1, 0], {
            extrapolateLeft: "clamp",
            extrapolateRight: "clamp",
          }) * intensity;

        return (
          <div
            key={i}
            style={{
              position: "absolute",
              left: `${x}%`,
              top: `${y}%`,
              fontFamily: '"JetBrains Mono", ui-monospace, monospace',
              fontSize: 12 + seededRandom(i * 17) * 10,
              color,
              opacity: alpha * 0.55,
              letterSpacing: 1,
              fontWeight: 600,
            }}
          >
            {glyph}
          </div>
        );
      })}
    </AbsoluteFill>
  );
};

export const ParticleOverlay: React.FC<Props> = ({
  type,
  count = 22,
  color = "#2DD4BF",
  intensity = 0.55,
}) => {
  switch (type) {
    case "fireflies":
      return <Fireflies count={count} color={color} intensity={intensity} />;
    case "sparkles":
      return <Sparkles count={count} color={color} intensity={intensity} />;
    case "mist":
      return <Mist count={count} color={color} intensity={intensity} />;
    case "light-rays":
      return <LightRays count={count} color={color} intensity={intensity} />;
    case "data-bits":
      return <DataBits count={count} color={color} intensity={intensity} />;
    default:
      return null;
  }
};
