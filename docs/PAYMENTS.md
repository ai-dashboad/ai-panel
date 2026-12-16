# Online payments

AI Panel can take real payments for **balance top-up** and **SKU purchases** (Top-up page). Providers are pluggable;
a provider is only offered to users when it is **enabled and fully configured** in
**Admin → Online payment** (`/admin/payments`). With no provider enabled the Top-up page keeps the old manual
"apply → admin fulfils via Delivery" flow.

> **Honesty note:** every adapter is covered by unit tests (signing, verification, tamper/replay rejection, idempotent
> crediting) that run without network. **Stripe test-mode** CreatePayment against `api.stripe.com` plus signed webhook
> Settle was exercised via `scripts/smoke-payment-stripe.sh`. Other providers still need a real small-amount run.
> See `docs/DELIVERY.md`.

## How it works

```
user ─ POST /api/v1/payment/orders ─▶ PaymentOrder(pending) ─▶ provider CreatePayment ─▶ payUrl | QR | address
provider ─ webhook /api/v1/payment/notify/{provider} ─▶ verify signature ─▶ check amount ─▶ Settle()
UI polls GET /api/v1/payment/orders/{orderNo} every 3 s until status != pending
```

- **Exactly-once credit.** `Settle` runs one DB transaction: `UPDATE … SET status='paid' WHERE order_no=? AND status IN
  ('pending','expired','failed')`; only the call that changes a row applies the credit. Webhook retries, duplicate
  notifications, the USDT poller and admin "mark paid" can all race safely.
- **Balance top-up** → `BillingAccount.Balance` and `TotalGranted` += `creditUsd`, model pool `TotalBudget`/`Allocated`
  += `creditUsd` (real money entered the system), plus a `QuotaLedger` row (`kind=payment_topup`).
  `creditUsd = amountCny / cnyPerUsd` (default **7.2**, configurable).
- **SKU purchase** → on payment an `ExternalOrder` (`status=pending`, `rawJson.paid=true`, delivery log "Paid online")
  is created, linked via `PaymentOrder.skuOrderId`; an admin then fulfils it in **Delivery → Orders** as before.
  The price is always read from the catalog server-side (`price × quantity`); a client-supplied amount is ignored.
- **Amount check.** A signed notification whose amount/currency differs from the order is rejected (HTTP 400 / provider
  failure ack), the order stays pending and `failReason` records why. Admin can still mark it paid manually.
- **Expiry.** Orders expire after `orderTtlMinutes` (default 30). A background goroutine (started by
  `PaymentService.RegisterRoutes`, every 30 s) polls TronGrid and expires overdue orders. A late but valid payment of an
  expired order is still credited.
- Users may hold at most 20 unpaid orders.

## Routes

| Route | Auth | Purpose |
|---|---|---|
| `GET /api/v1/payment/methods` | user | Enabled+configured providers, rate, min/max |
| `POST /api/v1/payment/orders` | user | `{provider, channel?, purpose: balance_topup\|sku_order, amount (CNY, top-up only), sku, quantity, buyerPhone?, buyerMessage?}` |
| `GET /api/v1/payment/orders/{orderNo}` | owner | Poll status |
| `GET /api/v1/payment/orders/mine` | user | Last 50 orders |
| `GET\|POST /api/v1/payment/notify/{provider}` | **public** (signature) | Webhooks; provider-specific ack |
| `GET\|PUT /api/v1/admin/payment/settings` | admin | Config; secrets returned as `********` and kept when sent back unchanged |
| `GET /api/v1/admin/payment/orders` | admin | Paged (`pageNum,pageSize,status,provider,purpose,keyword`) |
| `POST /api/v1/admin/payment/orders/{orderNo}/mark-paid` | admin | Manual settle (idempotent) |

The gateway's `JWTOptional` middleware never rejects requests, so the notify routes are public by construction.

## Public URL

Webhook and return URLs are built from, in order: **Public base URL** setting → env `PAYMENT_PUBLIC_BASE_URL` →
env `PUBLIC_BASE_URL` → the request (`X-Forwarded-Proto`/`X-Forwarded-Host`/`Host`). Behind a reverse proxy make sure
one of the first two is set or the proxy forwards those headers. Webhook URL per provider:

```
https://<your-domain>/api/v1/payment/notify/{stripe|epay|alipay|wechat|usdt}
```

The admin page shows the exact URL with a copy button.

## Global settings

