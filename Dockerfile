# Multi-stage: React console + Go gateway (SPA served from /app/web)

FROM node:22-alpine AS ui
WORKDIR /ui
COPY ai-panel-web/package.json ai-panel-web/package-lock.json* ./
RUN npm ci
COPY ai-panel-web/ ./
RUN npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache git build-base
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.21
RUN apk add --no-cache ca-certificates sqlite-libs wget
WORKDIR /app
COPY --from=build /out/gateway /app/gateway
COPY --from=ui /ui/dist /app/web
COPY backend/configs /app/configs
ENV HTTP_ADDR=:8080
ENV WEB_ROOT=/app/web
ENV DATABASE_DRIVER=sqlite
ENV DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1
ENV JWT_SECRET=change-me-in-coolify
# Public demo host (ai.dtok.io) defaults — unset/override to 0 for non-demo installs
ENV AI_PANEL_DEMO_SEED=1
ENV AI_PANEL_DEMO_CHAT=1
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=15s --timeout=5s --retries=5 CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
CMD ["/app/gateway"]
