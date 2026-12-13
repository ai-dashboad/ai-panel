# Multi-stage: React console + Go gateway (SPA served from /app/web)

FROM --platform=$BUILDPLATFORM node:22-alpine AS ui
WORKDIR /ui
COPY ai-panel-web/package.json ai-panel-web/package-lock.json* ./
RUN npm ci
COPY ai-panel-web/ ./
# Browser tracing is OFF unless an endpoint is given at build time (the hosted site sets it; self-hosted images
# stay silent so intranet / air-gapped installs make no outbound calls from the browser).
ARG VITE_OTEL_ENDPOINT=
ENV VITE_OTEL_ENDPOINT=$VITE_OTEL_ENDPOINT
RUN npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache git build-base
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
# Version is read from the repo's VERSION file automatically — no build args needed on Coolify,
# docker compose build, or locally. CI may override with --build-arg VERSION=...; the commit comes from
# COMMIT, or from SOURCE_COMMIT (which Coolify injects when declared).
COPY VERSION /VERSION
ARG VERSION=
ARG COMMIT=
ARG SOURCE_COMMIT=
ARG BUILD_DATE=
RUN V="${VERSION:-$(tr -d '[:space:]' < /VERSION)}"; \
    C="${COMMIT:-${SOURCE_COMMIT:-none}}"; C="$(printf '%.7s' "$C")"; \
    D="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"; \
    echo "building AI Panel $V ($C, $D)"; \
    CGO_ENABLED=1 go build \
    -ldflags "-s -w -X main.version=$V -X main.commit=$C -X main.buildDate=$D" \
    -o /out/gateway ./cmd/gateway

FROM alpine:3.21
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=
LABEL org.opencontainers.image.title="AI Panel" \
      org.opencontainers.image.description="Self-hosted AI API gateway + console (OpenAI/Anthropic-compatible)" \
      org.opencontainers.image.source="https://github.com/ai-dashboad/ai-panel" \
      org.opencontainers.image.url="https://github.com/ai-dashboad/ai-panel" \
      org.opencontainers.image.documentation="https://github.com/ai-dashboad/ai-panel/blob/main/docs/DEPLOY.md" \
      org.opencontainers.image.licenses="NOASSERTION" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}"
RUN apk add --no-cache ca-certificates sqlite-libs wget su-exec \
    && addgroup -S -g 10001 app && adduser -S -u 10001 -G app -h /app app \
    && mkdir -p /data && chown app:app /data
WORKDIR /app
COPY --from=build /out/gateway /app/gateway
COPY --from=ui /ui/dist /app/web
COPY backend/configs /app/configs
COPY deploy/docker/entrypoint.sh /app/entrypoint.sh
RUN chmod +x /app/entrypoint.sh
ENV HTTP_ADDR=:8080
ENV WEB_ROOT=/app/web
ENV DATABASE_DRIVER=sqlite
ENV DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1
ENV JWT_SECRET=change-me-in-coolify
# Production-safe defaults. The public demo host selects demo data with AI_PANEL_MODE=demo
# (or AI_PANEL_DEMO_SEED=1 / AI_PANEL_DEMO_CHAT=1 explicitly).
ENV AI_PANEL_DEMO_SEED=0
ENV AI_PANEL_DEMO_CHAT=0
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=15s --timeout=5s --retries=5 CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
# Starts as root only to fix /data ownership (older root-owned volumes), then drops to uid 10001.
ENTRYPOINT ["/app/entrypoint.sh"]
CMD ["/app/gateway"]
