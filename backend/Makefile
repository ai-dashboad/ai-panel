.PHONY: build run gateway test tidy docker

build: gateway

gateway:
	go build -o bin/gateway ./cmd/gateway
	go build -o bin/apiserver ./cmd/apiserver

run: gateway
	HTTP_ADDR=:8080 ./bin/gateway

test:
	go test ./...

tidy:
	go mod tidy

docker:
	docker build -t ai-panel-gateway:latest -f ../Dockerfile ..
