# AI Panel on Coolify — Observability

Telemetry goes to **SigNoz** (project `infra`, UI https://signoz.dtok.io).

## Backend (gateway) env

```bash
OTEL_SERVICE_NAME=ai-panel-gateway
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector-gmo5nsy5hobwye6qievod44q:4317
OTEL_EXPORTER_OTLP_PROTOCOL=grpc
OTEL_TRACES_EXPORTER=otlp
OTEL_METRICS_EXPORTER=otlp
OTEL_LOGS_EXPORTER=otlp
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.15
OTEL_RESOURCE_ATTRIBUTES=service.namespace=ai-panel,deployment.environment=production
```

Collector is reachable on the Coolify Docker network (`connect_to_docker_network` on the SigNoz stack). Do **not** point backends at Traefik `:8080` / public sslip for OTLP.

## DTOK Java services

Each `greatbear-dtok-*` image embeds the OpenTelemetry Java agent (`JAVA_TOOL_OPTIONS=-javaagent:/otel/opentelemetry-javaagent.jar`) and the same `OTEL_*` keys with `service.namespace=dtok`.

## Frontends

Browser OTLP/HTTP → `https://otel.dtok.io` (CORS + Basic Auth injected by 宝塔 nginx).
**Off by default**: set the Coolify *build* variable `VITE_OTEL_ENDPOINT=https://otel.dtok.io` on the hosted site
(the `Dockerfile` has a matching `ARG`). Images built without it — including every self-hosted release — send nothing:

- `dtok-admin-web`, `ai-panel-web`, `dtok-web` (document-load / fetch / uncaught errors)
- Flutter `dtok-app` → same endpoint via Dart OTEL (`OTEL_ENDPOINT` dart-define)

## Infra sidecar

Host + Redis + MySQL + Nginx (+ optional OpenMontage) metrics: see [`../otel-infra/README.md`](../otel-infra/README.md). Runs as Docker container `otel-infra` on network `gmo5nsy5hobwye6qievod44q`.

## GlitchTip

`errors.dtok.io` / GlitchTip is decommissioned. Do not set `SENTRY_*` or `GLITCHTIP_*`.
