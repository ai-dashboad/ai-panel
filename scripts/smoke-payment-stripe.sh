#!/usr/bin/env bash
# Stripe test-mode live smoke: CreatePayment against api.stripe.com + signed webhook Settle.
#
# Required:
#   AI_PANEL_SMOKE_PAYMENT=1
#   STRIPE_SECRET_KEY=sk_test_...
# Optional:
#   STRIPE_WEBHOOK_SECRET=whsec_...   (default: whsec_smoke_local_ai_panel)
#   SMOKE_PANEL_URL (default http://127.0.0.1:18081)
#   SMOKE_ADMIN_PASSWORD
#
# Secrets stay in env / .env.smoke.local — never commit them.
set -euo pipefail

if [[ "${AI_PANEL_SMOKE_PAYMENT:-}" != "1" ]]; then
  echo "skip: set AI_PANEL_SMOKE_PAYMENT=1"
  exit 0
fi
: "${STRIPE_SECRET_KEY:?missing STRIPE_SECRET_KEY (sk_test_…)}"
if [[ "$STRIPE_SECRET_KEY" != sk_test_* ]]; then
  echo "refusing non-test Stripe secret (want sk_test_…)" >&2
  exit 1
fi

PANEL_URL="${SMOKE_PANEL_URL:-http://127.0.0.1:18081}"
ADMIN_USER="${SMOKE_ADMIN_USER:-admin}"
ADMIN_PASS="${SMOKE_ADMIN_PASSWORD:-${AI_PANEL_ADMIN_PASSWORD:-SmokeAdmin123!}}"
WHSEC="${STRIPE_WEBHOOK_SECRET:-whsec_smoke_local_ai_panel}"
AMOUNT_CNY="${SMOKE_PAYMENT_AMOUNT_CNY:-10}"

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
token="$(printf '%s' "$login" | python3 -c 'import json,sys; print((json.load(sys.stdin).get("data") or {}).get("token") or "")')"
[[ -n "$token" ]] || { echo "login failed: $login" >&2; exit 1; }

echo "== balance before =="
me="$(api GET /api/v1/users/me '' "$token")"
# billing may be under a separate endpoint — also try wallet/quota
bal_before="$(api GET /api/v1/billing/account '' "$token" 2>/dev/null || true)"
python3 -c 'import json,sys
raw=sys.argv[1]
try:
  d=json.loads(raw); data=d.get("data") or {}
  print("balance_before", data.get("balance"), data.get("available"))
except Exception:
  print("balance_before unknown")
' "$bal_before"

echo "== enable Stripe in admin settings =="
# Keep other providers untouched; send stripe enabled + secrets
settings_body="$(STRIPE_SECRET_KEY="$STRIPE_SECRET_KEY" WHSEC="$WHSEC" SMOKE_PANEL_URL="$PANEL_URL" python3 -c '
import json,os
print(json.dumps({
  "global": {"cnyPerUsd": 7.2, "minAmountCny": 1, "maxAmountCny": 10000, "orderTtlMinutes": 30, "publicBaseUrl": os.environ.get("SMOKE_PANEL_URL","http://127.0.0.1:18081")},
  "providers": {
    "stripe": {
      "enabled": True,
      "fields": {
        "secretKey": os.environ["STRIPE_SECRET_KEY"],
        "webhookSecret": os.environ["WHSEC"],
        "currency": "usd",
      }
    }
  }
}))')"
put="$(api PUT /api/v1/admin/payment/settings "$settings_body" "$token")"
printf '%s' "$put" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("code"), d.get("message")); raise SystemExit(0 if d.get("code")==200 else 1)'

echo "== create balance_topup order via Stripe =="
order="$(api POST /api/v1/payment/orders "{\"provider\":\"stripe\",\"purpose\":\"balance_topup\",\"amount\":$AMOUNT_CNY}" "$token")"
python3 -c 'import json,sys
d=json.load(sys.stdin)
data=d.get("data") or {}
print("create_code", d.get("code"), d.get("message"))
print("orderNo", data.get("orderNo"))
print("payUrl_set", bool(data.get("payUrl") or data.get("checkoutUrl") or data.get("url")))
print("tradeNo", data.get("tradeNo") or data.get("providerTradeNo") or "")
open(sys.argv[1],"w").write(json.dumps(data))
raise SystemExit(0 if d.get("code")==200 and data.get("orderNo") else 1)
' "$tmp/order.json" <<<"$order"

