import React from "react";
import { Composition, Folder, Still } from "remotion";
import { PromoEn, PromoZh, PROMO_EN_FRAMES, PROMO_ZH_FRAMES } from "./Promo";
import { HeroStill, OgStill, FeaturesStill } from "./Stills";
import { FPS, HEIGHT, WIDTH } from "./theme";

export const RemotionRoot: React.FC = () => (
  <>
    <Composition id="PromoEn" component={PromoEn} durationInFrames={PROMO_EN_FRAMES} fps={FPS} width={WIDTH} height={HEIGHT} />
    <Composition id="PromoZh" component={PromoZh} durationInFrames={PROMO_ZH_FRAMES} fps={FPS} width={WIDTH} height={HEIGHT} />
    <Folder name="Stills">
      <Still id="HeroEn" component={() => <HeroStill locale="en" />} width={WIDTH} height={HEIGHT} />
      <Still id="HeroZh" component={() => <HeroStill locale="zh" />} width={WIDTH} height={HEIGHT} />
      <Still id="OgEn" component={() => <OgStill locale="en" />} width={1200} height={630} />
      <Still id="OgZh" component={() => <OgStill locale="zh" />} width={1200} height={630} />
      <Still id="FeaturesEn" component={() => <FeaturesStill locale="en" />} width={WIDTH} height={HEIGHT} />
      <Still id="FeaturesZh" component={() => <FeaturesStill locale="zh" />} width={WIDTH} height={HEIGHT} />
    </Folder>
  </>
);
