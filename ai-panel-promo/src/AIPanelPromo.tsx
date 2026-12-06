import React from "react";
import { AbsoluteFill, useVideoConfig } from "remotion";
import { TransitionSeries, linearTiming } from "@remotion/transitions";
import { fade } from "@remotion/transitions/fade";
import { slide } from "@remotion/transitions/slide";
import { IntroScene } from "./scenes/IntroScene";
import { ProblemScene } from "./scenes/ProblemScene";
import { GatewayScene } from "./scenes/GatewayScene";
import { ModelsScene } from "./scenes/ModelsScene";
import { PricingScene } from "./scenes/PricingScene";
import { ApiKeyScene } from "./scenes/ApiKeyScene";
import { RequestScene } from "./scenes/RequestScene";
import { UsageScene } from "./scenes/UsageScene";
import { OutroScene } from "./scenes/OutroScene";
import { Grain, TransitionFlash } from "./components/FxLayers";

const WithFx: React.FC<{ children: React.ReactNode }> = ({ children }) => (
  <AbsoluteFill>
    {children}
    <Grain />
    <TransitionFlash />
  </AbsoluteFill>
);

const fadeT = () => (
  <TransitionSeries.Transition
    presentation={fade()}
    timing={linearTiming({ durationInFrames: 14 })}
  />
);

const slideT = () => (
  <TransitionSeries.Transition
    presentation={slide({ direction: "from-right" })}
    timing={linearTiming({ durationInFrames: 16 })}
  />
);

export const AIPanelPromo: React.FC = () => {
  const { fps } = useVideoConfig();

  return (
    <AbsoluteFill>
      <TransitionSeries>
        <TransitionSeries.Sequence name="Intro" durationInFrames={120} premountFor={fps}>
          <WithFx>
            <IntroScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Problem" durationInFrames={105} premountFor={fps}>
          <WithFx>
            <ProblemScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {slideT()}
        <TransitionSeries.Sequence name="Gateway" durationInFrames={120} premountFor={fps}>
          <WithFx>
            <GatewayScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Models" durationInFrames={140} premountFor={fps}>
          <WithFx>
            <ModelsScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {slideT()}
        <TransitionSeries.Sequence name="Pricing" durationInFrames={120} premountFor={fps}>
          <WithFx>
            <PricingScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="ApiKey" durationInFrames={110} premountFor={fps}>
          <WithFx>
            <ApiKeyScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {slideT()}
        <TransitionSeries.Sequence name="Request" durationInFrames={130} premountFor={fps}>
          <WithFx>
            <RequestScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Usage" durationInFrames={110} premountFor={fps}>
          <WithFx>
            <UsageScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Outro" durationInFrames={120} premountFor={fps}>
          <WithFx>
            <OutroScene />
          </WithFx>
        </TransitionSeries.Sequence>
      </TransitionSeries>
    </AbsoluteFill>
  );
};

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
  (14 + 16 + 14 + 16 + 14 + 16 + 14 + 14);
