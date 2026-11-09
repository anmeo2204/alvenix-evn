# Test Policy

> Reviewed in place on 2026-11-09 using the installed slp-manager investigation and template. Measurements apply to this checkout on macOS arm64. Revisit when test tooling or stack changes.

## Detected Stacks and Evidence

- One application module: `backend/go.mod`, `golang-core/backend`, Go 1.27.1 (installed version matches), Gin 1.12.0, pgx/v5 5.12.0; password logic uses x/crypto 0.48.0 and CLI prompts x/term 0.40.0.
- PostgreSQL 18 is the CI service (`.github/workflows/backend.yml`); Goose CLI 3.29.0 is pinned there and in README, not a runtime dependency. Local database/tool versions remain UNVERIFIED (not started or installed).
- `backend/scripts/smoke.py` uses Python 3 stdlib, psql, Goose and the Go CLIs. It starts API and mutates a dedicated test schema: not a fast Python check or a second application stack.
- No frontend package, browser suite, container configuration outside the CI service, or other application package was found. `.gitignore` frontend entries and README client examples do not establish a frontend stack.

## Machine-Readable Policy

Peer tiers (`feature`, `integration`) are catalog scheduling metadata. Test tiers below (`fast`, `engine`, `integration`) classify resource cost and verification context; they are distinct.

```yaml
host:
  ram_gb: UNVERIFIED
  cpu_cores: 10
  reserved_headroom_gb: UNVERIFIED
tiers:
  fast:
    where: feature-pipelines
    commands:
      - id: go-format
        run: |
          unformatted=$(gofmt -l .)
          if [ -n "$unformatted" ]; then
            printf '%s\n' "$unformatted"
            exit 1
          fi
        measured: { wall_seconds: 0.31, peak_rss_mb: UNVERIFIED, baseline: "No formatting findings; time wrapper exit 1 (sysctl denied), see baseline notes" }
      - id: go-vet
        run: go vet ./...
        measured: { wall_seconds: 14.222, peak_rss_mb: 1324.761088, baseline: "PASS exit 0, no diagnostics" }
      - id: go-unit
        run: go test ./...
        measured: { wall_seconds: 4.540, peak_rss_mb: 336.461824, baseline: "PASS exit 0, 7 ok packages, 5 no-test packages; database verification skipped by environment guard" }
      - id: go-race-unit
        run: go test -race -count=1 -v ./...
        measured: { wall_seconds: 30.143, peak_rss_mb: 1157.349376, baseline: "PASS exit 0; 99 PASS entries including subtests, 0 FAIL, 1 SKIP (TestPostgresIntegration)" }
      - id: build-api
        run: go build -o "$out_dir/api" ./cmd/api
        measured: { wall_seconds: 0.824, peak_rss_mb: 465.174528, baseline: "PASS exit 0; binary built, not executed" }
      - id: build-create-user
        run: go build -o "$out_dir/create-user" ./cmd/create-user
        measured: { wall_seconds: 0.448, peak_rss_mb: 232.194048, baseline: "PASS exit 0; binary built, not executed" }
      - id: build-cleanup-sessions
        run: go build -o "$out_dir/cleanup-sessions" ./cmd/cleanup-sessions
        measured: { wall_seconds: 0.444, peak_rss_mb: 233.472, baseline: "PASS exit 0; binary built, not executed" }
  engine:
    where: integration-qa
    commands:
      - id: postgres-ci-suite
        run: go test -race -count=1 -v ./...
        resource: postgres-test
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "UNVERIFIED: requires dedicated live PostgreSQL; deferred under review limits" }
      - id: postgres-focused
        run: go test -v ./internal/modules/identity/postgres -run TestPostgresIntegration
        resource: postgres-test
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "UNVERIFIED: requires dedicated live PostgreSQL; README alternative to full suite" }
  integration:
    where: integration-qa
    commands:
      - id: identity-smoke
        run: python3 scripts/smoke.py
        resource: identity-smoke-stack
        measured: { wall_seconds: UNVERIFIED, peak_rss_mb: UNVERIFIED, baseline: "UNVERIFIED: creates test schema and starts API; deferred under review limits" }
    manual_procedure: "## Manual and Real-Environment Testing"
heavy_resources:
  - id: postgres-test
    process_signatures: ["postgres", "postgres: checkpointer", "postgres: background writer", "docker ... postgres:18", "go test -race -count=1 -v ./... with IDENTITY_TEST_DATABASE_URL set", "go test -v ./internal/modules/identity/postgres -run TestPostgresIntegration with IDENTITY_TEST_DATABASE_URL set"]
    peak_memory_gb: UNVERIFIED
    startup_seconds: UNVERIFIED
    max_concurrent: 1
    notes: "Dedicated local golang_core_test only; schema CREATE rights required. CI provisions postgres:18; local startup command not documented. No service/container launch during this review."
  - id: identity-smoke-stack
    process_signatures: ["python3 scripts/smoke.py", "psql -X -w -qAt -v ON_ERROR_STOP=1", "goose -env=none up", "golang-core-smoke-*/api", "golang-core-smoke-*/create-user", "golang-core-smoke-*/cleanup-sessions", "go run ./cmd/api", "go run ./cmd/create-user", "go run ./cmd/cleanup-sessions"]
    peak_memory_gb: UNVERIFIED
    startup_seconds: UNVERIFIED
    max_concurrent: 1
    notes: "Includes shared postgres-test resource: serialize both resource groups globally, not one of each simultaneously. Smoke builds CLIs, allocates a loopback port, uses PTY user creation and a random schema; manual API defaults to port 8080."
```