| Key | Default | Meaning |
|---|---|---|
| `cnyPerUsd` | 7.2 | CNY→USD balance conversion |
| `minAmountCny` / `maxAmountCny` | 1 / 10000 | Top-up bounds |
| `orderTtlMinutes` | 30 | Order expiry |
| `publicBaseUrl` | "" | Override for webhook/return origin |

## Providers

All config is stored in table `t_payment_setting` (`global` row + one row per provider). Secret fields (Stripe
`secretKey`/`webhookSecret`, Epay `merchantKey`, Alipay `privateKey`, WeChat `privateKey`/`apiV3Key`, USDT
`apiKey`/`epusdtToken`) are **encrypted at rest** when a key is configured — see [Secrets at rest](#secrets-at-rest).
They are never logged or returned by the API.

### Stripe (`stripe`)
- Config: `secretKey` (sk_…), `webhookSecret` (whsec_…), `currency` (`usd` default | `cny`).
- Creates a Checkout Session via `POST https://api.stripe.com/v1/checkout/sessions` (form-encoded, no SDK).
- Dashboard → Developers → Webhooks → endpoint = webhook URL; events `checkout.session.completed` and
  `checkout.session.async_payment_succeeded`. Signature = HMAC-SHA256 over `t.payload`, 5-minute tolerance.
- Charge amount: `usd` → order USD value; `cny` → CNY value. Only `usd`/`cny` are supported.
- **Test:** `sk_test_…` + a test-mode webhook secret; card `4242 4242 4242 4242`. Locally:
  `stripe listen --forward-to localhost:8080/api/v1/payment/notify/stripe` (use the printed whsec).

### Epay / 易支付 / 彩虹易支付 (`epay`)
- Config: `apiUrl` (gateway root, e.g. `https://pay.example.com`), `pid`, `merchantKey`, `types`
  (comma list from `alipay,wxpay,qqpay`, default `alipay,wxpay`).
- Redirects the user to `{apiUrl}/submit.php?…&sign=<md5>`; notify (GET or POST) verified by MD5 sign + `pid`,
  `trade_status=TRADE_SUCCESS`; replies `success`.
- **Test:** most gateways have no sandbox; use ¥1 on a real account.

### Alipay official (`alipay`)
- Config: `appId`, `privateKey` (merchant RSA2 private key, PKCS#8/PKCS#1, PEM or bare base64), `alipayPublicKey`
  (Alipay public key from the open platform — *not* the app public key), `gateway`
  (default `https://openapi.alipay.com/gateway.do`), `mode` = `page` (alipay.trade.page.pay redirect) | `qr`
  (alipay.trade.precreate QR).
- Notify: RSA2 verify against `alipayPublicKey`, `app_id` check, `TRADE_SUCCESS`/`TRADE_FINISHED`; replies `success`.
  The synchronous `alipay.trade.precreate` response is authenticated too: its `sign` is verified (RSA2, Alipay public
  key) over the exact raw JSON of `alipay_trade_precreate_response`, and `out_trade_no` must equal our order, before
  `qr_code` is trusted. Unsigned / badly signed success responses are rejected. The async notify additionally requires
  `app_id` to equal the configured one and (for paid events) a non-empty `out_trade_no` and numeric `total_amount`; the
  webhook handler then matches `out_trade_no` to a stored Alipay order and `total_amount` to its `payAmount`.
- **Sandbox:** sandbox App ID/keys, `gateway=https://openapi-sandbox.dl.alipaydev.com/gateway.do`, sandbox buyer account.

### WeChat Pay v3 Native (`wechat`)
- Config: `mchId`, `appId`, `serialNo` (merchant API certificate serial), `privateKey` (merchant API private key),
  `apiV3Key` (32 chars).
- Creates `POST /v3/pay/transactions/native` (RSA-SHA256 signed `Authorization`), shows `code_url` as a QR code.
- Notify (fail closed): requires `Wechatpay-Timestamp/Nonce/Signature/Serial`; timestamp must be within ±5 minutes;
  `Wechatpay-Signature` is verified (RSA-SHA256 over `timestamp\nnonce\nbody\n`) with the **platform certificate**
  named by `Wechatpay-Serial`; only then is the resource decrypted (AES-256-GCM, APIv3 key) and `mchid`,
  `TRANSACTION.SUCCESS`/`trade_state=SUCCESS` checked; replies `{"code":"SUCCESS"}`.
- Platform certificates are downloaded with a signed `GET /v3/certificates`, decrypted with the APIv3 key, cached
  in memory (12 h TTL; an unknown serial triggers a refresh, at most once per 30 s) and expired certs are ignored.
  The certificate download response itself is authenticated by AES-GCM with the APIv3 key (the standard bootstrap).
  If certificates cannot be fetched/verified the notify is **rejected** — there is no bypass setting.
- **Limitations:** the newer "WeChat Pay public key" mode (`PUB_KEY_ID_…` serials) is not supported (platform-certificate
  mode only); the cert cache is per process (each replica downloads its own). Requires a public HTTPS notify URL on :443.
- **Test:** no public sandbox; use ¥0.01–¥1 on a live merchant.

### USDT TRC20 (`usdt`)
- Mode `trongrid` (default): config `address`, `tronGridUrl` (default `https://api.trongrid.io`), `apiKey`
  (optional TronGrid key, recommended), `contract` (default mainnet USDT `TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t`).
  Each order gets a **unique amount** = `round2(amountUsd)` + 0.001…0.099 USDT; a goroutine polls confirmed incoming
  TRC20 transfers every 30 s and settles the order whose amount matches exactly (and whose tx id is unused). Users must
  send the **exact** displayed amount. Up to 99 concurrent pending orders per base amount.
- Mode `epusdt`: config `epusdtApiUrl`, `epusdtToken`. Creates via `/api/v1/order/create-transaction` (MD5 signed,
  amount in CNY), webhook `/notify/usdt` verified by MD5 signature, `status=2`; replies `ok`.
- **Test:** small mainnet amount, or point `tronGridUrl`/`contract` at a Shasta/Nile testnet USDT.

## Security notes

- Never trust client amounts: SKU totals come from the catalog; notifications must match `payAmount`/currency.
- Webhooks are accepted only with a valid signature; unconfigured providers return 404 on the notify route.
- Providers that are disabled but configured still accept webhooks so in-flight payments settle.
- Secrets are masked in API responses (never plaintext, never ciphertext); the UI sends `********` back to mean
  "unchanged". Secret fields are encrypted at rest (below).
- Do not log request bodies/secrets; only order numbers and error text are logged.
- Manual **mark paid** is admin-only, idempotent, and credits like a real payment — verify the money first.
- Rate-limit `/api/v1/payment/notify/*` at your proxy if exposed to the internet.
- Refunds are not automated (`refunded` status exists but only a manual DB/admin workflow sets it).

## Secrets at rest

- Algorithm: AES-256-GCM per value, random 96-bit nonce, stored as `enc:v1:` + base64(nonce‖ciphertext) inside the
  provider's JSON in `t_payment_setting`. Only fields marked secret are encrypted; other fields stay readable.
- Key: derived with HKDF-SHA256 from env `AI_PANEL_SECRET_KEY`; if unset, from `JWT_SECRET`. **If neither is set,
  values are kept in plaintext and a `WARN` is logged at startup.** Set a dedicated `AI_PANEL_SECRET_KEY` in production.
- Reads decrypt transparently; writes encrypt. On startup every existing plaintext secret is encrypted in place
  (idempotent: already-encrypted values are never touched).
- **Losing or changing the key makes stored secrets undecryptable.** Such fields read as empty (provider shows as
  unconfigured, webhooks 404, an error is logged) and must be re-entered in the admin UI. If you rely on the `JWT_SECRET`
  fallback, rotating `JWT_SECRET` has the same effect — prefer a dedicated `AI_PANEL_SECRET_KEY`. No automatic key
  rotation/re-encryption tool exists. Existing encrypted values cannot be downgraded back to plaintext automatically.
- Scope: this protects DB dumps/backups/read-only SQL access. It does not protect against someone who can read the
  process environment or memory, and the key lives next to the app (no KMS/HSM integration). Order rows
  (`raw_notify`) are not secrets and are not encrypted.

## Environment variables

| Var | Meaning |
|---|---|
| `PAYMENT_PUBLIC_BASE_URL` / `PUBLIC_BASE_URL` | External origin for webhook/return URLs (if not set in the admin UI) |
| `AI_PANEL_SECRET_KEY` | Key material for encrypting payment secrets at rest (falls back to `JWT_SECRET`; plaintext + WARN if neither) |

Everything else is configured in the admin UI.

## Verify

```bash
cd backend && go test ./app/payment/... ./internal/data/...
cd ai-panel-web && npm run build
```
