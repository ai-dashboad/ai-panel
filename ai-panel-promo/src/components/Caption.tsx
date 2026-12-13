import React from "react";
import { interpolate, useCurrentFrame } from "remotion";
import { colors, fonts } from "../theme";

/** Bottom subtitle: the spoken sentence, readable with the sound off (and in the README GIF). */
export const Caption: React.FC<{ text: string; zh: boolean }> = ({ text, zh }) => {
  const frame = useCurrentFrame();
  const o = interpolate(frame, [6, 18], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <div
      style={{
        position: "absolute",
        left: 0,
        right: 0,
        bottom: 54,
        display: "flex",
        justifyContent: "center",
        opacity: o,
        fontFamily: fonts.sans,
      }}
    >
      <div
        style={{
          maxWidth: 1560,
          padding: "14px 34px",
          borderRadius: 16,
          background: "rgba(8,8,16,0.72)",
          border: `1px solid ${colors.panelBorder}`,
          backdropFilter: "blur(8px)",
          color: colors.text,
          fontSize: zh ? 36 : 34,
          fontWeight: 600,
          letterSpacing: zh ? 1 : -0.2,
          textAlign: "center",
          lineHeight: 1.35,
        }}
      >
        {text}
      </div>
    </div>
  );
};
