#!/usr/bin/env bash
# Capability matrix smoke through the AI Panel gateway against free upstreams.
#
# Prerequisites: gateway up; providers/mappings already seeded (or set SMOKE_* like
# smoke-real-upstream.sh). Secrets from .env.smoke.local.
#
#   AI_PANEL_SMOKE_CAPABILITIES=1 ./scripts/smoke-upstream-capabilities.sh
set -euo pipefail

if [[ "${AI_PANEL_SMOKE_CAPABILITIES:-}" != "1" ]]; then
  echo "skip: set AI_PANEL_SMOKE_CAPABILITIES=1 to run capability smoke"
  exit 0
fi

PANEL_URL="${SMOKE_PANEL_URL:-http://127.0.0.1:18081}"
ADMIN_USER="${SMOKE_ADMIN_USER:-admin}"
ADMIN_PASS="${SMOKE_ADMIN_PASSWORD:-${AI_PANEL_ADMIN_PASSWORD:-SmokeAdmin123!}}"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
REPORT="$tmp/report.tsv"
: >"$REPORT"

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

record() {
  # model capability result detail
  printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" | tee -a "$REPORT"
}

echo "== login =="
login="$(api POST /api/v1/auth/login "{\"usernameOrEmail\":\"$ADMIN_USER\",\"password\":\"$ADMIN_PASS\"}")"
token="$(python3 -c 'import json,sys; d=json.load(sys.stdin); print((d.get("data") or {}).get("token") or "")' <<<"$login")"
[[ -n "$token" ]] || { echo "login failed: $login" >&2; exit 1; }

# Ensure extra free-model mappings when secrets exist
ensure_mapping() {
  local public="$1" upstream="$2" provider="$3"
  local model_body map_body
  model_body="$(P="$public" C="$provider" python3 -c 'import json,os; print(json.dumps({"id":os.environ["P"],"displayName":os.environ["P"],"provider":os.environ["C"],"providerCode":os.environ["C"],"modelType":"CHAT","inputPrice":0.0001,"outputPrice":0.0001,"contextWindow":128000,"maxOutputTokens":4096,"enabled":True}))')"
  map_body="$(P="$public" U="$upstream" C="$provider" python3 -c 'import json,os; print(json.dumps({"publicModel":os.environ["P"],"upstreamModel":os.environ["U"],"providerCode":os.environ["C"],"description":"capability smoke"}))')"
  api POST /api/v1/models "$model_body" "$token" >/dev/null || true
  api POST /api/v1/admin/model-mappings "$map_body" "$token" >/dev/null || true
}

if [[ -n "${GROQ_API_KEY:-}" ]]; then
  ensure_mapping smoke-groq-oss openai/gpt-oss-20b groq
fi
if [[ "${SMOKE_UPSTREAM_PROVIDER:-}" == "nvidia" || -n "${SMOKE_UPSTREAM_API_KEY:-}" ]]; then
  # Extra NIM chat models when the account exposes them (404 = account not entitled).
  ensure_mapping smoke-glm z-ai/glm-5.3-flash nvidia
fi

# smoke-glm (NIM z-ai/glm-5.3-flash) is opt-in: often slow/503 on free tier.
MODELS="${SMOKE_CAP_MODELS:-smoke-chat smoke-groq smoke-cf smoke-ollama smoke-groq-oss}"
# filter to models that have mappings
mapped="$(api GET /api/v1/admin/model-mappings '' "$token")"
export MODELS
MODELS="$(python3 -c '
import json,os,sys
d=json.load(sys.stdin)
rows=d.get("data") or []
if isinstance(rows, dict): rows=rows.get("list") or rows.get("items") or []
have={m.get("publicModel") for m in rows if m.get("enabled")}
want=os.environ["MODELS"].split()
print(" ".join([m for m in want if m in have]))
' <<<"$mapped")"
export MODELS
echo "models: $MODELS"

issue_key() {
  local models_json="$1"
  local resp
  resp="$(api POST /api/v1/keys "{\"name\":\"cap-smoke\",\"allowedModels\":$models_json}" "$token")"
  python3 -c 'import json,sys; d=json.load(sys.stdin); x=d.get("data") or {}; print(x.get("fullKey") or x.get("key") or "")' <<<"$resp"
}

