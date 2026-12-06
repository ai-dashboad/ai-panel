import React from "react";
import { AbsoluteFill, Audio, Sequence, staticFile } from "remotion";
import beatsData from "./data/beats.json";
import { BeatShell } from "./components/BeatShell";
import { Grain, TransitionFlash } from "./components/FxLayers";
import { IntroScene } from "./scenes/IntroScene";
import { ProblemScene } from "./scenes/ProblemScene";
import { GatewayScene } from "./scenes/GatewayScene";
import { ModelsScene } from "./scenes/ModelsScene";
import { PricingScene } from "./scenes/PricingScene";
import { ApiKeyScene } from "./scenes/ApiKeyScene";
import { RequestScene } from "./scenes/RequestScene";
import { UsageScene } from "./scenes/UsageScene";
import { OutroScene } from "./scenes/OutroScene";
import { colors } from "./theme";

type Beat = (typeof beatsData.beats)[number];

const CAPTIONS: Record<string, string> = {
  hook: "一把密钥，管住所有模型",
  pain: "多控制台 · 多账单 · 难分摊",
  unify: "一个入口 · Panel Key · 上游 BYOK",
  catalog: "真实运营台：目录 · 分组 · 卖价",
  pricing: "成本 × 分组 × 用户倍率",
  providers: "Providers 粘贴上游 Key",
  keys: "签发 Key · Claude / Cursor 一键配置",
  route: "鉴权 → 路由 → 降级 → 计费",
  usage: "谁在用 · 花了多少",
  close: "打开控制台，从第一个 Provider 开始",
};

function GraphicForBeat({ id }: { id: string }) {
  switch (id) {
    case "hook":
      return <IntroScene />;
    case "pain":
      return <ProblemScene />;
    case "unify":
      return <GatewayScene />;
    case "catalog":
      return <ModelsScene />;
    case "pricing":
      return <PricingScene />;
    case "providers":
      return <GatewayScene />;
    case "keys":
      return <ApiKeyScene />;
    case "route":
      return <RequestScene />;
    case "usage":
      return <UsageScene />;
    case "close":
      return <OutroScene />;
    default:
      return (
        <AbsoluteFill
          style={{
            backgroundColor: colors.bg,
            justifyContent: "center",
            alignItems: "center",
            color: colors.text,
            fontSize: 48,
            fontWeight: 700,
          }}
        >
          {CAPTIONS[id] || id}
        </AbsoluteFill>
      );
  }
}

function BeatVisual({ beat }: { beat: Beat }) {
  // Footage: caption over real UI. Graphics: scene owns the typography.
  if (beat.visual === "footage" && beat.footage) {
    return <BeatShell beat={beat} caption={CAPTIONS[beat.id]} />;
  }

  return (
    <AbsoluteFill>
      <GraphicForBeat id={beat.id} />
      <Grain />
      <TransitionFlash />
    </AbsoluteFill>
  );
}

export const ResaleExplainer: React.FC = () => {
  let cursor = 0;

  return (
    <AbsoluteFill style={{ backgroundColor: colors.bg }}>
      {beatsData.beats.map((beat) => {
        const from = cursor;
        cursor += beat.durationInFrames;
        return (
          <Sequence
            key={beat.id}
            from={from}
            durationInFrames={beat.durationInFrames}
            name={beat.title}
          >
            <BeatVisual beat={beat} />
          </Sequence>
        );
      })}

      <Audio src={staticFile(beatsData.audioFile)} volume={1} />
      <Audio src={staticFile("audio/bgm.mp3")} volume={0.05} loop />
    </AbsoluteFill>
  );
};

export const RESALE_DURATION_IN_FRAMES = beatsData.totalFrames;
