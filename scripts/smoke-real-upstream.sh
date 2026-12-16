#!/usr/bin/env bash
# Real-upstream smoke through the AI Panel gateway.
#
# Required env (never commit secrets):
#   SMOKE_UPSTREAM_API_KEY   upstream vendor key
#   SMOKE_UPSTREAM_BASE_URL  OpenAI-compatible base (e.g. https://integrate.api.nvidia.com/v1)
#   SMOKE_UPSTREAM_MODEL     upstream model id
#
# Optional:
#   SMOKE_PANEL_URL          default http://127.0.0.1:18081
#   SMOKE_ADMIN_USER         default admin
#   SMOKE_ADMIN_PASSWORD     default from AI_PANEL_ADMIN_PASSWORD or SmokeAdmin123!
#   SMOKE_PUBLIC_MODEL       public alias (default smoke-chat)
#   SMOKE_UPSTREAM_PROVIDER  provider code (default nvidia)
#   AI_PANEL_SMOKE_UPSTREAM=1  must be set (CI skip guard)
#
# Usage:
#   set -a; source .env.smoke.local; set +a
#   AI_PANEL_SMOKE_UPSTREAM=1 ./scripts/smoke-real-upstream.sh
set -euo pipefail

if [[ "${AI_PANEL_SMOKE_UPSTREAM:-}" != "1" ]]; then
  echo "skip: set AI_PANEL_SMOKE_UPSTREAM=1 to run real-upstream smoke"
  exit 0
fi

: "${SMOKE_UPSTREAM_API_KEY:?missing SMOKE_UPSTREAM_API_KEY}"
: "${SMOKE_UPSTREAM_BASE_URL:?missing SMOKE_UPSTREAM_BASE_URL}"
: "${SMOKE_UPSTREAM_MODEL:?missing SMOKE_UPSTREAM_MODEL}"

PANEL_URL="${SMOKE_PANEL_URL:-http://127.0.0.1:18081}"
ADMIN_USER="${SMOKE_ADMIN_USER:-admin}"
ADMIN_PASS="${SMOKE_ADMIN_PASSWORD:-${AI_PANEL_ADMIN_PASSWORD:-SmokeAdmin123!}}"
export PUBLIC_MODEL="${SMOKE_PUBLIC_MODEL:-smoke-chat}"
export PROVIDER_CODE="${SMOKE_UPSTREAM_PROVIDER:-nvidia}"
export PROVIDER_NAME="${SMOKE_UPSTREAM_PROVIDER_NAME:-NVIDIA NIM (smoke)}"
export SMOKE_UPSTREAM_BASE_URL SMOKE_UPSTREAM_API_KEY SMOKE_UPSTREAM_MODEL

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

api() {
  local method="$1" path="$2" body="${3:-}" token="${4:-}"
  local args=(-sS -X "$method" "$PANEL_URL$path" -H 'Content-Type: application/json')
  [[ -n "$token" ]] && args+=(-H "Authorization: Bearer $token")
  if [[ -n "$body" ]]; then
    printf '%s' "$body" >"$tmp/body.json"
    args+=(--data @"$tmp/body.json")
  fi
  curl "${args[@]}"
}

echo "== login =="
login="$(api POST /api/v1/auth/login "{\"usernameOrEmail\":\"$ADMIN_USER\",\"password\":\"$ADMIN_PASS\"}")"
token="$(python3 -c 'import json,sys; d=json.load(sys.stdin); print((d.get("data") or {}).get("token") or "")' <<<"$login")"
if [[ -z "$token" ]]; then
  echo "login failed: $login" >&2
  exit 1
fi

echo "== ensure provider $PROVIDER_CODE =="
providers="$(api GET /api/v1/providers '' "$token")"
pid="$(printf '%s' "$providers" | PROVIDER_CODE="$PROVIDER_CODE" python3 -c '
import json,os,sys
d=json.load(sys.stdin)
code=os.environ["PROVIDER_CODE"]
rows=d.get("data") or []
if isinstance(rows, dict):
  rows=rows.get("list") or rows.get("items") or []
for p in rows:
  if p.get("type")==code or p.get("providerCode")==code or p.get("code")==code:
    print(p.get("id") or ""); break
')"
if [[ -z "$pid" ]]; then
  create_body="$(python3 -c 'import json,os; print(json.dumps({"type":os.environ["PROVIDER_CODE"],"name":os.environ.get("PROVIDER_NAME","smoke"),"baseUrl":os.environ["SMOKE_UPSTREAM_BASE_URL"],"apiKey":os.environ["SMOKE_UPSTREAM_API_KEY"],"protocol":"openai","healthProbe":False}))')"
  create="$(api POST /api/v1/providers "$create_body" "$token")"
  pid="$(printf '%s' "$create" | python3 -c 'import json,sys; d=json.load(sys.stdin); print((d.get("data") or {}).get("id") or "")')"
  echo "created provider id=$pid"
  if [[ -z "$pid" ]]; then
    echo "create provider failed: $create" >&2
    exit 1
  fi
else
  echo "provider exists id=$pid — rotating api key / baseUrl"
  upd="$(python3 -c 'import json,os; print(json.dumps({"baseUrl":os.environ["SMOKE_UPSTREAM_BASE_URL"],"apiKey":os.environ["SMOKE_UPSTREAM_API_KEY"],"enabled":True}))')"
  api PUT "/api/v1/providers/$pid" "$upd" "$token" >/dev/null
fi

