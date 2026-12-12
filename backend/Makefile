.PHONY: build run gateway test tidy docker mock-upstream

build: gateway

gateway:
	go build -o bin/gateway ./cmd/gateway
	go build -o bin/apiserver ./cmd/apiserver

run: gateway
	HTTP_ADDR=:8080 ./bin/gateway

test:
	go test ./...

# Fake LLM vendor on :9090 (OpenAI chat/responses + Anthropic). See ../docs/MOCK_UPSTREAM.md
# MOCK_UPSTREAM_ADDR / MOCK_UPSTREAM_KEYS / MOCK_UPSTREAM_DELAY override the defaults.
mock-upstream:
	go run ./cmd/mockupstream

tidy:
	go mod tidy

docker:
	docker build -t ai-panel-gateway:latest -f ../Dockerfile ..