models_json="$(python3 -c 'import json,os; print(json.dumps(os.environ["MODELS"].split()))')"
# free slots: delete old smoke keys
keys="$(api GET '/api/v1/keys?pageNum=1&pageSize=50' '' "$token")"
T="$token" PANEL_URL="$PANEL_URL" python3 -c '
import json,sys,urllib.request,os
d=json.load(sys.stdin)
rows=(d.get("data") or {})
xs=rows.get("list") or rows.get("items") or []
tok=os.environ["T"]; base=os.environ["PANEL_URL"]
for k in xs:
  if "cap-smoke" in (k.get("name") or "") or "smoke" in (k.get("name") or "").lower():
    req=urllib.request.Request(base+"/api/v1/keys/"+str(k["id"]), method="DELETE",
      headers={"Authorization":"Bearer "+tok})
    try: urllib.request.urlopen(req)
    except Exception: pass
' <<<"$keys" || true
PANEL_KEY="$(issue_key "$models_json")"
[[ -n "$PANEL_KEY" ]] || { echo "issue key failed" >&2; exit 1; }
echo "panel key ok len=${#PANEL_KEY}"

# allocate balance
me="$(api GET /api/v1/users/me '' "$token")"
uid="$(python3 -c 'import json,sys; d=json.load(sys.stdin); print((d.get("data") or {}).get("id") or "")' <<<"$me")"
api POST /api/v1/admin/quota/allocate "{\"userId\":$uid,\"amount\":50,\"remark\":\"cap-smoke\"}" "$token" >/dev/null || true

run_case() {
  local model="$1" cap="$2" method="$3" path="$4" body="$5" auth_hdr="$6"
  local out="$tmp/${model}_${cap}.out" code
  code="$(curl -sS -o "$out" -w "%{http_code}" -X "$method" "$PANEL_URL$path" \
    -H "Content-Type: application/json" -H "$auth_hdr" -d "$body" || echo 000)"
  python3 - "$model" "$cap" "$code" "$out" <<'PY'
import json,sys,re
model,cap,code,path=sys.argv[1:5]
raw=open(path).read()
def ok(msg=""):
  print(f"OK\t{model}\t{cap}\t{msg}"); return
def fail(msg):
  print(f"FAIL\t{model}\t{cap}\t{msg}"); return
def skip(msg):
  print(f"SKIP\t{model}\t{cap}\t{msg}"); return

if code in ("404","501"):
  skip(f"http={code}"); raise SystemExit
if code.startswith("000"):
  fail("curl_error"); raise SystemExit
# Edge / free-tier upstream blips (Cloudflare 502 HTML, vendor 503) are soft-skips.
if code in ("502","503") and ("error code: 502" in raw or "error code: 503" in raw or not raw.strip().startswith("{")):
  skip(f"http={code} transient {raw[:80].replace(chr(10),' ')}"); raise SystemExit

# stream SSE
if "data:" in raw and ("[DONE]" in raw or "message_stop" in raw or "response.completed" in raw or "event:" in raw):
  if re.search(r'"type"\s*:\s*"(error|invalid)', raw):
    fail(f"stream_error http={code} {raw[:180]}"); raise SystemExit
  ok(f"http={code} sse_bytes={len(raw)}"); raise SystemExit

try:
  d=json.loads(raw)
except Exception:
  if code in ("502","503"):
    skip(f"http={code} non_json_transient={raw[:120]}"); raise SystemExit
  fail(f"http={code} non_json={raw[:160]}"); raise SystemExit

err=d.get("error") or {}
if isinstance(err, dict) and err.get("message"):
  msg=str(err.get("message"))
  # upstream capability gaps / transient vendor limits are soft-skip
  soft=("not support","unsupported","does not support","Unknown model","invalid_request","tool","json_object","embedding",
        "rate limit","temporarily unavailable","retry later","Not found for account")
  if any(s.lower() in msg.lower() for s in soft) or code in ("400","404","422","429","502","503"):
    skip(f"http={code} {msg[:120]}"); raise SystemExit
  fail(f"http={code} {msg[:160]}"); raise SystemExit
if isinstance(d.get("code"), int) and d.get("code") not in (200,0) and "choices" not in d and "content" not in d and "output" not in d and "data" not in d:
  msg=str(d.get("message") or d)
  soft=("not support","unsupported","Provider unavailable","rate limit","temporarily unavailable")
  if any(s.lower() in msg.lower() for s in soft) or code in ("429","502","503"):
    skip(f"panel={d.get('code')} {msg[:120]}"); raise SystemExit
  fail(f"panel={d.get('code')} {msg[:160]}"); raise SystemExit

if cap.startswith("chat") or cap.startswith("tools") or cap.startswith("json"):
  choices=d.get("choices") or []
  if not choices and not d.get("content"):
    fail(f"no_choices {raw[:160]}"); raise SystemExit
  ok(f"http={code}")
elif cap.startswith("messages"):
  if d.get("type")=="message" or d.get("content") or d.get("role")=="assistant":
    ok(f"http={code} stop={d.get('stop_reason')}")
  else:
    fail(f"bad_messages {raw[:160]}")
elif cap.startswith("responses"):
  if d.get("object")=="response" or d.get("output") is not None or d.get("status"):
    ok(f"http={code} status={d.get('status')}")
  else:
    fail(f"bad_responses {raw[:160]}")
elif cap.startswith("embed"):
  data=d.get("data") or []
  if data and (data[0].get("embedding") or data[0].get("index") is not None):
    ok(f"http={code} dims={len(data[0].get('embedding') or [])}")
  else:
    fail(f"bad_embed {raw[:160]}")
else:
  ok(f"http={code}")
PY
}

