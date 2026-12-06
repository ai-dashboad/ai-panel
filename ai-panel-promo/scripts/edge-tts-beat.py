#!/usr/bin/env python3
"""Synthesize one beat with Microsoft Edge neural TTS → mp3."""
import asyncio
import sys

import edge_tts


async def main() -> None:
    if len(sys.argv) < 4:
        print(
            "usage: edge-tts-beat.py <text-file> <voice> <out.mp3> [rate]",
            file=sys.stderr,
        )
        sys.exit(2)
    text_path, voice, out_path = sys.argv[1], sys.argv[2], sys.argv[3]
    rate = sys.argv[4] if len(sys.argv) > 4 else "+0%"
    text = open(text_path, encoding="utf-8").read().strip()
    if not text:
        print("empty text", file=sys.stderr)
        sys.exit(1)
    await edge_tts.Communicate(text, voice, rate=rate).save(out_path)


if __name__ == "__main__":
    asyncio.run(main())