## Commands, Prerequisites and Measurement Method

All seven fast commands ran alone once, sequentially. Every working directory was `/Volumes/Work/alvenix/projects/golang-core/backend` (use `backend/` relative to future worktrees). Exact command bodies are above, evidenced by `.github/workflows/backend.yml` (format/vet/race), README Tests identity (`go test ./...` and three build commands). Builds used `out_dir=/private/tmp/golang-core-slp-review-build`, an existing temporary output directory; future runs use the README's `out_dir=$(mktemp -d)`. No built binary was executed.

- Format prerequisites: installed `gofmt` at `/opt/homebrew/bin/gofmt` and a readable source tree. Measured invocation was `/usr/bin/time -l sh -c 'unformatted=$(gofmt -l .); if [ -n "$unformatted" ]; then printf "%s\n" "$unformatted"; exit 1; fi'`; its check is the CI command with equivalent printf quoting. No source writes (`-w` is not used).
- Vet prerequisites: Go 1.27.1, cached module dependencies and writable build cache. No database environment/service required; static analysis only.
- Unit prerequisites: same Go/dependency/cache prerequisites; explicitly **unset `IDENTITY_TEST_DATABASE_URL`**, including in shells that inherit it. Source guard in `internal/modules/identity/postgres/repository_integration_test.go:19` skips before opening a pool. Other tests use in-memory handlers/repositories, fake ping and invalid pool configuration. No database service, browser or application server is launched.
- Race prerequisites: unit prerequisites plus a supported race toolchain/platform (this host succeeded). Same CI test command, but the database variable is unset for the fast variant; CI sets it and therefore runs the engine variant. Never classify the DB-enabled invocation as fast.
- Each build prerequisite: same Go/dependency/cache prerequisites and a writable `$out_dir`. The README build commands compile individual CLI packages without running their startup/database logic.
- Go commands used `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off` to prevent tooling/dependency downloads; dependencies were already cached. `GOCACHE=/private/tmp/golang-core-slp-review-go-cache` avoided writes outside allowed roots. Database variable was removed from each Go command environment; no secret values were read or recorded.
- Go measurements used Python 3 stdlib `time.monotonic()` around `subprocess.run` and `resource.getrusage(RUSAGE_CHILDREN).ru_maxrss`, fresh Python process for each command. Darwin RSS bytes are divided by 1,000,000 for MB. RSS describes OS-reported child high-water memory, **not aggregate simultaneous memory of all descendants**. Vet first populated a fresh cache; later commands reused it. Host/process-tree total peak memory and safe feature concurrency remain UNVERIFIED; do not derive aggregate capacity from these numbers.
- Format wall time is `/usr/bin/time`'s 0.31 s; its peak RSS is UNVERIFIED because `time` failed on sandbox-denied `sysctl kern.clockrate`. This check was not repeated. Python timing was used for subsequent commands.
- Host CPU count 10 came from `os.cpu_count()`. `sysctl -n hw.memsize hw.ncpu` was denied; RAM and reserved headroom are UNVERIFIED. No heavy measurement was attempted.

