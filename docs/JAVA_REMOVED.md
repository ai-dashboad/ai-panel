# Java backend removed

The Spring Cloud / Eureka / Maven multi-module backend was fully rewritten in Go (Kratos).

- Source: `backend/`
- Entry: `backend/cmd/apiserver`
- Migration notes: `backend/MIGRATION.md`

Cloudflare Workers under `workers/` were also removed; their logic lives in `backend/app/*`.
