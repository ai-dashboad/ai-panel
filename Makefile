.PHONY: all build build-backend build-frontend clean run-backend stop test lint help

all: help

build: build-backend build-frontend

build-backend:
	@echo "Building Kratos apiserver..."
	$(MAKE) -C backend build

build-frontend:
	@echo "Building frontend..."
	cd ai-panel-ui && npm install && npm run build

clean:
	rm -rf backend/bin backend/ai_panel.db
	rm -rf ai-panel-ui/dist

run-backend:
	$(MAKE) -C backend run

dev-ui:
	cd ai-panel-ui && npm run dev

test:
	$(MAKE) -C backend test
	cd ai-panel-ui && npm test

lint:
	cd ai-panel-ui && npm run lint

docker-up:
	docker compose -f docker-compose.dev.yml up -d --build

docker-down:
	docker compose -f docker-compose.dev.yml down

help:
	@echo "AI Panel (Go/Kratos + Vue)"
	@echo "  make build-backend  - Build Go apiserver"
	@echo "  make run-backend    - Run apiserver on :8080"
	@echo "  make build-frontend - Build Vue UI"
	@echo "  make dev-ui         - Vite dev server :5173"
	@echo "  make docker-up      - Compose (apiserver + optional mysql/redis)"
	@echo "  make test           - Run Go + UI tests"