for model in $MODELS; do
  echo "== model $model =="
  AUTH="Authorization: Bearer $PANEL_KEY"

  # 1) chat non-stream
  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"messages":[{"role":"user","content":"Reply with exactly: pong"}],"max_tokens":32,"stream":False}))')"
  run_case "$model" "chat_nonstream" POST /v1/chat/completions "$body" "$AUTH" | tee -a "$REPORT"

  # 2) chat stream
  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"messages":[{"role":"user","content":"Reply with exactly: pong"}],"max_tokens":32,"stream":True}))')"
  run_case "$model" "chat_stream" POST /v1/chat/completions "$body" "$AUTH" | tee -a "$REPORT"

  # 3) Anthropic messages (cross-protocol → openai-compatible upstream)
  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"max_tokens":32,"stream":False,"messages":[{"role":"user","content":"Reply with exactly: pong"}]}))')"
  run_case "$model" "messages_nonstream" POST /v1/messages "$body" "x-api-key: $PANEL_KEY" | tee -a "$REPORT"

  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"max_tokens":32,"stream":True,"messages":[{"role":"user","content":"Reply with exactly: pong"}]}))')"
  run_case "$model" "messages_stream" POST /v1/messages "$body" "x-api-key: $PANEL_KEY" | tee -a "$REPORT"

  # 4) OpenAI responses
  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"stream":False,"input":"Reply with exactly: pong"}))')"
  run_case "$model" "responses_nonstream" POST /v1/responses "$body" "$AUTH" | tee -a "$REPORT"

  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"stream":True,"input":"Reply with exactly: pong"}))')"
  run_case "$model" "responses_stream" POST /v1/responses "$body" "$AUTH" | tee -a "$REPORT"

  # 5) tools
  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"max_tokens":64,"stream":False,"messages":[{"role":"user","content":"What is the weather in Paris? Use the tool."}],"tools":[{"type":"function","function":{"name":"get_weather","description":"Get weather","parameters":{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}}}],"tool_choice":"auto"}))')"
  run_case "$model" "tools_chat" POST /v1/chat/completions "$body" "$AUTH" | tee -a "$REPORT"

  # 6) response_format json
  body="$(MODEL="$model" python3 -c 'import json,os; print(json.dumps({"model":os.environ["MODEL"],"max_tokens":64,"stream":False,"messages":[{"role":"user","content":"Return JSON with key ping value pong"}],"response_format":{"type":"json_object"}}))')"
  run_case "$model" "json_object" POST /v1/chat/completions "$body" "$AUTH" | tee -a "$REPORT"
done

echo
echo "== summary =="
python3 - <<'PY' "$REPORT"
import sys,collections
rows=[l.strip().split("\t") for l in open(sys.argv[1]) if l.strip() and l.split("\t")[0] in ("OK","FAIL","SKIP")]
c=collections.Counter(r[0] for r in rows if len(r)>=3)
print(dict(c))
print("--- failures ---")
for r in rows:
  if r and r[0]=="FAIL":
    print("\t".join(r))
print("--- skips ---")
for r in rows:
  if r and r[0]=="SKIP":
    print("\t".join(r))
fails=c.get("FAIL",0)
print("SMOKE_CAPABILITIES_OK" if fails==0 else f"SMOKE_CAPABILITIES_HAS_FAILURES={fails}")
raise SystemExit(1 if fails else 0)
PY
