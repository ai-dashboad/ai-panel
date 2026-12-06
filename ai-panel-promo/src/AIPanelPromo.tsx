import React from "react";
import { TransitionSeries, linearTiming } from "@remotion/transitions";
import { fade } from "@remotion/transitions/fade";
import { slide } from "@remotion/transitions/slide";
import { useVideoConfig } from "remotion";
import { IntroScene } from "./scenes/IntroScene";
import { ProblemScene } from "./scenes/ProblemScene";
import { GatewayScene } from "./scenes/GatewayScene";
import { ModelsScene } from "./scenes/ModelsScene";
import { PricingScene } from "./scenes/PricingScene";
import { ApiKeyScene } from "./scenes/ApiKeyScene";
import { RequestScene } from "./scenes/RequestScene";
import { UsageScene } from "./scenes/UsageScene";
import { OutroScene } from "./scenes/OutroScene";

const fadeT = () => (
  <TransitionSeries.Transition
    presentation={fade()}
    timing={linearTiming({ durationInFrames: 16 })}
  />
);

const slideT = () => (
  <TransitionSeries.Transition
    presentation={slide({ direction: "from-right" })}
    timing={linearTiming({ durationInFrames: 18 })}
  />
);

export const AIPanelPromo: React.FC = () => {
  const { fps } = useVideoConfig();

  return (
    <TransitionSeries>
      <TransitionSeries.Sequence name="Intro" durationInFrames={120} premountFor={fps}>
        <IntroScene />
      </TransitionSeries.Sequence>
      {fadeT()}
      <TransitionSeries.Sequence name="Problem" durationInFrames={105} premountFor={fps}>
        <ProblemScene />
      </TransitionSeries.Sequence>
      {slideT()}
      <TransitionSeries.Sequence name="Gateway" durationInFrames={120} premountFor={fps}>
        <GatewayScene />
      </TransitionSeries.Sequence>
      {fadeT()}
      <TransitionSeries.Sequence name="Models" durationInFrames={140} premountFor={fps}>
        <ModelsScene />
      </TransitionSeries.Sequence>
      {slideT()}
      <TransitionSeries.Sequence name="Pricing" durationInFrames={120} premountFor={fps}>
        <PricingScene />
      </TransitionSeries.Sequence>
      {fadeT()}
      <TransitionSeries.Sequence name="ApiKey" durationInFrames={110} premountFor={fps}>
        <ApiKeyScene />
      </TransitionSeries.Sequence>
      {slideT()}
      <TransitionSeries.Sequence name="Request" durationInFrames={130} premountFor={fps}>
        <RequestScene />
      </TransitionSeries.Sequence>
      {fadeT()}
      <TransitionSeries.Sequence name="Usage" durationInFrames={110} premountFor={fps}>
        <UsageScene />
      </TransitionSeries.Sequence>
      {fadeT()}
      <TransitionSeries.Sequence name="Outro" durationInFrames={120} premountFor={fps}>
        <OutroScene />
      </TransitionSeries.Sequence>
    </TransitionSeries>
  );
};

/** Sum of sequences minus overlapping transitions */
export const PROMO_DURATION_IN_FRAMES =
  120 +
  105 +
  120 +
  140 +
  120 +
  110 +
  130 +
  110 +
  120 -
  (16 + 18 + 16 + 18 + 16 + 18 + 16 + 16);
