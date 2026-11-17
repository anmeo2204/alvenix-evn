# Test Policy

> Reviewed in place on 2026-11-13 using the installed slp-manager investigation and template. Measurements apply to this checkout on macOS arm64. Revisit when test tooling or stack changes.

## Detected Stacks and Evidence

- Go module `backend/go.mod`, `golang-core/backend`, Go 1.27.1 (installed `go version` matches), Gin 1.12.0, pgx/v5 5.12.0. Password logic uses x/crypto 0.48.0. CLI prompts use x/term 0.40.0.
- PostgreSQL 18 is the CI service (`.github/workflows/backend.yml`). Goose CLI 3.29.0 is installed in that workflow and named in the README; it is not a Go module dependency. On this host, `psql` is PostgreSQL 18.6 (Homebrew) and `goose` is not on `PATH`. A pre-existing `postgresql@18` server process was already running. This review did not connect to it and did not set `IDENTITY_TEST_DATABASE_URL`.
- `backend/scripts/smoke.py` uses Python 3 stdlib, psql, Goose and the Go CLIs. It creates a schema and starts the API. It is not a fast check and not a second application.
- Admin shell `admin/package.json` (`cms-frontend` 1.0.0, private): Vite ^6.0.7, React ^19.2.7, TypeScript ^5.7.2, Tailwind CSS ^4.3.2, React Router ^7.1.1, lockfile `admin/package-lock.json`. Node v22.23.4 and npm 10.9.9 are installed. `npm ci` in `admin/` installed 559 packages into `admin/node_modules` (gitignored). Scripts: `dev` (vite), `build` (`tsc -b && vite build`), `preview`, `lint` (`eslint .`), `format` (prettier write), `format:check` (prettier check). No Vitest, Jest, Playwright or Cypress dependency, and no `*.test.*` / `*.spec.*` files under `admin/`.
- CI is `.github/workflows/backend.yml` only. No admin workflow.

## Machine-Readable Policy

Peer tiers (`feature`, `integration`) are catalog scheduling metadata. Test tiers below (`fast`, `engine`, `integration`) classify resource cost and where verification runs.

