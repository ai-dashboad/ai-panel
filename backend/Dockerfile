FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache git build-base
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /out/apiserver ./cmd/apiserver

FROM alpine:3.21
RUN apk add --no-cache ca-certificates sqlite-libs
WORKDIR /app
COPY --from=build /out/apiserver /app/apiserver
COPY configs /app/configs
ENV HTTP_ADDR=:8080
ENV DATABASE_DRIVER=sqlite
ENV DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1
EXPOSE 8080
VOLUME ["/data"]
CMD ["/app/apiserver"]
