---
title: Users, keys & billing
description: Panel keys, the model pool, group multipliers, per-user billing rates and the exact charge formula.
---

## The charge formula

```text
employee_charge = model_cost × group_price_multiplier × user_billing_rate
```

- **model_cost** — what the call costs at the model's catalog price (input, output and cache tokens; peak / off-peak where enabled).
- **group_price_multiplier** — set per model group. Use it to price groups of models differently (for example a premium group at `1.3`).
- **user_billing_rate** — set per user. `1` charges the group price; `2` charges double.

Employee-facing amounts (usage history, catalog prices with pricing rules applied, balance deductions) **include** both multipliers. The **model pool** records the **raw** model cost, so you can see what you actually owe upstream versus what you charged.

Worked example: model cost `$0.0042`, group multiplier `1.2`, user rate `1.5` → charge `0.0042 × 1.2 × 1.5 = $0.00756`.

Peak / off-peak windows are evaluated in the `Asia/Shanghai` time zone.

## Model pool and quota

The **Model Pool** (admin) is your total allocatable budget. Allocating quota moves balance from the pool to a user:

1. **Users & Quota** → choose a user → **allocate** balance.
2. The user can spend until the balance is exhausted; calls then fail with an insufficient-quota error.
3. The quota ledger records pool top-ups and allocations.

The pool starts with a default budget on first boot; adjust it from the Model Pool page.

## Users and roles

- The seeded **`admin`** user has the `admin` role. Everyone else is an `employee` unless you promote them.
- Admins create users, enable / disable them and change roles from **Users**.
- Set a user's **billing rate** from the user row (API: `PUT /api/v1/admin/users/{id}/billing-rate`).

## Panel API keys

Employees (and tools) authenticate to the gateway with Panel keys:

- Create keys in **API Keys**. The full `sk-…` secret is shown when created; the server stores only a hash.
- Keys can be renamed, regenerated and revoked individually, so rotating one tool never affects another.
- Send the key as `Authorization: Bearer sk-…` against `/v1/*`.
- The console offers one-click downloads for [Claude Code](/docs/claude-code/) and [Cursor](/docs/cursor/).

## Balance, usage and records

- **Usage** lists each call with tokens and the charged amount.
- `GET /api/v1/billing/balance` and `/api/v1/billing/records` expose the same data to scripts (console JWT required).
- When the balance runs out, requests fail with business code `4201` (insufficient quota).

## Top-up

Balance can be topped up by an admin allocation or through the top-up flow — see [Top-up & payments](/docs/payments/).
