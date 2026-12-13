import React from "react";
import { AbsoluteFill, interpolate, useCurrentFrame } from "remotion";
import { BrowserFrame } from "../components/BrowserFrame";
import { Chapter } from "../components/Chapter";
import { Caption } from "../components/Caption";
import { COPY, type Locale } from "../copy";

/** Two console pages overlapping: the pack catalogue (back) and the orders desk (front). */
export const TopupScene: React.FC<{ locale: Locale }> = ({ locale }) => {
  const c = COPY[locale].topup;
  const f = useCurrentFrame();
  const front = interpolate(f, [22, 46], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <AbsoluteFill>
      <div style={{ position: "absolute", left: 96, top: 160 }}>
        <Chapter c={c} zh={locale === "zh"} />
      </div>
      <div style={{ position: "absolute", left: 800, top: 150 }}>
        <BrowserFrame
          src={`shots/${locale}/09-skus.jpg`}
          width={960}
          url="ai.example.com/delivery/skus"
          kb={{ from: 1.0, to: 1.08, fx: 0.4, fy: 0.2 }}
          delay={4}
        />
      </div>
      <div
        style={{
          position: "absolute",
          left: 960,
          top: 410,
          opacity: front,
          transform: `translate(${(1 - front) * 60}px, ${(1 - front) * 30}px)`,
        }}
      >
        <BrowserFrame
          src={`shots/${locale}/10-orders.jpg`}
          width={880}
          url="ai.example.com/delivery/orders"
          kb={{ from: 1.0, to: 1.1, fx: 0.5, fy: 0.25 }}
          delay={24}
        />
      </div>
      <Caption text={c.caption} zh={locale === "zh"} />
    </AbsoluteFill>
  );
};
