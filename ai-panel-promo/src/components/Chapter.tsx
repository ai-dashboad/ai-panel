import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { colors, fonts, gradient } from "../theme";
import type { ChapterCopy } from "../copy";

const useIn = (delay: number) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const local = Math.max(0, frame - delay);
  const t = spring({ frame: local, fps, config: { damping: 200 } });
  return { o: interpolate(local, [0, 10], [0, 1], { extrapolateRight: "clamp" }), y: (1 - t) * 26 };
};

/** Left column of a chapter scene: big number, label, title, staggered bullets. */
export const Chapter: React.FC<{ c: ChapterCopy; zh: boolean; width?: number }> = ({ c, zh, width = 640 }) => {
  const num = useIn(0);
  const label = useIn(5);
  const title = useIn(9);
  return (
    <div style={{ width, fontFamily: fonts.sans }}>
      <div
        style={{
          opacity: num.o,
          transform: `translateY(${num.y}px)`,
          fontSize: 150,
          fontWeight: 800,
          lineHeight: 1,
          letterSpacing: -6,
          backgroundImage: gradient,
          WebkitBackgroundClip: "text",
          color: "transparent",
        }}
      >
        {c.n}
      </div>
      <div
        style={{
          opacity: label.o,
          transform: `translateY(${label.y}px)`,
          marginTop: 10,
          color: colors.muted,
          fontFamily: fonts.mono,
          fontSize: 22,
          letterSpacing: 5,
          textTransform: "uppercase",
        }}
      >
        {c.label}
      </div>
      <div
        style={{
          opacity: title.o,
          transform: `translateY(${title.y}px)`,
          marginTop: 22,
          color: colors.text,
          fontSize: zh ? 78 : 76,
          fontWeight: 800,
          lineHeight: 1.08,
          letterSpacing: zh ? 0 : -2,
          whiteSpace: "pre-line",
        }}
      >
        {c.title}
      </div>
      <div style={{ marginTop: 40, display: "flex", flexDirection: "column", gap: 18 }}>
        {c.bullets.map((b, i) => (
          <Bullet key={b} text={b} delay={22 + i * 11} />
        ))}
      </div>
    </div>
  );
};

const Bullet: React.FC<{ text: string; delay: number }> = ({ text, delay }) => {
  const { o, y } = useIn(delay);
  return (
    <div
      style={{
        opacity: o,
        transform: `translateY(${y}px)`,
        display: "flex",
        alignItems: "center",
        gap: 16,
        color: "#dbe2f0",
        fontSize: 29,
        fontWeight: 500,
      }}
    >
      <span
        style={{
          flex: "none",
          width: 12,
          height: 12,
          borderRadius: 4,
          backgroundImage: gradient,
          boxShadow: "0 0 18px rgba(168,85,247,0.7)",
        }}
      />
      {text}
    </div>
  );
};