```yaml
host:
  ram_gb: 32                 # sysctl hw.memsize = 34359738368
  cpu_cores: 10              # sysctl hw.ncpu and hw.physicalcpu; os.cpu_count() agrees
  reserved_headroom_gb: 8    # planning reserve for the desktop and agent CLIs, not a sampled free-memory reading
tiers:
  fast:
    where: feature-pipelines
    commands:
      - id: go-format
        run: cd backend && unformatted=$(gofmt -l .) && { [ -z "$unformatted" ] || { printf '%s\n' "$unformatted"; exit 1; }; }
        measured: { wall_seconds: 0.295, peak_rss_mb: 12.927, baseline: "PASS exit 0 from repo root; no formatting findings" }
      - id: go-vet
        run: cd backend && go vet ./...
        measured: { wall_seconds: 1.302, peak_rss_mb: 46.744, baseline: "PASS exit 0 from repo root; warm build cache" }
      - id: go-unit
        run: cd backend && unset IDENTITY_TEST_DATABASE_URL && go test ./...
        measured: { wall_seconds: 0.558, peak_rss_mb: 49.758, baseline: "PASS exit 0; 7 ok packages (cached), 5 no-test packages" }
      - id: go-race-unit
        run: cd backend && unset IDENTITY_TEST_DATABASE_URL && go test -race -count=1 -v ./...
        measured: { wall_seconds: 11.068, peak_rss_mb: 393.249, baseline: "PASS exit 0; 0 FAIL, 1 SKIP (TestPostgresIntegration)" }
      - id: build-api
        run: cd backend && out=$(mktemp -d) && go build -o "$out/api" ./cmd/api
        measured: { wall_seconds: 1.676, peak_rss_mb: 461.816, baseline: "PASS exit 0; binary built under mktemp, not executed" }
      - id: build-create-user
        run: cd backend && out=$(mktemp -d) && go build -o "$out/create-user" ./cmd/create-user
        measured: { wall_seconds: 0.468, peak_rss_mb: 238.879, baseline: "PASS exit 0; binary built under mktemp, not executed" }
      - id: build-cleanup-sessions
        run: cd backend && out=$(mktemp -d) && go build -o "$out/cleanup-sessions" ./cmd/cleanup-sessions
        measured: { wall_seconds: 0.450, peak_rss_mb: 229.605, baseline: "PASS exit 0; binary built under mktemp, not executed" }
      - id: admin-format
        run: cd admin && npm run format:check
        measured: { wall_seconds: 1.128, peak_rss_mb: 235.160, baseline: "PASS exit 0; all files match Prettier. The first run failed on AppLayout.tsx and Header.tsx; those two files were formatted" }
      - id: admin-lint
        run: cd admin && npm run lint
        measured: { wall_seconds: 1.901, peak_rss_mb: 514.490, baseline: "PASS exit 0; 8 react-refresh warnings, 0 errors" }
      - id: admin-build
        run: cd admin && npm run build
        measured: { wall_seconds: 6.271, peak_rss_mb: 915.112, baseline: "PASS exit 0; tsc -b and vite build wrote admin/dist" }
  engine:
    where: integration-qa
    commands:
      - id: postgres-ci-suite
        run: cd backend && go test -race -count=1 -v ./...
        resource: postgres-test
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "UNVERIFIED: requires IDENTITY_TEST_DATABASE_URL and a dedicated database; not started in this review" }
      - id: postgres-focused
        run: cd backend && go test -v ./internal/modules/identity/postgres -run TestPostgresIntegration
        resource: postgres-test
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "UNVERIFIED: README focused alternative; same database prerequisite, not started" }
  integration:
    where: integration-qa
    commands:
      - id: identity-smoke
        run: cd backend && python3 scripts/smoke.py
        resource: identity-smoke-stack
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "UNVERIFIED: creates a schema and starts the API; goose is not on PATH; not started" }
    manual_procedure: "## Manual and Real-Environment Testing"
heavy_resources:
  - id: postgres-test
    process_signatures: ["postgres", "postgres: checkpointer", "postgres: background writer", "docker ... postgres:18", "go test -race -count=1 -v ./... with IDENTITY_TEST_DATABASE_URL set", "go test -v ./internal/modules/identity/postgres -run TestPostgresIntegration with IDENTITY_TEST_DATABASE_URL set"]
    peak_memory_gb: UNVERIFIED
    startup_seconds: UNVERIFIED
    max_concurrent: 1
    notes: "Dedicated local golang_core_test only, with schema CREATE rights. CI uses postgres:18. A pre-existing Homebrew postgresql@18 process was observed and not used. Do not treat that process, or a copied .env URL, as the disposable test database."
  - id: identity-smoke-stack
    process_signatures: ["python3 scripts/smoke.py", "psql -X -w -qAt -v ON_ERROR_STOP=1", "goose -env=none up", "golang-core-smoke-*/api", "golang-core-smoke-*/create-user", "golang-core-smoke-*/cleanup-sessions", "go run ./cmd/api", "go run ./cmd/create-user", "go run ./cmd/cleanup-sessions"]
    peak_memory_gb: UNVERIFIED
    startup_seconds: UNVERIFIED
    max_concurrent: 1
    notes: "Shares postgres-test. Serialize smoke with database tests. Smoke builds CLIs, picks a loopback port, creates a user through a PTY and uses a random schema. Manual API default port is 8080. goose was not installed here."
  - id: admin-dev-server
    process_signatures: ["vite", "npm run dev", "npm run preview"]
    peak_memory_gb: UNVERIFIED
    startup_seconds: UNVERIFIED
    max_concurrent: 1
    notes: "admin/README.md documents npm run dev at http://localhost:5173. Not started in this review. Not a fast command. No headless suite drives it."
```

## Commands, Prerequisites and Measurement Method

Dry Run executes each `run` string with a shell from the worktree root. Every fast command therefore starts with `cd backend` or `cd admin`. The multiline `gofmt` block was read as the command `|`, and `$out_dir` was never set, so those forms failed immediately. The Go timings in the yaml were remeasured on 2026-11-13 from the repository root with these single-line commands. A fresh worktree gets modules from `paseo.json` (`go mod download`, then `npm ci` in `admin/`). Each command ran in a fresh Python 3 process. Wall time is `time.monotonic()` around `subprocess.run`. Peak RSS is `resource.getrusage(RUSAGE_CHILDREN).ru_maxrss` divided by 1,000,000 (Darwin reports bytes). That figure is the child high-water mark, not the sum of every descendant and not a host-capacity plan. Environment: `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`, default module and build caches, `IDENTITY_TEST_DATABASE_URL` unset. Builds wrote to `/private/tmp/golang-core-slp-review-build-20261113` and were not executed. Logs are under `/private/tmp/golang-core-slp-review-logs/` and are not repository files.

