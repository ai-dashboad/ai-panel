.PHONY: all build build-backend build-frontend clean run-backend stop test lint help release test-install mock-upstream verify-local-docker verify-mysql-holds verify-redis-cluster docker-verify-install

all: help

build: build-backend build-frontend

build-backend:
	@echo "Building Kratos apiserver..."
	$(MAKE) -C backend build

build-frontend:
	@echo "Building frontend..."
	cd ai-panel-web && npm install && npm run build

clean:
	rm -rf backend/bin backend/ai_panel.db
	rm -rf ai-panel-web/dist

run-backend:
	$(MAKE) -C backend run

# Fake LLM vendor on :9090 for developing/testing the gateway without real keys (docs/MOCK_UPSTREAM.md)
mock-upstream:
	$(MAKE) -C backend mock-upstream

dev-ui:
	cd ai-panel-web && npm run dev

test:
	$(MAKE) -C backend test
	cd ai-panel-web && npm run test:e2e

lint:
	cd ai-panel-web && npm run lint

# Cut a release: make release VERSION=0.2.0  (validates clean tree + CHANGELOG, tags vX.Y.Z, pushes -> CI publishes image)
release:
	@test -n "$(VERSION)" || (echo "usage: make release VERSION=x.y.z" && exit 2)
	scripts/release.sh $(VERSION)

# Installer smoke test (no Docker daemon needed)
test-install:
	bash deploy/test-install.sh

verify-redis-cluster:
	bash scripts/verify-redis-cluster.sh

verify-mysql-holds:
	bash scripts/verify-mysql-holds.sh

docker-verify-install:
	bash scripts/docker-verify-install.sh

verify-local-docker: verify-redis-cluster verify-mysql-holds docker-verify-install
	@echo "VERIFY_LOCAL_DOCKER_OK (long stream: MOCK_LONG_STREAM=1 ./scripts/verify-long-stream.sh)"

docker-up:
	docker compose -f docker-compose.dev.yml up -d --build

docker-down:
	docker compose -f docker-compose.dev.yml down

help:
	@echo "AI Panel (Go/Kratos + React)"
	@echo "  make build-backend  - Build Go apiserver"
	@echo "  make run-backend    - Run apiserver on :8080"
	@echo "  make build-frontend - Build React UI"
	@echo "  make dev-ui         - Vite dev server :5173"
	@echo "  make docker-up      - Compose (apiserver + optional mysql/redis)"
	@echo "  make test           - Run Go + UI smoke e2e"
	@echo "  make release VERSION=x.y.z - tag + push a release (CI builds the image)"
	@echo "  make test-install   - smoke-test deploy/install.sh"
