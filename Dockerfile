# Coolify / production image: standalone AI Gateway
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
COPY backend/configs /app/configs
ENV HTTP_ADDR=:8080
ENV DATABASE_DRIVER=sqlite
ENV DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1
ENV JWT_SECRET=change-me-in-coolify
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=15s --timeout=5s --retries=5 CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
CMD ["/app/gateway"]
