import React from "react";
import { AbsoluteFill } from "remotion";
import { BrowserFrame, type KenBurns } from "../components/BrowserFrame";
import { Chapter } from "../components/Chapter";
import { Caption } from "../components/Caption";
import type { ChapterCopy, Locale } from "../copy";

/** Chapter text on the left, a real console screenshot on the right, optional floating overlay. */
export const ShotScene: React.FC<{
  c: ChapterCopy;
  locale: Locale;
  shot: string;
  kb?: KenBurns;
  url?: string;
  overlay?: React.ReactNode;
}> = ({ c, locale, shot, kb, url, overlay }) => (
  <AbsoluteFill>
    <div style={{ position: "absolute", left: 96, top: 160 }}>
      <Chapter c={c} zh={locale === "zh"} />
    </div>
    <div style={{ position: "absolute", left: 740, top: 160 }}>
      <BrowserFrame src={`shots/${locale}/${shot}`} width={1100} kb={kb} url={url} delay={4} />
    </div>
    {overlay}
    <Caption text={c.caption} zh={locale === "zh"} />
  </AbsoluteFill>
);
