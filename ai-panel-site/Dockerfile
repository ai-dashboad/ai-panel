# syntax=docker/dockerfile:1
# AI Panel docs + marketing site — static build served by nginx.
#
# Build (from repo root):   docker build -t ai-panel-site ai-panel-site
# Coolify: base directory /ai-panel-site, build pack "Dockerfile", port 80.

FROM node:22-alpine AS build
WORKDIR /app
ENV ASTRO_TELEMETRY_DISABLED=1 CI=1

COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY . .
# prebuild copies/fetches install.sh, build runs `astro build`, postbuild checks internal links.
RUN npm run build

FROM nginx:1.27-alpine AS runtime
RUN rm -f /etc/nginx/conf.d/default.conf
COPY nginx.conf /etc/nginx/conf.d/site.conf
COPY security-headers.conf /etc/nginx/snippets/security-headers.conf
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80
HEALTHCHECK --interval=30s --timeout=3s --retries=3 \
  CMD wget -qO- http://127.0.0.1/healthz >/dev/null 2>&1 || exit 1
