#!/bin/bash
set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}   AI Panel One-Click Deployment${NC}"
echo -e "${GREEN}========================================${NC}"

check_prerequisites() {
    echo -e "\n${YELLOW}Checking prerequisites...${NC}"
    if ! command -v docker &> /dev/null; then
        echo -e "${RED}Docker is not installed.${NC}"
        exit 1
    fi
    if ! docker compose version &> /dev/null && ! command -v docker-compose &> /dev/null; then
        echo -e "${RED}Docker Compose is not installed.${NC}"
        exit 1
    fi
    if ! command -v go &> /dev/null; then
        echo -e "${RED}Go is not installed (needed for local make build).${NC}"
        exit 1
    fi
    if ! command -v node &> /dev/null; then
        echo -e "${RED}Node.js is not installed.${NC}"
        exit 1
    fi
    echo -e "${GREEN}All prerequisites met!${NC}"
}

load_env() {
    if [ -f .env ]; then
        echo -e "\n${YELLOW}Loading environment variables...${NC}"
        set -a
        # shellcheck disable=SC1091
        source .env
        set +a
    else
        echo -e "\n${YELLOW}Creating default .env file...${NC}"
        cat > .env << EOF
JWT_SECRET=$(openssl rand -base64 48 | tr -d '\n')
HTTP_ADDR=:8080
DATABASE_DRIVER=sqlite
DATABASE_DSN=file:/data/ai_panel.db?cache=shared&_fk=1
EOF
        echo -e "${YELLOW}Created .env — review JWT_SECRET, then re-run.${NC}"
        exit 0
    fi
}

build_backend() {
    echo -e "\n${YELLOW}Building Go backend...${NC}"
    make -C backend build
    echo -e "${GREEN}Backend build completed!${NC}"
}

build_frontend() {
    echo -e "\n${YELLOW}Building frontend...${NC}"
    (cd ai-panel-web && npm install && npm run build)
    echo -e "${GREEN}Frontend build completed!${NC}"
}

compose() {
    if docker compose version &> /dev/null; then
        docker compose "$@"
    else
        docker-compose "$@"
    fi
}

deploy() {
    local env=${1:-dev}
    echo -e "\n${YELLOW}Deploying to ${env} environment...${NC}"
    if [ "$env" == "dev" ]; then
        compose -f docker-compose.dev.yml up -d --build
    else
        compose -f docker-compose.prod.yml up -d --build
    fi
    echo -e "${GREEN}Deployment started!${NC}"
}

main() {
    local env=${1:-dev}
    check_prerequisites
    load_env
    build_backend
    build_frontend
    deploy "$env"
    echo -e "\n${GREEN}Done. Health: http://localhost:8080/healthz${NC}"
    echo -e "Seed login: admin / password123 (change immediately)"
}

main "$@"
