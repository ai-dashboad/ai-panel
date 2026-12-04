# Java backend removed

The Spring Cloud / Eureka / Maven multi-module tree (`ai-panel-user`, `ai-panel-channel`, …, root `pom.xml`) and Cloudflare Workers under `workers/` were deleted from this repository.

Runtime is Go (Kratos) only:

- Source: `backend/`
- Entries: `backend/cmd/gateway` (Coolify / SPA+API), `backend/cmd/apiserver`
- Migration map: `backend/MIGRATION.md`

Do not reintroduce Java Spring modules or Eureka.
