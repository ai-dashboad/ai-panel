import React from "react";
import { interpolate, useCurrentFrame } from "remotion";
import { ShotScene } from "./ShotScene";
import { COPY, type Locale } from "../copy";
import { colors, fonts, gradient } from "../theme";

const COST = 0.003;
const GROUP = 1.2;
const RATE = 1.5;

const Row: React.FC<{ label: string; value: string; delay: number; hot?: boolean }> = ({ label, value, delay, hot }) => {
  const f = useCurrentFrame();
  const o = interpolate(f - delay, [0, 12], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <div
      style={{
        display: "flex",
        justifyContent: "space-between",
        alignItems: "baseline",
        gap: 40,
        opacity: o,
        transform: `translateX(${(1 - o) * 20}px)`,
        padding: "6px 0",
      }}
    >
      <span style={{ color: colors.muted, fontSize: 24 }}>{label}</span>
      <span
        style={{
          fontFamily: fonts.mono,
          fontSize: hot ? 46 : 30,
          fontWeight: 700,
          ...(hot ? { backgroundImage: gradient, WebkitBackgroundClip: "text", color: "transparent" } : { color: colors.text }),
        }}
      >
        {value}
      </span>
    </div>
  );
};

/** Users & Quota screenshot plus the pricing formula as a floating card. */
export const PriceScene: React.FC<{ locale: Locale }> = ({ locale }) => {
  const c = COPY[locale];
  const f = useCurrentFrame();
  const sell = COST * GROUP * RATE;
  const card = interpolate(f, [20, 38], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const count = interpolate(f, [70, 100], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <ShotScene
      c={c.price}
      locale={locale}
      shot="05-users.jpg"
      kb={{ from: 1.0, to: 1.12, fx: 0.7, fy: 0.3 }}
      url="ai.example.com/admin/users"
      overlay={
        <div
          style={{
            position: "absolute",
            left: 960,
            top: 580,
            width: 700,
            padding: "26px 34px",
            borderRadius: 24,
            background: "rgba(10,10,20,0.92)",
            border: "1px solid rgba(168,85,247,0.5)",
            boxShadow: "0 30px 90px rgba(0,0,0,0.7), 0 0 100px rgba(168,85,247,0.25)",
            fontFamily: fonts.sans,
            opacity: card,
            transform: `translateY(${(1 - card) * 40}px)`,
          }}
        >
          <Row label={c.labels.cost} value={`$${COST.toFixed(4)}`} delay={26} />
          <Row label={c.labels.group} value={`× ${GROUP.toFixed(2)}`} delay={38} />
          <Row label={c.labels.rate} value={`× ${RATE.toFixed(2)}`} delay={50} />
          <div style={{ height: 1, background: colors.panelBorder, margin: "12px 0" }} />
          <Row label={c.labels.sell} value={`$${(sell * count + COST * (1 - count)).toFixed(4)}`} delay={62} hot />
          <div style={{ textAlign: "right", color: colors.ok, fontFamily: fonts.mono, fontSize: 24, opacity: count }}>
            +{Math.round(((sell - COST) / COST) * 100 * count)}% {c.labels.margin}
          </div>
        </div>
      }
    />
  );
};
