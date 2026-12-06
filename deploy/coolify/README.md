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

Browser APM is not wired in this phase (no public OTLP / CORS). GlitchTip / Sentry SDKs have been removed.

## GlitchTip

`errors.dtok.io` / GlitchTip is decommissioned. Do not set `SENTRY_*` or `GLITCHTIP_*`.
