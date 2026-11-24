# Test Policy

> Reviewed in place on 2026-11-13 using the installed slp-manager investigation and template. Measurements apply to this checkout on macOS arm64. Revisit when test tooling or stack changes.

## Detected Stacks and Evidence

- Go module `backend/go.mod`, `golang-core/backend`, Go 1.27.1 (installed `go version` matches), Gin 1.12.0, pgx/v5 5.12.0. Password logic uses x/crypto 0.48.0. CLI prompts use x/term 0.40.0.
- PostgreSQL 18 is the CI service (`.github/workflows/backend.yml`). Goose CLI 3.29.0 is installed in that workflow and named in the README; it is not a Go module dependency. On this host, `psql` is PostgreSQL 18.6 (Homebrew) and `goose` is not on `PATH`. A pre-existing `postgresql@18` server process was already running. This review did not connect to it and did not set `IDENTITY_TEST_DATABASE_URL`.
- `backend/scripts/smoke.py` uses Python 3 stdlib, psql, Goose and the Go CLIs. It creates a schema and starts the API. It is not a fast check and not a second application.
- Admin shell `admin/package.json` (`cms-frontend` 1.0.0, private): Vite ^6.0.7, React ^19.2.7, TypeScript ^5.7.2, Tailwind CSS ^4.3.2, React Router ^7.1.1, lockfile `admin/package-lock.json`. Node v22.23.4 and npm 10.9.9 are installed. `npm ci` in `admin/` installed 559 packages into `admin/node_modules` (gitignored). Historical scripts: `dev` (vite), `build` (`tsc -b && vite build`), `preview`, `lint` (`eslint .`), `format` (prettier write), `format:check` (prettier check). At that historical review no unit/browser suite existed; A01 tooling below supersedes that inventory.
- Historical review had Backend CI only. A01 adds independent `.github/workflows/admin.yml`; Backend workflow and rules remain unchanged.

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
      - id: admin-typecheck
        run: cd admin && npm run typecheck
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "A01 independent TypeScript source/test/config gate" }
      - id: admin-unit
        run: cd admin && npm run test:unit
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "A01 Vitest run with jsdom/RTL, one worker; no server/browser" }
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
      - id: admin-chromium
        run: cd admin && npm run test:smoke
        resource: admin-dev-server
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "Final merged-branch QA only; Chromium and OS dependencies required" }
      - id: admin-real-integration
        run: cd admin && npm run test:integration
        resource: admin-real-stack
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "Final QA only; real Go/PostgreSQL/Chromium; missing prerequisites Blocked nonzero" }
      - id: identity-smoke
        run: cd backend && python3 scripts/smoke.py
        resource: identity-smoke-stack
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "UNVERIFIED: creates a schema and starts the API; goose is not on PATH; not started" }
    manual_procedure: "## Manual and Real-Environment Testing"
heavy_resources:
  - id: admin-real-stack
    process_signatures: ["python3 scripts/integration.py", "admin-acceptance-*/api", "vite --config vite.acceptance.config.ts", "playwright test --config playwright.integration.config.ts", "chromium", "psql", "goose -env=none up"]
    peak_memory_gb: UNVERIFIED
    startup_seconds: UNVERIFIED
    max_concurrent: 1
    notes: "Shares postgres-test and admin-dev-server: serialize all heavy suites. Default owned API/web ports 4181/4180, strict loopback. Operator-approved golang_core_test/user required; no DB/role creation or tool install by QA. Owned processes stopped/waited before verified run schema cleanup."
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
    process_signatures: ["vite", "npm run dev", "npm run preview", "playwright test", "chromium", "chrome-headless-shell"]
    peak_memory_gb: UNVERIFIED
    startup_seconds: UNVERIFIED
    max_concurrent: 1
    notes: "A01 Playwright manages loopback Vite at 127.0.0.1:4173 strict port, no reuse; Chromium headless, one worker, service workers blocked. Final QA only; serialize with all heavy resources. No API/database. Dev/preview also remain heavy."
