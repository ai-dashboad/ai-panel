import React from "react";
import { Composition, Folder, Still } from "remotion";
import { AIPanelPromo, PROMO_DURATION_IN_FRAMES } from "./AIPanelPromo";
import {
  ResaleExplainer,
  ResaleExplainerZh,
  RESALE_DURATION_IN_FRAMES,
  RESALE_ZH_DURATION_IN_FRAMES,
} from "./ResaleExplainer";
import { IntroScene } from "./scenes/IntroScene";
import { ProblemScene } from "./scenes/ProblemScene";
import { GatewayScene } from "./scenes/GatewayScene";
import { ModelsScene } from "./scenes/ModelsScene";
import { PricingScene } from "./scenes/PricingScene";
import { ApiKeyScene } from "./scenes/ApiKeyScene";
import { RequestScene } from "./scenes/RequestScene";
import { UsageScene } from "./scenes/UsageScene";
import { OutroScene } from "./scenes/OutroScene";
import { HeroStill } from "./stills/HeroStill";
import { OgStill } from "./stills/OgStill";
import { FeatureStill } from "./stills/FeatureStill";

const WIDTH = 1920;
const HEIGHT = 1080;
const FPS = 30;

export const RemotionRoot: React.FC = () => {
  return (
    <>
      <Folder name="Stills">
        <Still id="HeroStill" component={HeroStill} width={WIDTH} height={HEIGHT} />
        <Still id="FeatureStill" component={FeatureStill} width={WIDTH} height={HEIGHT} />
        <Still id="OgStill" component={OgStill} width={1200} height={630} />
      </Folder>

      <Composition
        id="ResaleExplainer"
        component={ResaleExplainer}
        durationInFrames={RESALE_DURATION_IN_FRAMES}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
      />
      <Composition
        id="ResaleExplainerZh"
        component={ResaleExplainerZh}
        durationInFrames={RESALE_ZH_DURATION_IN_FRAMES}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
      />

      <Folder name="Scenes">
        <Composition
          id="Intro"
          component={IntroScene}
          durationInFrames={120}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="Problem"
          component={ProblemScene}
          durationInFrames={105}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="Gateway"
          component={GatewayScene}
          durationInFrames={120}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="Models"
          component={ModelsScene}
          durationInFrames={140}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="Pricing"
          component={PricingScene}
          durationInFrames={120}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="ApiKey"
          component={ApiKeyScene}
          durationInFrames={110}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="Request"
          component={RequestScene}
          durationInFrames={130}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="Usage"
          component={UsageScene}
          durationInFrames={110}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
        <Composition
          id="Outro"
          component={OutroScene}
          durationInFrames={120}
          fps={FPS}
          width={WIDTH}
          height={HEIGHT}
        />
      </Folder>

      <Composition
        id="AIPanelPromo"
        component={AIPanelPromo}
        durationInFrames={PROMO_DURATION_IN_FRAMES}
        fps={FPS}
        width={WIDTH}
        height={HEIGHT}
      />
    </>
  );
};
