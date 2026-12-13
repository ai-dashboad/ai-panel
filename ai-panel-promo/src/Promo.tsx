import React from "react";
import { AbsoluteFill, Audio, Sequence, interpolate, staticFile, useCurrentFrame } from "remotion";
import beatsEn from "./data/beats.en.json";
import beatsZh from "./data/beats.zh.json";
import { Bg } from "./components/Bg";
import { TopBar } from "./components/Brand";
import { COPY, type Locale } from "./copy";
import { gradient } from "./theme";
import { HookScene } from "./scenes/HookScene";
import { RelayScene } from "./scenes/RelayScene";
import { ShotScene } from "./scenes/ShotScene";
import { PriceScene } from "./scenes/PriceScene";
import { TopupScene } from "./scenes/TopupScene";
import { InstallScene } from "./scenes/InstallScene";
import { OutroScene } from "./scenes/OutroScene";

type BeatsFile = typeof beatsEn;

const OVERLAP = 8; // frames of cross-fade between neighbouring beats

function Scene({ id, locale }: { id: string; locale: Locale }) {
  const c = COPY[locale];
  switch (id) {
    case "hook":
      return <HookScene locale={locale} />;
    case "relay":
      return <RelayScene locale={locale} />;
    case "upstream":
      return <ShotScene c={c.upstream} locale={locale} shot="03-providers.jpg" url="ai.example.com/providers" kb={{ from: 1.0, to: 1.1, fx: 0.4, fy: 0.3 }} />;
    case "price":
      return <PriceScene locale={locale} />;
    case "keys":
      return <ShotScene c={c.keys} locale={locale} shot="04-keys.jpg" url="ai.example.com/api-keys" kb={{ from: 1.0, to: 1.1, fx: 0.5, fy: 0.25 }} />;
    case "topup":
      return <TopupScene locale={locale} />;
    case "usage":
      return <ShotScene c={c.usage} locale={locale} shot="01-dashboard.jpg" url="ai.example.com/dashboard" kb={{ from: 1.0, to: 1.12, fx: 0.55, fy: 0.3 }} />;
    case "install":
      return <InstallScene locale={locale} />;
    case "close":
      return <OutroScene locale={locale} />;
    default:
      return null;
  }
}

const Fade: React.FC<{ duration: number; first: boolean; last: boolean; children: React.ReactNode }> = ({ duration, first, last, children }) => {
  const f = useCurrentFrame();
  const inn = first ? 1 : interpolate(f, [0, OVERLAP], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const out = last ? 1 : interpolate(f, [duration - OVERLAP, duration], [1, 0], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return <AbsoluteFill style={{ opacity: Math.min(inn, out) }}>{children}</AbsoluteFill>;
};

const Progress: React.FC<{ total: number }> = ({ total }) => {
  const f = useCurrentFrame();
  return (
    <div style={{ position: "absolute", left: 0, right: 0, bottom: 0, height: 5, background: "rgba(255,255,255,0.05)" }}>
      <div style={{ width: `${(f / total) * 100}%`, height: "100%", backgroundImage: gradient }} />
    </div>
  );
};

function Promo({ data, locale }: { data: BeatsFile; locale: Locale }) {
  let cursor = 0;
  const n = data.beats.length;
  return (
    <AbsoluteFill>
      <Bg />
      {data.beats.map((beat, i) => {
        const from = cursor;
        cursor += beat.durationInFrames;
        const dur = beat.durationInFrames + (i < n - 1 ? OVERLAP : 0);
        return (
          <Sequence key={beat.id} from={from} durationInFrames={dur} name={beat.title}>
            <Fade duration={dur} first={i === 0} last={i === n - 1}>
              <Scene id={beat.id} locale={locale} />
            </Fade>
          </Sequence>
        );
      })}
      <TopBar right={COPY[locale].labels.license} />
      <Progress total={data.totalFrames} />
      <Audio src={staticFile(data.audioFile)} volume={1} />
      <Audio src={staticFile("audio/bgm.mp3")} volume={0.05} loop />
    </AbsoluteFill>
  );
}

export const PromoEn: React.FC = () => <Promo data={beatsEn} locale="en" />;
export const PromoZh: React.FC = () => <Promo data={beatsZh} locale="zh" />;
export const PROMO_EN_FRAMES = beatsEn.totalFrames;
export const PROMO_ZH_FRAMES = beatsZh.totalFrames;