- Format prerequisites: `gofmt` at `/opt/homebrew/bin/gofmt`. The measured command was `sh -c 'unformatted=$(gofmt -l .); if [ -n "$unformatted" ]; then printf "%s\n" "$unformatted"; exit 1; fi'`, matching the CI check. `-w` was not used.
- Vet, unit, race and build prerequisites: Go 1.27.1 and an already populated module cache. No database variable and no database client was used. The race command is the CI test command only while the database variable is unset. With the variable set, the same text is the engine command.
- `go test ./...` printed `(cached)` for the seven packages that have tests. Its wall time and RSS describe a cache hit. The race command re-executed tests (`ok` lines around 1.3–1.4s) and is the execution baseline.
- Admin fast commands are `cd admin && npm run format:check`, `cd admin && npm run lint` and `cd admin && npm run build`. They need `admin/node_modules` from `npm ci` in `paseo.json`. `npm run format` rewrites sources. `npm run dev` and `npm run preview` start Vite and are heavy.
- No admin, engine or integration command was started. No browser, container, emulator or GPU job was started for measurement.

## Unit Test Conventions

- Go: standard `testing` from Go 1.27.1, `t.Fatal` / `t.Fatalf`, `errors.Is` / `errors.As`. No assertion or mocking library.
- Colocated `*_test.go`, `TestXxx`, table cases and `t.Run`. Fixtures use `t.Helper` and `t.Setenv`.
- Reference tests: `backend/internal/config/config_test.go`, `backend/internal/modules/identity/service_test.go` (handwritten `memoryRepo`), `backend/internal/modules/identity/identityhttp/handler_test.go` (`httptest`), `backend/internal/app/contract_test.go`, `backend/internal/platform/database/database_test.go`.
- HTTP isolation uses `httptest` recorders. Password tests call real Argon2. Database integration is `backend/internal/modules/identity/postgres/repository_integration_test.go`: it skips unless `IDENTITY_TEST_DATABASE_URL` is set, then uses a dedicated `golang_core_test`, a random schema and Goose Up. Fast checks leave that variable unset.
- Gaps: CLI process behavior, Goose tracking and live database sessions are smoke and engine checks. `httpapi`, `requestid` and the three CLIs have no colocated tests.
- Admin: no test files and no test script. PROPOSED, not installed: a component runner such as Vitest would be a separate feature if the human asks for one. Do not add it during catalog review or inside an unrelated feature.

## Manual and Real-Environment Testing

Procedures below come from the README, `docs/baseline.md`, `admin/README.md` and `backend/scripts/smoke.py`. They were read, not run. The 2026-11-13 review did not start PostgreSQL, smoke, Vite or a browser. That limit is historical. The prerequisite for database-backed checks is an operator-provisioned `golang_core_test`. When it is missing, or `IDENTITY_TEST_DATABASE_URL` is unset or the role lacks schema CREATE rights, the affected criteria are `blocked`. QA does not create the database, role or PostgreSQL instance and does not install tools. The integration tests and `scripts/smoke.py` may still create and drop their own random schemas inside the provisioned `golang_core_test`.

- Go automated prerequisites, in order: an existing dedicated `golang_core_test` with schema CREATE rights (CI creates it with PostgreSQL 18), Go, Python 3, psql and Goose 3.29.0 on `PATH`. This host has Go, Python 3.9.6 and psql 18.6. Goose is absent. Export `IDENTITY_TEST_DATABASE_URL` through a hidden prompt. Optional `PGPASSWORD`. Never put the URL in command arguments or evidence. `python3 scripts/smoke.py` from `backend/` creates a random `core_smoke_` schema, runs Goose Up twice, builds CLIs, creates a user through a PTY, starts the API on a temporary loopback port, checks the identity journeys and cleans up. It does not create the database.
- README local-dev bring-up, separate from the test database: dedicated `golang_core_dev`, Goose status/up/status, `go run ./cmd/create-user -email you@example.com`, then `go run ./cmd/api`. The process environment supplies `DATABASE_URL`, optional `PGPASSWORD`, `APP_ENV`, `HTTP_ADDR`, `LOG_LEVEL`, `APP_ORIGIN`, `SESSION_TTL`, `SESSION_COOKIE_SECURE`, `DB_*`, `GOOSE_DRIVER`, `GOOSE_DBSTRING`, `GOOSE_MIGRATION_DIR`. The app does not load `.env`. Do not run Goose Down on a database that has data.
- Identity journeys when an API and an active user exist: health and readiness return 200; unauthenticated `/api/v1/auth/me` returns 401; same-origin login sets an HttpOnly session and returns the user and CSRF token; `/me` returns that user; logout without CSRF returns 403 and keeps the session; valid logout returns 204 and a later `/me` returns 401. Smoke also checks expired sessions, cleanup of expired sessions, a second Goose Up and SIGTERM exit 0. Those checks live in `backend/scripts/smoke.py`. There is no separate headless command for them.
- Admin shell, from `admin/README.md`: `npm install` then `npm run dev` serves `http://localhost:5173` and the page opens without the Go API. `VITE_API_BASE_URL`, `VITE_GTM_ID` and `VITE_BASE` are the documented `VITE_` names. The shell is not logged into `backend/`. No browser, device or viewport matrix is documented. Rendered admin criteria have no headless suite, so QA grades them blocked for a human check until a suite is its own feature.
- Evidence: command stdout and exit status. Smoke suppresses raw subprocess output so credentials stay out of logs. A durable project capture directory is not documented. PROPOSED: sanitized logs outside the worktree, for example under `/tmp`, referenced from the scorecard. Do not capture screenshots without a headless suite.

