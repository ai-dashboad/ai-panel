import React from "react";
import { AbsoluteFill, Audio, Sequence, staticFile } from "remotion";
import beatsZh from "./data/beats.zh.json";
import beatsEn from "./data/beats.en.json";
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

type Locale = "zh" | "en";
type BeatsFile = typeof beatsZh;
type Beat = BeatsFile["beats"][number];

const CAPTIONS: Record<Locale, Record<string, string>> = {
  zh: {
    hook: "一把密钥，管住所有模型",
    pain: "密钥散落 · 账单各算 · 成本算不清",
    unify: "一个入口 · 一把员工密钥",
    catalog: "真实运营台：目录 · 分组 · 卖价",
    pricing: "成本 × 分组 × 用户倍率",
    providers: "上游密钥自备 · 渠道里粘贴",
    keys: "发密钥 · Claude / Cursor 一键配置",
    route: "鉴权 → 路由 → 降级 → 计费",
    usage: "谁在用 · 花了多少",
    close: "自己部署 · 打开控制台就能开始",
  },
  en: {
    hook: "One key for every model",
    pain: "Scattered keys · Fragmented bills",
    unify: "One endpoint · One employee key",
    catalog: "Real console: catalog · groups · price",
    pricing: "Cost × group × user rate",
    providers: "BYOK — paste upstream keys",
    keys: "Issue keys · Claude / Cursor configs",
    route: "Auth → route → fallback → bill",
    usage: "Who used what · how much",
    close: "Self-host · open the console",
  },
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
          {id}
        </AbsoluteFill>
      );
  }
}

function BeatVisual({ beat, locale }: { beat: Beat; locale: Locale }) {
  const caption = CAPTIONS[locale][beat.id];
  if (beat.visual === "footage" && beat.footage) {
    return <BeatShell beat={beat} caption={caption} />;
  }
  return (
    <AbsoluteFill>
      <GraphicForBeat id={beat.id} />
      <Grain />
      <TransitionFlash />
    </AbsoluteFill>
  );
}

function Explainer({ data, locale }: { data: BeatsFile; locale: Locale }) {
  let cursor = 0;
  return (
    <AbsoluteFill style={{ backgroundColor: colors.bg }}>
      {data.beats.map((beat) => {
        const from = cursor;
        cursor += beat.durationInFrames;
        return (
          <Sequence
            key={beat.id}
            from={from}
            durationInFrames={beat.durationInFrames}
            name={beat.title}
          >
            <BeatVisual beat={beat} locale={locale} />
          </Sequence>
        );
      })}
      <Audio src={staticFile(data.audioFile)} volume={1} />
      <Audio src={staticFile("audio/bgm.mp3")} volume={0.05} loop />
    </AbsoluteFill>
  );
}

export const ResaleExplainer: React.FC = () => (
  <Explainer data={beatsEn} locale="en" />
);

export const ResaleExplainerZh: React.FC = () => (
  <Explainer data={beatsZh} locale="zh" />
);

export const RESALE_DURATION_IN_FRAMES = beatsEn.totalFrames;
export const RESALE_ZH_DURATION_IN_FRAMES = beatsZh.totalFrames;
