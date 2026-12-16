#!/usr/bin/env python3
"""Build AI Panel's slim upstream capability table (caps.json).

Keeps max_input / max_output (+ provider/mode) for gateway max_tokens fitting.
Not a sellable catalog.

Usage:
  python3 sync_caps.py [--tag v1.113.5] [--out caps.json]
  bash scripts/sync-model-caps.sh
"""

from __future__ import annotations

import argparse
import json
import ssl
import sys
import urllib.request
from pathlib import Path

DEFAULT_TAG = "v1.113.5"
MODES = {"chat", "completion", "responses"}
RAW_URL = (
    "https://raw.githubusercontent.com/BerriAI/litellm/{tag}/"
    "model_prices_and_context_window.json"
)


def fetch(tag: str) -> dict:
    url = RAW_URL.format(tag=tag)
    ctx = ssl.create_default_context()
    with urllib.request.urlopen(url, context=ctx, timeout=120) as resp:
        return json.load(resp)


def slim(raw: dict) -> dict[str, dict]:
    out: dict[str, dict] = {}
    for key, meta in raw.items():
        if key.startswith("sample_") or not isinstance(meta, dict):
            continue
        mode = meta.get("mode") or ""
        if mode and mode not in MODES:
            continue
        max_out = meta.get("max_output_tokens") or meta.get("max_tokens")
        max_in = meta.get("max_input_tokens") or meta.get("max_tokens")
        if not max_out and not max_in:
            continue
        try:
            max_out_i = int(max_out) if max_out else 0
            max_in_i = int(max_in) if max_in else 0
        except (TypeError, ValueError):
            continue
        if max_out_i <= 0 and max_in_i <= 0:
            continue
        entry: dict = {}
        if max_out_i > 0:
            entry["max_output_tokens"] = max_out_i
        if max_in_i > 0:
            entry["max_input_tokens"] = max_in_i
        if mode:
            entry["mode"] = mode
        provider = meta.get("provider") or meta.get("litellm_provider")
        if isinstance(provider, str) and provider.strip():
            entry["provider"] = provider.strip().lower()
        out[key] = entry
    return dict(sorted(out.items()))


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--tag", default=DEFAULT_TAG, help="upstream dataset git tag / commit")
    ap.add_argument(
        "--out",
        type=Path,
        default=Path(__file__).with_name("caps.json"),
        help="output path",
    )
    ap.add_argument(
        "--from-file",
        type=Path,
        default=None,
        help="use a local JSON instead of downloading",
    )
    args = ap.parse_args()

    if args.from_file:
        raw = json.loads(args.from_file.read_text())
        source = f"file:{args.from_file}"
        ref = args.tag
    else:
        print(f"fetching upstream caps dataset {args.tag} …", file=sys.stderr)
        raw = fetch(args.tag)
        source = RAW_URL.format(tag=args.tag)
        ref = args.tag

    _ = source  # download provenance lives in RAW_URL; not copied into product meta labels
    caps = slim(raw)
    doc = {
        "_meta": {
            "source": "MIT-licensed model prices and context window dataset",
            "license": "MIT",
            "source_ref": ref,
            "modes": sorted(MODES),
            "count": len(caps),
            "note": "Slimmed for AI Panel upstream max_tokens clamping; not a sellable catalog.",
        },
        "models": caps,
    }
    args.out.write_text(json.dumps(doc, indent=1, ensure_ascii=False) + "\n")
    print(f"wrote {args.out} ({len(caps)} models, ref={doc['_meta']['source_ref']})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
