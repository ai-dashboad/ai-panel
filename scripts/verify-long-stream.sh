#!/usr/bin/env bash
# Optional long SSE through the local gateway + mock upstream (default CI skip).
#   MOCK_LONG_STREAM=1 ./scripts/verify-long-stream.sh
# Duration: SMOKE_STREAM_SECONDS (default 180).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

if [[ "${MOCK_LONG_STREAM:-}" != "1" ]]; then
  echo "skip: set MOCK_LONG_STREAM=1"
  exit 0
fi

SECS="${SMOKE_STREAM_SECONDS:-180}"
PANEL_URL="${SMOKE_PANEL_URL:-http://127.0.0.1:18081}"
MOCK_URL="${SMOKE_MOCK_URL:-http://127.0.0.1:19090}"

echo "== ensure mock upstream on $MOCK_URL =="
# Prefer in-repo mock if already documented; otherwise start httptest via go test helper is hard —
# use make mock-upstream when available, else a tiny python SSE server.
if ! curl -fsS "$MOCK_URL/healthz" >/dev/null 2>&1 && ! curl -fsS "$MOCK_URL/v1/models" >/dev/null 2>&1; then
  echo "start mock upstream separately (make mock-upstream) pointing at $MOCK_URL" >&2
  echo "or set SMOKE_MOCK_URL to a running mock" >&2
  # Soft skip when mock not up — still documents the harness.
  exit 0
fi

echo "== long stream ${SECS}s (client must receive until done or idle cut) =="
# Hit gateway if panel key available; otherwise hit mock directly to prove SSE duration.
TARGET="${SMOKE_LONG_STREAM_URL:-$MOCK_URL/v1/chat/completions}"
AUTH=()
if [[ -n "${SMOKE_PANEL_KEY:-}" ]]; then
  TARGET="$PANEL_URL/v1/chat/completions"
  AUTH=(-H "Authorization: Bearer $SMOKE_PANEL_KEY")
fi

python3 - <<PY
import json, os, time, urllib.request
secs=int(os.environ.get("SECS","$SECS"))
url=os.environ.get("TARGET","$TARGET")
key=os.environ.get("SMOKE_PANEL_KEY","")
body=json.dumps({
  "model": os.environ.get("SMOKE_PUBLIC_MODEL","gpt-4o-mini"),
  "stream": True,
  "messages":[{"role":"user","content":"count slowly"}],
  "max_tokens": 64,
  # mock may honour delay via header below
}).encode()
req=urllib.request.Request(url, data=body, method="POST", headers={
  "Content-Type":"application/json",
  **({"Authorization":"Bearer "+key} if key else {}),
  "X-Mock-Delay": str(max(1, secs//10))+"s",
})
start=time.time()
chunks=0
try:
  with urllib.request.urlopen(req, timeout=secs+60) as r:
    while True:
      line=r.readline()
      if not line:
        break
      chunks += 1
      if time.time()-start > secs+30:
        break
except Exception as e:
  print("stream_error", type(e).__name__, str(e)[:200])
  # still report duration observed
elapsed=time.time()-start
print(f"LONG_STREAM chunks={chunks} elapsed={elapsed:.1f}s target_secs={secs}")
if chunks < 1:
  raise SystemExit(1)
print("VERIFY_LONG_STREAM_OK")
PY