ORDER_NO="$(python3 -c 'import json; print(json.load(open("'"$tmp"'/order.json")).get("orderNo") or "")')"
AMOUNT_USD="$(python3 -c 'import json; d=json.load(open("'"$tmp"'/order.json")); print(d.get("amountUsd") or d.get("amountUSD") or round('"$AMOUNT_CNY"'/7.2,2))')"
# minor units for webhook
AMOUNT_MINOR="$(python3 -c 'print(int(round(float("'"$AMOUNT_USD"'")*100)))')"

echo "orderNo=$ORDER_NO amountUsd=$AMOUNT_USD minor=$AMOUNT_MINOR"

# Prove the Checkout Session exists on Stripe's API (live test-mode)
TRADE="$(python3 -c 'import json; print(json.load(open("'"$tmp"'/order.json")).get("tradeNo") or "")')"
if [[ -n "$TRADE" ]]; then
  echo "== fetch Checkout Session from api.stripe.com =="
  curl -sS "https://api.stripe.com/v1/checkout/sessions/$TRADE" -u "$STRIPE_SECRET_KEY:" \
    | python3 -c 'import json,sys; d=json.load(sys.stdin); print("stripe_session", d.get("id"), d.get("status"), d.get("client_reference_id")); raise SystemExit(0 if d.get("id") else 1)'
fi

echo "== signed webhook Settle (checkout.session.completed) =="
# Use curl (not urllib): Cloudflare on hosted panels often returns 1010/403 to Python's UA.
python3 - <<PY
import hmac, hashlib, json, time, subprocess, os, tempfile
order_no = "$ORDER_NO"
amount_minor = int("$AMOUNT_MINOR")
whsec = "$WHSEC"
panel = "$PANEL_URL"
body = json.dumps({
  "type": "checkout.session.completed",
  "data": {"object": {
    "id": "cs_test_smoke",
    "client_reference_id": order_no,
    "payment_status": "paid",
    "payment_intent": "pi_smoke_" + order_no[-8:],
    "amount_total": amount_minor,
    "currency": "usd",
    "metadata": {"orderNo": order_no},
  }},
}).encode()
ts = int(time.time())
sig = hmac.new(whsec.encode(), f"{ts}.".encode() + body, hashlib.sha256).hexdigest()
with tempfile.NamedTemporaryFile(delete=False) as f:
  f.write(body)
  path = f.name
try:
  r = subprocess.run(
    ["curl", "-sS", "-o", path + ".out", "-w", "%{http_code}",
     "-X", "POST", panel + "/api/v1/payment/notify/stripe",
     "-H", "Content-Type: application/json",
     "-H", f"Stripe-Signature: t={ts},v1={sig}",
     "-H", "User-Agent: Stripe/1.0 (+https://stripe.com;smoke)",
     "--data-binary", "@" + path],
    check=True, capture_output=True, text=True)
  code = r.stdout.strip()
  out = open(path + ".out", "rb").read()[:200]
  print("notify_status", code, out)
  if code not in ("200", "204"):
    raise SystemExit(f"webhook http {code}")
finally:
  try: os.unlink(path)
  except OSError: pass
  try: os.unlink(path + ".out")
  except OSError: pass
PY

echo "== poll order status =="
st="$(api GET "/api/v1/payment/orders/$ORDER_NO" '' "$token")"
printf '%s' "$st" | python3 -c 'import json,sys; d=json.load(sys.stdin); data=d.get("data") or {}; print("status", data.get("status"), "failReason", data.get("failReason")); raise SystemExit(0 if data.get("status")=="paid" else 1)'

echo "== balance after =="
bal_after="$(api GET /api/v1/billing/account '' "$token" 2>/dev/null || true)"
python3 -c 'import json,sys
raw=sys.argv[1]
try:
  d=json.loads(raw); data=d.get("data") or {}
  print("balance_after", data.get("balance"), data.get("available"))
except Exception:
  print("balance_after unknown")
' "$bal_after"

echo "SMOKE_PAYMENT_STRIPE_OK orderNo=$ORDER_NO"
echo "NOTE: CreatePayment hit live Stripe test API; Settle used a locally signed webhook (same HMAC as Dashboard/CLI)."
echo "Other providers (alipay/wechat/epay/usdt): not live-verified — need merchant credentials."
