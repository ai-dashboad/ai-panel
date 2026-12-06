import React from "react";
import { AbsoluteFill, Audio, Sequence, staticFile } from "remotion";
import beatsData from "./data/beats.json";
import { BeatShell } from "./components/BeatShell";
import type { ParticleType } from "./components/ParticleOverlay";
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
  hook: "多厂商模型 → 一套可运营的内部网关（BYOK）",
  pain: "密钥散落 · 价格不透明 · 难分摊",
  unify: "OpenAI 兼容网关 · 一把 Panel 员工密钥",
  catalog: "真实模型运营台：目录 · 分组 · 卖价 · 健康度",
  pricing: "成本 × 分组倍率 × 用户 billing rate",
  providers: "上游通道与密钥池 —— BYOK 自备",
  keys: "签发可控 API Key · Claude / Cursor 一键配置",
  route: "鉴权 → 路由 → 降级 → 计费",
  usage: "谁在用、用了什么、花了多少",
  close: "从第一个 Provider 和模型分组开始",
};

const PARTICLES: Record<string, ParticleType> = {
  hook: "light-rays",
  pain: "mist",
  unify: "fireflies",
  catalog: "sparkles",
  pricing: "data-bits",
  providers: "data-bits",
  keys: "sparkles",
  route: "fireflies",
  usage: "sparkles",
  close: "light-rays",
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
  const caption = CAPTIONS[beat.id];
  const particles = PARTICLES[beat.id] ?? "sparkles";

  if (beat.visual === "footage" && beat.footage) {
    return (
      <BeatShell beat={beat} caption={caption} particles={particles}>
        {/* footage is the stage; callouts live in BeatShell */}
      </BeatShell>
    );
  }

  return (
    <BeatShell beat={{ ...beat, footage: null }} caption={caption} particles={particles}>
      <GraphicForBeat id={beat.id} />
    </BeatShell>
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

      {/* Narration clock — HyperFrames Kokoro TTS */}
      <Audio src={staticFile(beatsData.audioFile)} volume={1} />
      {/* Soft bed under VO */}
      <Audio src={staticFile("audio/bgm.mp3")} volume={0.14} loop />
    </AbsoluteFill>
  );
};

export const RESALE_DURATION_IN_FRAMES = beatsData.totalFrames;
