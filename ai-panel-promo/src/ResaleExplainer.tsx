import React from "react";
import { AbsoluteFill, Audio, Sequence, staticFile } from "remotion";
import beatsData from "./data/beats.json";
import { BeatShell } from "./components/BeatShell";
import { IntroScene } from "./scenes/IntroScene";
import { ProblemScene } from "./scenes/ProblemScene";
import { GatewayScene } from "./scenes/GatewayScene";
import { PricingScene } from "./scenes/PricingScene";
import { RequestScene } from "./scenes/RequestScene";
import { OutroScene } from "./scenes/OutroScene";
import { colors, fonts } from "./theme";

type Beat = (typeof beatsData.beats)[number];

const CAPTIONS: Record<string, string> = {
  hook: "多厂商模型 → 一套可转售的内部能力",
  pain: "密钥散落 · 价格不透明 · 难分摊",
  unify: "OpenAI 兼容网关 · 一把员工密钥",
  catalog: "真实模型运营台：目录 · 分组 · 卖价 · 健康度",
  pricing: "成本价 × 分组倍率 = 员工可见转售价",
  providers: "上游通道与密钥池，决定最终线路",
  keys: "给员工/系统签发可控 API Key",
  route: "鉴权 → 路由 → 降级 → 计费",
  usage: "谁在用、用了什么、花了多少",
  close: "从第一个模型分组开始运营",
};

function GraphicForBeat({ id }: { id: string }) {
  switch (id) {
    case "hook":
      return <IntroScene />;
    case "pain":
      return <ProblemScene />;
    case "unify":
      return <GatewayScene />;
    case "pricing":
      // Also used when footage missing — diagram reinforces VO
      return <PricingScene />;
    case "route":
      return <RequestScene />;
    case "close":
      return <OutroScene />;
    default:
      return (
        <AbsoluteFill
          style={{
            backgroundColor: colors.bg,
            fontFamily: fonts.sans,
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

  if (beat.visual === "footage" && beat.footage) {
    return (
      <BeatShell beat={beat} caption={caption}>
        {/* Callout strip stays in BeatShell; footage is the stage */}
      </BeatShell>
    );
  }

  return (
    <AbsoluteFill>
      <GraphicForBeat id={beat.id} />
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
          <Sequence key={beat.id} from={from} durationInFrames={beat.durationInFrames} name={beat.title}>
            <BeatVisual beat={beat} />
          </Sequence>
        );
      })}

      {/* Narration — generate with HyperFrames TTS first */}
      <Audio src={staticFile(beatsData.audioFile)} />
    </AbsoluteFill>
  );
};

export const RESALE_DURATION_IN_FRAMES = beatsData.totalFrames;
