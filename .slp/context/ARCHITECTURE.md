# Architecture Context

Record the main modules, ownership boundaries and integration contracts here.
Link existing architecture documentation and relevant source paths.

## Observed modules (reviewed 2026-11-13)
- `backend/go.mod`: single `golang-core/backend` module, Go 1.27.1, Gin 1.12.0, pgx/v5 5.12.0. Python stdlib `backend/scripts/smoke.py` is QA tooling, not an independent application stack.
- `admin/package.json` (`cms-frontend`, private): Vite 6, React 19, TypeScript 5.7, Tailwind CSS 4, React Router 7, npm lockfile present. It is a shell copied from a CMS template, with a starter home and no business pages. `admin/src/lib/api.ts` still sends a bearer token and is not wired to this API. No test runner and no Playwright dependency. Product docs: `docs/baseline.md`, `docs/architecture.md`, `admin/README.md`.
- `backend/cmd/api` composes config, database pool, identity service/adapters and HTTP server; `cmd/create-user` and `cmd/cleanup-sessions` share config/database lifecycle.
- `internal/app` registers `/api/v1` routes; `internal/config` validates process environment; `internal/platform/database` owns pool setup; `internal/platform/httpapi` owns binding, response and logging/recovery contracts.
- `internal/modules/identity` contains framework-independent service/repository contracts and password logic; `postgres` implements persistence, `identityhttp` implements Gin routes, authentication, CSRF and throttling.
- `internal/shared/apperror` and `requestid` carry application errors and request identity independently of Gin. `backend/migrations` contains Goose SQL; API startup does not apply migrations.
- Shared contracts: README success/error envelopes, server-generated request IDs, identity repository/session semantics, users/sessions schema, and the same-origin cookie/CSRF rules in `docs/baseline.md`. An admin screen that calls the API consumes that contract; shell chrome that does not call the API does not. Use one developer for a backend slice and a different pipeline's one developer for an admin slice.
- Evidence: `README.md`, `docs/baseline.md`, `backend/cmd/api/main.go`, `backend/internal/app/routes.go`, `backend/internal/modules/identity/repository.go`, `backend/migrations/README.md`, `admin/package.json`, `admin/src/lib/api.ts`.
