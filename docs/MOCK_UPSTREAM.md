# Mock upstream ("挡板服务")

A deterministic fake LLM vendor for developing and testing the gateway **without real API keys or spend**.
It lives in `backend/pkg/mockupstream` (importable from tests via `httptest`) and `backend/cmd/mockupstream` (a standalone binary).

> **Honesty note.** The wire formats were written from knowledge of the public OpenAI / Anthropic API shapes
> and have **not** been diffed against the vendors' live APIs or official schemas. Passing tests against the
> mock proves the gateway is self-consistent, not that a real vendor accepts every byte. See
> [DELIVERY.md](DELIVERY.md) for what is and is not verified.

## Run it

```bash
make mock-upstream                      # from repo root; listens on :9090
# or
cd backend && go run ./cmd/mockupstream -addr :9090 -keys mock-key,another-key -delay 50ms
```

| Flag | Env | Default | Meaning |
|---|---|---|---|
| `-addr` | `MOCK_UPSTREAM_ADDR` | `:9090` | listen address |
| `-keys` | `MOCK_UPSTREAM_KEYS` | `mock-key` | comma-separated allow list of API keys. Empty = any non-empty key |
| `-delay` | `MOCK_UPSTREAM_DELAY` | `0` | pause after every streamed event |
| `-slow` | `MOCK_UPSTREAM_SLOW` | `2s` | latency of `mock-slow` |
| `-cut-after` | `MOCK_UPSTREAM_CUT_AFTER` | `2` | content deltas sent before `mock-cut` aborts the connection |
| `-retry-after` | `MOCK_UPSTREAM_RETRY_AFTER` | `1` | `Retry-After` seconds sent by `mock-429` |
| `-mode` | `MOCK_UPSTREAM_MODE` | – | default failure mode when the request selects none (e.g. make a whole instance always return 500) |

## Endpoints

| Route | Protocol | Auth |
|---|---|---|
| `POST /v1/chat/completions` | OpenAI Chat Completions, JSON + SSE (`data: {...}` … `data: [DONE]`) | `Authorization: Bearer <key>` |
| `POST /v1/responses` | OpenAI Responses, JSON + SSE (`response.created`, `response.output_text.delta`, `response.completed`, …) | `Authorization: Bearer <key>` |
| `POST /v1/messages` | Anthropic Messages, JSON + SSE (`message_start`, `content_block_start/delta/stop`, `message_delta`, `message_stop`) | `x-api-key: <key>` **and** `anthropic-version` |
| `GET /v1/models` | OpenAI model list | either header |

Auth failures use each protocol's native error body (`{"error":{...}}` for OpenAI, `{"type":"error","error":{...}}` for Anthropic).

### Behaviour

* **Echo content.** The reply to a user message `hello   world` is exactly `echo: hello world`
  (whitespace normalised; `mockupstream.EchoText()`), streamed one word per delta. After a tool result the reply is `tool result: <content>`.
* **Usage** is deterministic: input = number of whitespace-separated words in all request text (min 1), output = number of deltas
  (or tool-argument fragments). Override per request with header `X-Mock-Usage: in,out[,cacheRead,cacheWrite]`
  or per server with `Config.Usage`.
* **Stream usage (OpenAI chat)** is only sent when the request has `stream_options.include_usage=true`, as a final chunk with `choices: []`.
* **Tool calls.** If the request defines tools and the last user text contains `use tool` (case-insensitive), the mock answers with a call to the
  *first* tool with arguments `{"echo":"<user text>"}`, streamed as 8-byte JSON fragments (`tool_calls` deltas / `input_json_delta` /
  `response.function_call_arguments.delta`). Stop reason `tool_calls` / `tool_use`.
* **`max_tokens`** (`max_completion_tokens` / `max_output_tokens`) truncates the echo and yields stop reason `length` / `max_tokens` / `incomplete`.
* **`X-Mock-Delay: 100ms`** overrides the inter-event delay for one request.

### Failure injection

Select with the **model name** (`"model": "mock-429"`) or the header **`X-Mock-Mode: mock-429`** (header wins), or set the server-wide default (`-mode`).

| Mode | Effect |
|---|---|
| `mock-429` | 429 + `Retry-After`, native rate-limit error |
| `mock-500` | 500 native error |
| `mock-400` | 400 native invalid-request error |
| `mock-401` | 401 native auth error (simulates a revoked upstream key) |
| `mock-slow` | waits `SlowLatency` before answering normally |
| `mock-cut` | streams `CutAfter` content deltas, then aborts the TCP connection (no terminal event). Non-stream: sends half the body then aborts |
| `mock-empty` | valid, empty completion (0 output tokens) |

## Pointing a Provider at it

In the console (Providers) or the DB, create a provider whose base URL is the mock and whose API key is one of the allowed keys:

| Provider `protocol` | `baseUrl` | Gateway calls |
|---|---|---|
| `openai` | `http://127.0.0.1:9090/v1` | `POST {base}/chat/completions` |
| `responses` | `http://127.0.0.1:9090/v1` | `POST {base}/responses` |
| `anthropic` | `http://127.0.0.1:9090` or `http://127.0.0.1:9090/v1` | `POST …/v1/messages` with `x-api-key` + `anthropic-version` |

API key: `mock-key` (default allow list). Then create a model whose `providerCode` is that provider, give the employee some balance, and call the
gateway normally:

```bash
curl -N http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer $PANEL_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"my-mock-model","stream":true,"messages":[{"role":"user","content":"hello world"}]}'
```

**Swapping in a real upstream later** is just editing the Provider row: change `baseUrl` (e.g. `https://api.openai.com/v1`,
`https://api.anthropic.com`) and the API key. Nothing in the gateway is mock-aware: no special headers are forwarded and `mock-*` model names
are only meaningful to the mock. To test failover, create two providers (two mock instances, one started with `-mode mock-500`) and use
routing mode with a failover list.

## In Go tests

```go
m := mockupstream.New(mockupstream.Config{APIKeys: []string{"k"}, ChunkDelay: 50 * time.Millisecond})
ts := httptest.NewServer(m)
defer ts.Close()
// ... send traffic ...
reqs := m.Requests() // method, path, headers, body, mode, status, reported usage, Canceled (client hung up)
```

The gateway end-to-end suite is in `backend/app/dispatch/service/e2e_*_test.go` (real handlers + sqlite + this mock).
