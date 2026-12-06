import React from "react";
import { AbsoluteFill, Audio, Sequence, staticFile } from "remotion";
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
import { ParticleOverlay } from "./components/ParticleOverlay";
import { Scanlines, TransitionFlash } from "./components/FxLayers";

const WithFx: React.FC<{
  children: React.ReactNode;
  particles?: "fireflies" | "sparkles" | "mist" | "light-rays" | "data-bits";
}> = ({ children, particles = "sparkles" }) => (
  <AbsoluteFill>
    {children}
    <ParticleOverlay type={particles} color="#2DD4BF" intensity={0.45} count={16} />
    <Scanlines opacity={0.05} />
    <TransitionFlash frames={8} />
  </AbsoluteFill>
);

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
    <AbsoluteFill>
      <TransitionSeries>
        <TransitionSeries.Sequence name="Intro" durationInFrames={120} premountFor={fps}>
          <WithFx particles="light-rays">
            <IntroScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Problem" durationInFrames={105} premountFor={fps}>
          <WithFx particles="mist">
            <ProblemScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {slideT()}
        <TransitionSeries.Sequence name="Gateway" durationInFrames={120} premountFor={fps}>
          <WithFx particles="fireflies">
            <GatewayScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Models" durationInFrames={140} premountFor={fps}>
          <WithFx particles="sparkles">
            <ModelsScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {slideT()}
        <TransitionSeries.Sequence name="Pricing" durationInFrames={120} premountFor={fps}>
          <WithFx particles="data-bits">
            <PricingScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="ApiKey" durationInFrames={110} premountFor={fps}>
          <WithFx particles="sparkles">
            <ApiKeyScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {slideT()}
        <TransitionSeries.Sequence name="Request" durationInFrames={130} premountFor={fps}>
          <WithFx particles="fireflies">
            <RequestScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Usage" durationInFrames={110} premountFor={fps}>
          <WithFx particles="sparkles">
            <UsageScene />
          </WithFx>
        </TransitionSeries.Sequence>
        {fadeT()}
        <TransitionSeries.Sequence name="Outro" durationInFrames={120} premountFor={fps}>
          <WithFx particles="light-rays">
            <OutroScene />
          </WithFx>
        </TransitionSeries.Sequence>
      </TransitionSeries>

      {/* Short promo bed — full VO lives on ResaleExplainer */}
      <Audio src={staticFile("audio/bgm.mp3")} volume={0.22} loop />
      <Sequence from={0} durationInFrames={30}>
        <Audio src={staticFile("audio/sfx-whoosh.wav")} volume={0.4} />
      </Sequence>
    </AbsoluteFill>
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