## Unit Test Conventions

- Framework: Go standard `testing` from Go 1.27.1, direct `t.Fatal`/`t.Fatalf` checks and `errors.Is`/`errors.As`; no external assertion/mocking framework was observed.
- Colocated `*_test.go`, `TestXxx`, table cases and `t.Run`; fixtures use `t.Helper` and `t.Setenv`. Assertions check observable statuses, bodies, headers, expiry and error kinds.
- Reference tests: `backend/internal/config/config_test.go` (environment/default/invalid-config tables), `backend/internal/modules/identity/service_test.go` (handwritten `memoryRepo`, session lifecycle/password/context), `backend/internal/modules/identity/identityhttp/handler_test.go` (fixture, in-memory repository and Gin `httptest`), `backend/internal/app/contract_test.go` (HTTP/error/request-ID contracts), `backend/internal/platform/database/database_test.go` (invalid settings fail before connection).
- HTTP isolation uses `httptest.NewRequest`/`NewRecorder` and `ServeHTTP`; logs use byte buffers, readiness uses fake ping. Tests exercise actual Argon2 with random salts rather than substituting a hash library. Time-sensitive tests set fixture times/expiry and context; no blanket fake-time/randomness framework exists.
- Database integration lives in `backend/internal/modules/identity/postgres/repository_integration_test.go`: dedicated local `golang_core_test`, random schema, Up SQL, then schema cleanup. It does not reset public or run Down. This test is intentionally skipped in fast checks.
- Gaps: CLI process behavior, Goose tracking, real DB sessions and shutdown are verified by smoke/final QA, not by the passing fast suite. `httpapi`, `requestid` and CLIs have no colocated tests; HTTP shared behavior is partly covered via app contract tests. No new framework is proposed.

## Manual and Real-Environment Testing

These procedures come from README sections PostgreSQL local, Migration và CLI, Luồng trình duyệt và CSRF, and CI và smoke test PostgreSQL, plus `backend/scripts/smoke.py`. They were inspected, not run.

- Prerequisites/order: operator supplies an existing dedicated local PostgreSQL test database for automated QA (`golang_core_test`, schema CREATE rights); install/provisioning is outside this review. CI uses PostgreSQL 18. For automated smoke, Go, Python 3, psql and Goose 3.29.0 must already exist in PATH; README adds `backend/bin` with `export PATH="$PWD/bin:$PATH"` from `backend/`. Export `IDENTITY_TEST_DATABASE_URL` using a hidden prompt; optional `PGPASSWORD`. Never put connection secrets in command arguments or evidence.
- Automated bring-up: `python3 scripts/smoke.py` validates local test URL, creates random `core_smoke_` schema, runs Goose Up twice, builds CLIs into a temporary directory, provisions a random-password user via PTY, starts API on a temporary loopback port, checks journeys and cleans up API/schema. It does not create the database. SIGKILL/host failure can leave a schema needing operator inspection.
- README manual local-dev bring-up (separate from automated test DB): verified dedicated `golang_core_dev`, environment, Goose status/up/status, `go run ./cmd/create-user -email you@example.com`, then `go run ./cmd/api`. Configuration names: `DATABASE_URL`, optional `PGPASSWORD`, `APP_ENV`, `HTTP_ADDR`, `LOG_LEVEL`, `APP_ORIGIN`, `SESSION_TTL`, `SESSION_COOKIE_SECURE`, `DB_*`, `GOOSE_DRIVER`, `GOOSE_DBSTRING`, `GOOSE_MIGRATION_DIR`. App does not load `.env` automatically. No default credential; terminal prompts hide password. Never run Down on databases with data.
- Journeys with a reachable API and provisioned active user: health and readiness return 200; `/api/v1/auth/me` unauthenticated returns 401; same-origin login sets HttpOnly session and returns user/CSRF; `/me` returns the session user/CSRF; logout without CSRF returns 403 and retains session; valid logout returns 204 and later `/me` returns 401. README includes a Python cookie-jar terminal walkthrough without saving tokens/password in history.
- Automated smoke also verifies expired sessions are rejected, cleanup removes expired while retaining live sessions, repeated Goose Up is harmless, and SIGTERM exits 0. Preconditions and expected results are encoded in `backend/scripts/smoke.py`.
- Targets evidenced: CI Ubuntu 24.04, PostgreSQL 18 and loopback HTTP; local fast review macOS arm64. README describes same-origin browser use but does not specify browser/device versions, viewports or an implemented UI. Browser acceptance matrix is UNVERIFIED; do not invent browser E2E commands.
- Evidence: CI/script stdout PASS messages and exit status; smoke deliberately suppresses raw subprocess output to protect credentials. Permanent project capture path is undocumented. PROPOSED: operator-approved sanitized logs outside the worktree (e.g. `/tmp`), referenced in scorecards. Screenshots only for actual visual criteria with an existing capture mechanism; none is evidenced here. Startup time/memory remains UNVERIFIED.

