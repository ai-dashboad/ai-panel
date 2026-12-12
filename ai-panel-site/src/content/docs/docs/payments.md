---
title: Top-up & payments
description: Manual top-up delivery today, and the operator-configurable Stripe / Alipay / WeChat / USDT payment adapters.
---

:::caution[Status]
Online payment is **being added now**. What follows separates what the project documents as shipped from what is arriving. Always check the [delivery status](https://github.com/ai-dashboad/ai-panel/blob/main/docs/DELIVERY.md) and the release notes for the version you run before promising payments to users.
:::

## What is shipped: manual top-up delivery

Users request a top-up in the console (**Top-up** page, CNY SKUs). Admins then fulfil the order in **Delivery** (orders, platforms, SKUs), allocating balance to the user. No payment gateway is involved: you collect money however you like and mark the order delivered.

## Payment adapters (operator-configurable)

AI Panel is gaining pluggable online-payment adapters. They are **off until the operator configures them** in the console's admin payment settings — nothing is charged or collected on your behalf, and AI Panel never sees your customers' funds beyond the notifications your provider sends you.

| Adapter | Kind | You provide |
| --- | --- | --- |
| **Stripe** | Hosted checkout redirect | Secret key, webhook signing secret, currency (`usd` / `cny`) |
| **Alipay** | Page redirect or QR | App ID, merchant private key, Alipay public key, gateway, mode |
| **WeChat Pay** | QR (native) | Merchant ID, App ID, certificate serial, private key, API v3 key |
| **USDT (TRC20)** | Crypto address / checkout | Receiving address and a TronGrid key, or an Epusdt endpoint + token |
| **Epay-compatible** | Aggregator redirect | API URL, merchant ID, merchant key, enabled channel types |

How it works once configured:

1. A user creates a payment order for a top-up amount; the gateway reserves a pending order with a time-to-live.
2. The user pays through the provider's page / QR / address.
3. The provider calls back to `POST /api/v1/payment/notify/{provider}`. The gateway **verifies the signature** and only then credits the balance — exactly once, even if the webhook is retried.
4. Admins can inspect orders and manually mark an order paid when a payment arrived out of band.

Global settings include the CNY-per-USD rate, min / max order amounts, order expiry and an optional public base URL for webhooks. Secrets are masked when read back from the API.

:::note[Operator responsibilities]
You need your own merchant accounts and are responsible for the legal, tax and compliance side of taking payments in your jurisdiction. Webhook URLs must be reachable from the provider over HTTPS (set `PAYMENT_PUBLIC_BASE_URL` if your proxy hides the real host).
:::

## Recommended order of operations

1. Run on HTTPS with your real domain first.
2. Configure one adapter in a sandbox / test mode, make a small test payment, and confirm the balance credit and the order record.
3. Enable it for users, and keep manual Delivery as the fallback.