## Tier Rules

1. Feature pipelines run only `tiers.fast` commands and schedule `tier: feature` peers, with exactly one developer. Unset `IDENTITY_TEST_DATABASE_URL` for fast Go tests. Admin fast commands run only when `admin/node_modules` already exists. A feature peer records heavier work as a hand-off in `slp_stage_report`.
2. `engine` and `integration` run only in final QA on the merged branch. Keep all three tiers even when a command was not measured.
3. Each heavy resource has `max_concurrent: 1`. Database tests, smoke and the admin dev server do not run at the same time. Feature pipelines do not start those processes, including through `npm run dev`, `npm run preview`, smoke or a database URL.
4. A skipped database test or a missing `node_modules` is blocked or UNVERIFIED. It is not a pass. Do not install a test framework to fill the gap.
5. This catalog review does not start heavy resources, reload workflows, run Dry Run or Validate, or mutate Git. Those steps remain with the operator.

## Baseline and Known Issues

- Go format, vet, unit, race and the three builds passed on 2026-11-13. No application failure was found or fixed. Race log: `/private/tmp/golang-core-slp-review-logs/go-race-unit.log`. The skip reason is `IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required`.
- Non-verbose `go test ./...` does not print per-test counts. The race log has 29 `--- PASS:` lines. That count is the verbose top-level record from this run, not a claim that subtests are absent from the source.
- Vet and unit RSS values are warm-cache measurements. A cold `GOCACHE` was not created. Do not plan host capacity from the 48 MB figures.
- Admin format, lint and build were measured after `npm ci` (559 packages). Lint exits 0 with 8 existing `react-refresh/only-export-components` warnings. Format failed once on `admin/src/layout/AppLayout.tsx` and `admin/src/layout/Header.tsx`; Prettier rewrote those two files and the check then passed. Build wrote `admin/dist`, which `admin/.gitignore` ignores.

## Unverified or Proposed Items

- UNVERIFIED: engine and integration wall time, peak memory and pass/fail. Reason: those commands need a dedicated database and, for smoke, Goose. Goose is not on `PATH`. The existing PostgreSQL process was not used.
- UNVERIFIED: peak memory and startup of `postgres-test`, `identity-smoke-stack` and `admin-dev-server`. Aggregate process-tree memory and a safe count of parallel feature pipelines are also UNVERIFIED. Largest measured child RSS in the fast set was 915 MB for `npm run build`.
- UNVERIFIED: browser, device and viewport matrix; product audience and release criteria beyond the README and `docs/baseline.md`.
- PROPOSED: an admin component-test runner, and a headless browser suite for rendered admin criteria, each only if the human asks for that feature. Until a suite exists, rendered criteria are graded blocked. No Playwright command is declared.
- PROPOSED: operator-approved sanitized logs under `/tmp` for scorecard evidence. No capture directory exists in the repo.
- `paseo.json` setup is `(cd backend && go mod download)` and `(cd admin && npm ci)`. `.worktreeinclude` copies `.env` patterns; the Go app reads process environment and does not load `.env`. Root `.gitignore` ignores `/frontend/node_modules` and `/frontend/dist`; this UI lives in `admin/`, whose own `.gitignore` ignores `node_modules` and `dist`. Review artifacts stayed in `/private/tmp`.
- Operator steps: run Dry Run again, then Validate. The previous Dry Run used the old command strings and failed. Reload role workflows is an operator follow-up.
- Before Start Run, commit `.slp/`, `paseo.json`, `.worktreeinclude` and `.gitignore` as applicable so worktrees see them. This review does not commit or push.