```

## Commands, Prerequisites and Measurement Method

Dry Run executes each `run` string with a shell from the worktree root. Every fast command therefore starts with `cd backend` or `cd admin`. The multiline `gofmt` block was read as the command `|`, and `$out_dir` was never set, so those forms failed immediately. The Go timings in the yaml were remeasured on 2026-11-13 from the repository root with these single-line commands. A fresh worktree gets modules from `paseo.json` (`go mod download`, then `npm ci` in `admin/`). Each command ran in a fresh Python 3 process. Wall time is `time.monotonic()` around `subprocess.run`. Peak RSS is `resource.getrusage(RUSAGE_CHILDREN).ru_maxrss` divided by 1,000,000 (Darwin reports bytes). That figure is the child high-water mark, not the sum of every descendant and not a host-capacity plan. Environment: `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`, default module and build caches, `IDENTITY_TEST_DATABASE_URL` unset. Builds wrote to `/private/tmp/golang-core-slp-review-build-20261113` and were not executed. Logs are under `/private/tmp/golang-core-slp-review-logs/` and are not repository files.

- Format prerequisites: `gofmt` at `/opt/homebrew/bin/gofmt`. The measured command was `sh -c 'unformatted=$(gofmt -l .); if [ -n "$unformatted" ]; then printf "%s\n" "$unformatted"; exit 1; fi'`, matching the CI check. `-w` was not used.
- Vet, unit, race and build prerequisites: Go 1.27.1 and an already populated module cache. No database variable and no database client was used. The race command is the CI test command only while the database variable is unset. With the variable set, the same text is the engine command.
- `go test ./...` printed `(cached)` for the seven packages that have tests. Its wall time and RSS describe a cache hit. The race command re-executed tests (`ok` lines around 1.3–1.4s) and is the execution baseline.
- Admin fast commands are `cd admin && npm run format:check`, `cd admin && npm run lint`, `cd admin && npm run typecheck`, `cd admin && npm run build` and `cd admin && npm run test:unit`. They need `admin/node_modules` from `npm ci` in `paseo.json`. `npm run format` rewrites sources. `npm run dev` and `npm run preview` start Vite and are heavy.
- At the historical review no admin engine/integration command, browser, container, emulator or GPU job was started for measurement. A01 runs the Admin fast gates without starting a server/browser.

## Unit Test Conventions

- Go: standard `testing` from Go 1.27.1, `t.Fatal` / `t.Fatalf`, `errors.Is` / `errors.As`. No assertion or mocking library.
- Colocated `*_test.go`, `TestXxx`, table cases and `t.Run`. Fixtures use `t.Helper` and `t.Setenv`.
- Reference tests: `backend/internal/config/config_test.go`, `backend/internal/modules/identity/service_test.go` (handwritten `memoryRepo`), `backend/internal/modules/identity/identityhttp/handler_test.go` (`httptest`), `backend/internal/app/contract_test.go`, `backend/internal/platform/database/database_test.go`.
- HTTP isolation uses `httptest` recorders. Password tests call real Argon2. Database integration is `backend/internal/modules/identity/postgres/repository_integration_test.go`: it skips unless `IDENTITY_TEST_DATABASE_URL` is set, then uses a dedicated `golang_core_test`, a random schema and Goose Up. Fast checks leave that variable unset.
- Gaps: CLI process behavior, Goose tracking and live database sessions are smoke and engine checks. `httpapi`, `requestid` and the three CLIs have no colocated tests.
- Admin A01: Vitest jsdom/RTL colocated tests use real session provider/guard/error panel and HTTP client, isolate fetch and restore mocks after each test. Browser tests live separately in `admin/tests/`; typecheck includes both configs and suites. Unit checks are fast and do not start Vite.

## Manual and Real-Environment Testing

Procedures below come from the README, `docs/baseline.md`, `admin/README.md` and `backend/scripts/smoke.py`. They were read, not run. The 2026-11-13 review did not start PostgreSQL, smoke, Vite or a browser. That limit is historical. The prerequisite for database-backed checks is an operator-provisioned `golang_core_test`. When it is missing, or `IDENTITY_TEST_DATABASE_URL` is unset or the role lacks schema CREATE rights, the affected criteria are `blocked`. QA does not create the database, role or PostgreSQL instance and does not install tools. The integration tests and `scripts/smoke.py` may still create and drop their own random schemas inside the provisioned `golang_core_test`.

- Go automated prerequisites, in order: an existing dedicated `golang_core_test` with schema CREATE rights (CI creates it with PostgreSQL 18), Go, Python 3, psql and Goose 3.29.0 on `PATH`. This host has Go, Python 3.9.6 and psql 18.6. Goose is absent. Export `IDENTITY_TEST_DATABASE_URL` through a hidden prompt. Optional `PGPASSWORD`. Never put the URL in command arguments or evidence. `python3 scripts/smoke.py` from `backend/` creates a random `core_smoke_` schema, runs Goose Up twice, builds CLIs, creates a user through a PTY, starts the API on a temporary loopback port, checks the identity journeys and cleans up. It does not create the database.
- README local-dev bring-up, separate from the test database: dedicated `golang_core_dev`, Goose status/up/status, `go run ./cmd/create-user -email you@example.com`, then `go run ./cmd/api`. The process environment supplies `DATABASE_URL`, optional `PGPASSWORD`, `APP_ENV`, `HTTP_ADDR`, `LOG_LEVEL`, `APP_ORIGIN`, `SESSION_TTL`, `SESSION_COOKIE_SECURE`, `DB_*`, `GOOSE_DRIVER`, `GOOSE_DBSTRING`, `GOOSE_MIGRATION_DIR`. The app does not load `.env`. Do not run Goose Down on a database that has data.
- Identity journeys when an API and an active user exist: health and readiness return 200; unauthenticated `/api/v1/auth/me` returns 401; same-origin login sets an HttpOnly session and returns the user and CSRF token; `/me` returns that user; logout without CSRF returns 403 and keeps the session; valid logout returns 204 and a later `/me` returns 401. Smoke also checks expired sessions, cleanup of expired sessions, a second Goose Up and SIGTERM exit 0. Those checks live in `backend/scripts/smoke.py`. There is no separate headless command for them.
- Admin A01 prerequisites: Node 22.23.4/npm 10.9.9, `npm ci` in `admin/`, then for final QA provision Chromium/system libraries with `npx playwright install --with-deps chromium`. QA does not silently install missing prerequisites: report them blocked; CI explicitly provisions them. App uses cookie sessions, `/api/v1` and Vite proxy. The browser suite uses a context-wide fixture before navigation, per-test session reset, explicit methods/body/CSRF checks, service workers blocked, abort/fail all unhandled `/api/**` requests. No Backend/database required; fixture evidence does not prove real backend security. Rendered C1/C5 remain blocked until Chromium actually passes on the merged branch.
- Admin QA runs all six non-watch gates documented in `admin/README.md`; report exit statuses, unit/browser pass/fail/skip counts and evidence for C1–C8. Managed server/browser is heavy final-QA only, max concurrency 1, no reuse and strict port. Playwright tears down owned server/contexts; after interruption verify owned processes exited before retry, without stopping unrelated processes. Preserve ignored `admin/test-results/` and `admin/playwright-report/` failure evidence before cleanup; CI retains artifacts seven days.
- Evidence: command stdout and exit status. Smoke suppresses raw subprocess output so credentials stay out of logs. A durable project capture directory is not documented. PROPOSED: sanitized logs outside the worktree, for example under `/tmp`, referenced from the scorecard. A01 Chromium captures screenshots/traces on failure into the ignored artifact directories above.

## Tier Rules

1. Feature pipelines run only `tiers.fast` commands and schedule `tier: feature` peers, with exactly one developer. Unset `IDENTITY_TEST_DATABASE_URL` for fast Go tests. Admin fast commands run only when `admin/node_modules` already exists. A feature peer records heavier work as a hand-off in `slp_stage_report`.
2. `engine` and `integration` run only in final QA on the merged branch. Keep all three tiers even when a command was not measured.
3. Each heavy resource has `max_concurrent: 1`. Database tests, smoke and the admin dev server do not run at the same time. Feature pipelines do not start those processes, including through `npm run dev`, `npm run preview`, smoke or a database URL.
4. A skipped database test or a missing `node_modules` is blocked or UNVERIFIED. It is not a pass. Framework installation is authorized only for the explicit A01 test-infrastructure slice; unrelated features do not add tooling.
5. This catalog review does not start heavy resources, reload workflows, run Dry Run or Validate, or mutate Git. Those steps remain with the operator.

## Baseline and Known Issues

- Go format, vet, unit, race and the three builds passed on 2026-11-13. No application failure was found or fixed. Race log: `/private/tmp/golang-core-slp-review-logs/go-race-unit.log`. The skip reason is `IDENTITY_TEST_DATABASE_URL not set; dedicated local golang_core_test required`.
- Non-verbose `go test ./...` does not print per-test counts. The race log has 29 `--- PASS:` lines. That count is the verbose top-level record from this run, not a claim that subtests are absent from the source.
- Vet and unit RSS values are warm-cache measurements. A cold `GOCACHE` was not created. Do not plan host capacity from the 48 MB figures.
- Admin format, lint and build were measured after `npm ci` (559 packages). Lint exits 0 with 8 existing `react-refresh/only-export-components` warnings. Format failed once on `admin/src/layout/AppLayout.tsx` and `admin/src/layout/Header.tsx`; Prettier rewrote those two files and the check then passed. Build wrote `admin/dist`, which `admin/.gitignore` ignores.

## Unverified or Proposed Items

- UNVERIFIED: engine and integration wall time, peak memory and pass/fail. Reason: those commands need a dedicated database and, for smoke, Goose. Goose is not on `PATH`. The existing PostgreSQL process was not used.
- UNVERIFIED: peak memory and startup of `postgres-test`, `identity-smoke-stack` and `admin-dev-server`. Aggregate process-tree memory and a safe count of parallel feature pipelines are also UNVERIFIED. Largest measured child RSS in the fast set was 915 MB for `npm run build`.
- A01 browser matrix: Chromium desktop and narrow 390×844 viewport only; execution remains UNVERIFIED until final QA. Other browsers/devices, visual snapshots and all layout combinations are out of scope.
- A01 adds Vitest/jsdom/RTL and Chromium-only Playwright. Browser results and resource measurements remain UNVERIFIED until final QA; no performance measurements are invented. The earlier no-suite restriction is superseded for Admin.
- PROPOSED: operator-approved sanitized logs under `/tmp` for scorecard evidence. No capture directory exists in the repo.
- `paseo.json` setup is `(cd backend && go mod download)` and `(cd admin && npm ci)`. `.worktreeinclude` copies `.env` patterns; the Go app reads process environment and does not load `.env`. Root `.gitignore` ignores `/frontend/node_modules` and `/frontend/dist`; this UI lives in `admin/`, whose own `.gitignore` ignores `node_modules` and `dist`. Review artifacts stayed in `/private/tmp`.
- Operator steps: run Dry Run again, then Validate. The previous Dry Run used the old command strings and failed. Reload role workflows is an operator follow-up.
- Before Start Run, commit `.slp/`, `paseo.json`, `.worktreeinclude` and `.gitignore` as applicable so worktrees see them. This review does not commit or push.


## A02.3 acceptance handoff

Existing A01 suites supersede historical no-suite prose. Feature developers run only the five
Admin fast gates and applicable Backend fast commands with IDENTITY_TEST_DATABASE_URL unset.
Headless fixture `cd admin && npm run test:smoke` and real stack
`cd admin && npm run test:integration` are separate final-QA gates; run neither in a feature
pipeline. Real orchestration lives in admin/scripts/integration.py; no API mocks, no server
test routes, no Backend contract changes. Test-only harness/config is excluded from production
routing/build. Full inputs/preflight/cleanup procedure: [admin README](../../admin/README.md#a023-live-permission-authority).

Real prerequisites include existing dependencies/Chromium+OS libraries, Python, Go matching go.mod,
psql, Goose 3.29.0, lsof, operator-provisioned golang_core_test, explicit ADMIN_INTEGRATION_DB_USER
matching URL and actual current_user/session_user, numeric loopback database/server/client address,
matching actual database port, writable non-recovery connection and schema CREATE rights. URL
permits only sslmode/connect_timeout, no multi-host/service/fallback/options/search_path override.
API/web ports default 4181/4180 and must be unused/distinct. Sanitize inherited database, Goose,
app/session/proxy/Go settings. Before DML verify generated schema ownership and search_path with no
public fallback and expected migrated tables/versions. Use only run-owned account/custom role,
scoped valid expiry timestamps, owned PID/listeners and login readback. Finally/signal teardown
stops/waits owned process groups, then drops only verified owned schema and reports cleanup.
Blocked/missing prerequisites and cleanup failures return nonzero; never substitute skips/builds.

Final QA serializes configured Backend `cd backend && go test -race -count=1 -v ./...`, fixture
and real integration with all heavy resources (max 1 per host). CI provisions PostgreSQL 18 and
tools explicitly, then runs these in sequence on its own runner. Record each command exit status
and pass/fail/skip counts. C1-C6: unit provider/transport/race counters and fixture guest/allowed/
denied/grant/revoke plus A01; C7: real suite login/reload/logout/expiry, CSRF/Origin/data invariants,
direct Backend denial, live grant/revoke and cleanup; C8: all six Admin gates, Backend regressions
and real evidence. Missing real prerequisites keep C7/C8 Blocked, never passed by fixture evidence.
No tokens/permissions as persistent authority or credentials in evidence. Real browser artifacts
are disabled; fixture failure artifacts keep A01 retention policy. Measurements remain UNVERIFIED
until final QA actually runs these commands.