echo "== catalog model $PUBLIC_MODEL (provider=$PROVIDER_CODE) =="
model_body="$(python3 -c 'import json,os; print(json.dumps({"id":os.environ["PUBLIC_MODEL"],"displayName":"Smoke Chat","provider":os.environ["PROVIDER_CODE"],"providerCode":os.environ["PROVIDER_CODE"],"modelType":"CHAT","inputPrice":0.0001,"outputPrice":0.0001,"contextWindow":128000,"maxOutputTokens":4096,"enabled":True,"description":"real-upstream smoke"}))')"
# Accept either field name the API uses
model_resp="$(api POST /api/v1/models "$model_body" "$token" || true)"
echo "model: $(printf '%s' "$model_resp" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("code"), d.get("message"), (d.get("data") or {}).get("id"))' 2>/dev/null || echo ok)"

echo "== model mapping $PUBLIC_MODEL -> $SMOKE_UPSTREAM_MODEL =="
map_body="$(python3 -c 'import json,os; print(json.dumps({"publicModel":os.environ["PUBLIC_MODEL"],"upstreamModel":os.environ["SMOKE_UPSTREAM_MODEL"],"providerCode":os.environ["PROVIDER_CODE"],"description":"real-upstream smoke"}))')"
map_resp="$(api POST /api/v1/admin/model-mappings "$map_body" "$token" || true)"
echo "mapping: $(printf '%s' "$map_resp" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("code"), d.get("message"), (d.get("data") or {}).get("id"))' 2>/dev/null || echo ok)"

echo "== allocate balance to admin =="
me="$(api GET /api/v1/users/me '' "$token")"
uid="$(printf '%s' "$me" | python3 -c 'import json,sys; d=json.load(sys.stdin); print((d.get("data") or {}).get("id") or (d.get("data") or {}).get("userId") or "")')"
if [[ -z "$uid" ]]; then
  users="$(api GET '/api/v1/admin/users?pageNum=1&pageSize=20' '' "$token")"
  uid="$(printf '%s' "$users" | python3 -c 'import json,sys; d=json.load(sys.stdin); rows=d.get("data") or {}; xs=rows.get("list") or rows.get("items") or (rows if isinstance(rows,list) else []); print(next((u.get("id") for u in xs if u.get("username")=="admin"),""))')"
fi
echo "admin user id=$uid"
api POST /api/v1/admin/quota/allocate "{\"userId\":$uid,\"amount\":50,\"remark\":\"smoke\"}" "$token" >/dev/null || true

echo "== issue panel API key =="
key_resp="$(api POST /api/v1/keys "{\"name\":\"smoke-real-upstream\",\"allowedModels\":[\"$PUBLIC_MODEL\"]}" "$token")"
PANEL_KEY="$(printf '%s' "$key_resp" | python3 -c 'import json,sys; d=json.load(sys.stdin); x=d.get("data") or {}; print(x.get("fullKey") or x.get("key") or x.get("apiKey") or "")')"
if [[ -z "$PANEL_KEY" ]]; then
  echo "issue key failed: $key_resp" >&2
  exit 1
fi
echo "panel key issued (len=${#PANEL_KEY})"

chat() {
  local stream="$1"
  local body
  body="$(python3 -c 'import json,os,sys; print(json.dumps({"model":os.environ["PUBLIC_MODEL"],"messages":[{"role":"user","content":"Reply with exactly: pong"}],"max_tokens":32,"stream": sys.argv[1]=="true"}))' "$stream")"
  curl -sS -X POST "$PANEL_URL/v1/chat/completions" \
    -H "Authorization: Bearer $PANEL_KEY" \
    -H 'Content-Type: application/json' \
    -d "$body"
}

echo "== non-stream chat =="
non="$(chat false)"
printf '%s' "$non" | python3 -c '
import json,sys
raw=sys.stdin.read()
try:
  d=json.loads(raw)
except Exception:
  print("non-json:", raw[:400]); raise SystemExit(1)
if d.get("error") or (isinstance(d.get("code"), int) and d.get("code")!=200 and "choices" not in d):
  print("FAIL non-stream:", raw[:500]); raise SystemExit(1)
choices=d.get("choices") or []
if not choices:
  print("FAIL no choices:", raw[:500]); raise SystemExit(1)
content=(choices[0].get("message") or {}).get("content") or ""
usage=d.get("usage") or {}
print("OK non-stream content_len=%d usage=%s" % (len(content), usage))
if not content.strip():
  raise SystemExit(1)
'

echo "== stream chat =="
stream_out="$(chat true)"
printf '%s' "$stream_out" | python3 -c '
import sys
raw=sys.stdin.read()
if "data:" not in raw and "[DONE]" not in raw:
  print("FAIL stream:", raw[:500]); raise SystemExit(1)
text=[]
for line in raw.splitlines():
  line=line.strip()
  if not line.startswith("data:"): continue
  payload=line[5:].strip()
  if payload=="[DONE]": break
  try:
    import json
    d=json.loads(payload)
  except Exception:
    continue
  for c in d.get("choices") or []:
    delta=(c.get("delta") or {}).get("content")
    if delta: text.append(delta)
joined="".join(text)
print("OK stream chunks_chars=%d has_done=%s" % (len(joined), "[DONE]" in raw))
if "error" in raw.lower() and not joined and "[DONE]" not in raw:
  raise SystemExit(1)
'

echo "SMOKE_REAL_UPSTREAM_OK provider=$PROVIDER_CODE model=$SMOKE_UPSTREAM_MODEL public=$PUBLIC_MODEL"