## Tier Rules

1. Feature pipelines run only fast checks and schedule feature peers, with exactly one developer per pipeline. Unset the test DB variable for all fast test invocations. A feature peer records heavy needs as hand-offs in `slp_stage_report`.
2. Both engine (automated resource-dependent) and integration (merged-build real-environment/manual/E2E) checks run only in final QA on the merged branch. Keep all three test tiers even when a command is unavailable.
3. Every heavy resource has `max_concurrent: 1`; serialize all DB tests, smoke and manual API checks, including their shared database resource. No simultaneous heavy jobs. No heavy resource may be started indirectly by scripts/Makefiles or directly in feature pipelines. Process signatures above are identification guidance, not claims of a new runtime guard.
4. A missing prerequisite or skipped database test is blocked/UNVERIFIED verification, never evidence that a DB criterion passed. Inspect commands first; no framework installation or invented command substitutes.
5. Heavy services and measurements, workflow reload, live pipelines, Dry Run and Git mutations are outside this review. Final QA resource permissions do not authorize them during catalog review.

## Baseline and Known Issues

- Vet, regular unit tests, race unit tests and all three builds passed; no existing application failure was observed or fixed. Regular `go test` reports 7 ok packages and 5 with no tests, but does not display per-test counts; those counts are UNVERIFIED for that invocation. Race output contains 99 PASS entries (including subtests), zero FAIL and one SKIP, `TestPostgresIntegration`.
- Formatting printed no findings. The measurement wrapper returned 1 after printing time because `sysctl kern.clockrate` was denied; inner exit status was not separately captured. Treat complete wrapper success and peak RSS as UNVERIFIED, not an application failure. Do not rerun just to replace this valid same-review observation.
- Race log for this review: `/private/tmp/golang-core-slp-review-race.log` (temporary local evidence, not committed setup and not assumed available in worktrees). Numeric results above are the durable record.

## Unverified or Proposed Items

- UNVERIFIED: format peak RSS/independent inner exit status (sandbox timing failure); default test invocation per-test counts (nonverbose output); aggregate process-tree memory, host RAM/headroom and safe feature concurrency (telemetry not available). Reported RSS is not host capacity planning.
- UNVERIFIED: all engine/integration timings, peak memory and outcomes, live local PostgreSQL version/availability, Goose/psql availability, dedicated test DB rights, startup and cleanup behavior. Review prohibits starting heavy resources or installing tooling; CI/README evidence establishes commands, not a local pass.
- UNVERIFIED: browser/device acceptance matrix, broader business release criteria and durable manual evidence location are not documented. PROPOSED sanitized external log capture needs operator agreement; no new test framework is proposed.
- Setup inspection: `paseo.json` only downloads Go modules, not Go itself, psql, Goose or PostgreSQL; it has not been executed. `.worktreeinclude` uses `.env` patterns while app reads process environment; ensure intended nested-file matching/copy behavior and environment export in operator validation. No secret files were opened. Existing `.gitignore` covers backend bin/tmp and environment files; review artifacts went to `/private/tmp`. These setup files are preserved unchanged.
- Operator remaining steps: check host budget/tool prerequisites, inspect setup for network/tool needs, then run Dry Run and Validate in the panel when authorized. Dry Run creates/removes a worktree and runs setup: it is intentionally not run here. Reload role workflows only as an operator follow-up; parser/runtime validation and tool availability are not asserted by this static review.
- Before Start Run, operator must commit `.slp/`, `paseo.json`, `.worktreeinclude` and `.gitignore` as applicable so worktrees see setup files. This review performs no Git mutations and grants no commit/push authorization.
