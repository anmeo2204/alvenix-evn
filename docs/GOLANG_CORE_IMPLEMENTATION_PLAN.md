# golang-core — Modular Application Core (API-only)

**Status:** Approved architecture direction; implementation pending repository audit  
**Target:** `backend/` (Go + Gin + pgx + PostgreSQL + Goose), `admin/` (React + Lumi), `website/` (separate frontend)  
**Audience:** Paseo Supervisor / Lead / Developer / QA  
**Principle:** Adopt Laravel's backend developer experience and proven conventions, not Laravel's runtime architecture.

## 0. Non-negotiable architecture decisions

1. `backend/` exposes APIs only. No server-rendered HTML, templates, SPA build pipeline, UI components, or frontend asset serving as a backend responsibility. JSON is the default response format; binary/download/stream responses are permitted where needed.
2. `admin/` and `website/` are separate frontend applications; both may consume the backend API. `admin/` uses Lumi. Frontend changes are **out of scope** for the backend roadmap unless explicitly approved.
3. Preserve Go + Gin, PostgreSQL via `pgx`, Goose migrations, existing `identity` module, `slog`, and established HTTP response/error contracts. Avoid ORM replacement, hidden magic, service locators, reflection-based dependency injection, and speculative abstraction.
4. Reuse existing implementation and naming. The proposed folder names in this document are **conceptual**, not instructions to rename or move existing files.
5. Implement vertical slices with explicit dependencies, `context.Context`, bounded resource usage, parameterized SQL, testable interfaces only at genuine boundaries, and consistent errors.
6. No Git commit/push/merge, destructive migration, production operation, dependency addition, or cross-module refactor without explicit approval. Report proposed changes first.
7. Every task starts with repo inspection and a gap report. If functionality already exists, validate it instead of duplicating it.

## 1. Repository baseline and acceptance gate — P00

### Objective
Establish the actual code state, especially the previous Paseo task connecting `admin/` to `identity` (`login → me → logout`) using native `fetch` and a `/api` development proxy. **Do not assume this task was completed.**

### Inspection
- Confirm current branch, clean/dirty working tree, relevant commits, actual folders, Go module and dependencies.
- Locate `identity` handlers/routes, cookie/session and CSRF rules, existing login/me/logout endpoint contracts.
- Locate `admin/` API client, proxy configuration, auth state, protected routes, logout behavior.
- Locate database/migration setup, `httpapi`, `apperror`, config, logging, test harness and documentation.
- Identify existing module registration/DI, validation, pagination, authorization, queue, cache, storage and CLI patterns.

### Deliverable
A concise inventory table: **capability | implemented | evidence path | verified by | gap | recommendation**. List changes to existing files and any conflicts with this roadmap. No code changes during P00.

### Exit criteria
- Distinguish `verified`, `present but untested`, `missing`, and `unknown`.
- Record exact test/build commands and results; report blockers honestly.
- Present an adjusted implementation order; wait for approval before P01.

## 2. Delivery rules for every Paseo card

Each card must state: business goal; current repo evidence; in-scope/out-of-scope; API contracts (if relevant); database changes (if any); security and performance constraints; test cases; rollback/compatibility considerations; acceptance criteria; exact changed files; and unresolved decisions.

Execution workflow: inspect → propose minimal design → implement smallest coherent slice → run targeted tests → report diff, test results, and follow-ups. Never turn an audit card into an implementation card without approval.

### Cross-cutting quality gates
- Existing API response/error format remains backward compatible unless explicitly approved.
- Use `context.Context` for database and I/O calls; timeouts/cancellation at appropriate boundaries.
- No SQL string concatenation with untrusted input; use allowlists for sort columns and directions.
- Database transactions are explicit; do not hold transactions across network I/O.
- No secrets, passwords, session tokens or sensitive request bodies in logs.
- Avoid unnecessary external dependencies; justify any new dependency by maintenance and operational cost.
- Unit tests and targeted HTTP/integration tests cover success, validation errors, auth failures, and edge cases.
- `go fmt`, `go vet`, `go test` and frontend typecheck/build only when relevant; record exact commands and failures.
- Avoid changing `admin/` or `website/` unless a separate card explicitly requests it.

## 3. Phase 1 — API foundation and module conventions

### P01 — Module boundaries, composition and registration
**Laravel inspiration:** Service Providers / modular application structure.  
**Goal:** Standardize a module's HTTP registration, service construction, repository dependencies, and integration into app startup without a dynamic IoC container.

**Scope:** Inspect existing `identity` wiring; define a minimal convention for new modules. Prefer explicit constructors and a single composition root. Module business logic must not depend on `gin.Context`; only transport adapters should. Preserve existing folder layout unless a real issue is demonstrated. Show one small reference module or adapt an existing pattern; do not scaffold multiple hypothetical modules.

**Acceptance:** New module can register routes, receive dependencies, be tested in isolation, and be disabled/not mounted without breaking other modules. No circular imports, global mutable service registry or reflection DI. Existing identity tests still pass.

### P02 — Request binding and validation
**Laravel inspiration:** Form Request.  
**Goal:** Reusable request decoding, field validation, and stable field-level errors.

**Scope:** Typed DTOs per endpoint, strict/consistent JSON binding rules, basic validation (required, length, format, range, enum), cross-field/domain validation at service level, standardized errors through existing `httpapi`/`apperror`. Decide how unknown JSON fields and malformed payloads are handled based on existing contract. Avoid global rules that break existing clients.

**Acceptance:** Invalid payloads return stable 4xx JSON and field details without leaking internals; handler stays thin; tests cover missing, invalid, malformed, and boundary inputs.

### P03 — API query conventions
**Laravel inspiration:** pagination, filters, sorting, API Resources.  
**Goal:** Consistent list endpoint behavior across CRM/CMS modules.

**Scope:** Define page/per_page or cursor strategy based on expected access patterns; bounded page size; deterministic ordering; allowlisted filters/sort fields; consistent pagination metadata; response DTOs separate from persistence structs. Reuse current response envelope. Do not build a generic query DSL.

**Acceptance:** A sample list endpoint demonstrates stable order, invalid query handling, no SQL injection path, predictable metadata and query performance. Document how to choose offset vs cursor for large tables.

### P04 — Transaction and database conventions
**Laravel inspiration:** DB transactions and repository discipline.  
**Goal:** Reliable multi-write business operations using pgx.

**Scope:** Define how services pass pgx pool/transaction capabilities, commit/rollback behavior, transaction boundaries, error translation (not-found, unique conflict, foreign key conflict), cancellation and integration test strategy. Reuse current pgx pool and Goose migrations.

**Acceptance:** Integration test verifies rollback on failure and commit on success; no nested transaction magic; no new ORM; SQL remains parameterized.

## 4. Phase 2 — Identity and authorization

### P05 — Identity contract hardening (not rewriting identity)
**Laravel inspiration:** authentication middleware / Sanctum-like session patterns.  
**Goal:** Validate and document current session authentication for API clients.

**Scope:** Audit existing `login`, `me`, `logout`; cookie flags (`HttpOnly`, `Secure` under HTTPS, `SameSite`, path/domain), session expiry/rotation, CSRF handling, rate limiting, credentialed requests, proxy `/api`, and error responses. Avoid inventing endpoints or replacing the session design. Verify cross-origin deployment implications separately from same-origin dev proxy.

**Acceptance:** Integration tests for login → me → logout; unauthenticated access; CSRF-sensitive requests; expired/invalid sessions; no secret leaks. Confirm admin integration only if P00 found the implementation; otherwise create a separate frontend card.

### P06 — Authorization policies and RBAC
**Laravel inspiration:** Gates / Policies.  
**Goal:** Enforce who may perform actions on which resources.

**Scope:** Start with a concrete permission naming convention (`resource.action`) and service-level authorization boundaries. Distinguish authentication, coarse route permissions and resource ownership/tenant checks. Propose roles/permissions schema only after identifying actual CRM/CMS use cases. Deny by default. Avoid prematurely introducing multi-tenancy or a universal policy DSL.

**Acceptance:** Tests show authorized, forbidden, unauthenticated and resource-specific denial; authorization is enforced server-side, independent of hidden frontend buttons; no cross-module permission bypass.

## 5. Phase 3 — Operational capabilities

### P07 — File storage abstraction
**Laravel inspiration:** Storage facade (concept only).  
**Goal:** Support attachments/media for CRM/CMS without tying business modules to local filesystem paths.

**Scope:** Minimal storage interface with local implementation first if needed; upload size/type validation, safe generated keys, metadata ownership, download authorization, deletion semantics and future object storage compatibility. Do not implement image editing or UI media library in this phase.

**Acceptance:** Tests for upload, retrieval, denied access, invalid type/size, path traversal and cleanup; documented deployment persistence requirements.

### P08 — Audit trail
**Laravel inspiration:** activity/audit logging patterns.  
**Goal:** Trace security-sensitive and business-critical mutations.

**Scope:** Actor, action, resource, timestamp, correlation/request ID, safe metadata, immutable append semantics where feasible. Define audit events per actual module, retention/privacy constraints and failure policy. Avoid logging secrets and full payloads.

**Acceptance:** Create/update/delete or permission changes emit useful audit records; tests verify actor attribution and sensitive-data redaction; audit failures follow an explicitly documented policy.

### P09 — Background jobs and queue
**Laravel inspiration:** Jobs / Queue workers.  
**Goal:** Run slow/retriable tasks outside HTTP requests.

**Scope:** First gather real workloads (email, import/export, reporting). Evaluate PostgreSQL-backed queue vs an external broker using throughput, reliability and operations. If PostgreSQL-backed: durable job table, claim/lease semantics, idempotency, retries with backoff, max attempts, dead-letter/failure visibility, worker shutdown and monitoring. No Redis dependency by default. Consider transactional outbox where DB commit + enqueue atomicity is required.

**Acceptance:** Demonstrate job completion, retry, duplicate-delivery safety, worker crash recovery, cancellation/shutdown and failed-job visibility. State at-least-once delivery semantics explicitly.

### P10 — Scheduler
**Laravel inspiration:** Task Scheduling.  
**Goal:** Schedule recurring cleanup and maintenance without duplicate execution.

**Scope:** Prefer existing OS scheduler/deployment scheduler where sufficient. If app-managed scheduling is justified, document single-instance vs multi-instance coordination, locking, time zones and missed-run behavior. Reuse existing `cleanup-sessions` command where appropriate.

**Acceptance:** Task can run predictably and is observable; duplicate execution protection matches deployment topology.

### P11 — Cache
**Laravel inspiration:** Cache abstraction.  
**Goal:** Cache measured hotspots, not add infrastructure speculatively.

**Scope:** Identify actual query/compute hotspots first; choose in-process vs shared cache according to multi-instance behavior and invalidation needs. Explicit TTL, keys, serialization, stampede strategy and invalidation. Do not cache authorization decisions without a safe invalidation model.

**Acceptance:** Measurable improvement in an identified workload, correct stale-data behavior and tests for expiration/invalidation.

### P12 — Mail and notifications
**Laravel inspiration:** Mail / Notifications.  
**Goal:** Deliver transactional messages through backend services.

**Scope:** Provider interface, templates as message content (not web page rendering), job integration, retries, delivery logging, suppression/idempotency and configuration. Start with one concrete use case and provider. Do not build omnichannel notification framework in advance.

**Acceptance:** Mock/provider tests for success/failure, no credentials in logs, retries and deduplication where required.

### P13 — Events and listeners
**Laravel inspiration:** Events / Listeners.  
**Goal:** Decouple real cross-module side effects while preserving clear business transactions.

**Scope:** Introduce typed application events only when at least two independent consumers justify them. Distinguish in-process events from durable async events. Avoid hidden event chains for core invariants; use outbox if durable cross-boundary delivery is required.

**Acceptance:** Event ownership, ordering expectations, error propagation and delivery guarantees documented and tested.

## 6. Phase 4 — Developer experience

### P14 — CLI and maintenance commands
**Laravel inspiration:** Artisan.  
**Goal:** Consistent operational entry points.

**Scope:** Consolidate conventions around existing create-user and cleanup-sessions commands, migrations and seed data; common config/logging/error/exit-code handling. Keep CLI minimal; avoid building a command framework without a need.

**Acceptance:** Commands documented with invocation, safe defaults, non-zero failures, idempotency expectations and production safeguards.

### P15 — Module scaffolding (deferred)
**Laravel inspiration:** make:* generators.  
**Goal:** Reduce repeated boilerplate only after conventions are proven.

**Prerequisite:** At least 2–3 real business modules implemented and reviewed.  
**Scope:** Optional small generator for module skeleton/tests/routes, never a generic CRUD engine that hides SQL and business rules.

**Acceptance:** Generated code matches existing conventions, compiles and needs no broad manual cleanup.

## 7. Suggested sequence and dependencies

| Wave | Cards | Dependency | Outcome |
|---|---|---|---|
| Audit | P00 | None | Verified baseline and implementation gap list |
| Foundation | P01 → P02 → P03 → P04 | P00; order may be adjusted based on existing code | Stable conventions for new API modules |
| Security | P05 → P06 | P00; P06 benefits from P01/P02 | Verified sessions and enforceable permissions |
| CRM/CMS baseline | P07 → P08 | Real module use cases | Safe files and mutation audit |
| Operations | P09 → P10 | Real background workloads | Durable asynchronous processing |
| Optimization | P11 | Profiling evidence | Measured caching benefit |
| Integrations | P12 → P13 | Concrete business use cases | Reliable messages and decoupled effects |
| DX | P14 → P15 | Proven patterns; P15 after 2–3 modules | Consistent CLI and optional generator |

**Important:** These are candidate cards, not a requirement to implement all cards. After P00, remove or narrow any card already covered by the repo. Keep one card focused on one coherent capability; do not auto-create all cards or auto-start a wave.

## 8. API-only compatibility with admin and website

- Maintain versioned API routes using existing conventions (e.g. `/api/v1`).
- Both frontends must use documented contracts; backend must not import frontend code.
- Authentication mode (cookie/session vs other) must be explicit for each client, with CSRF/CORS/origin handling appropriate to deployment. Do not introduce JWT merely because the backend is API-only.
- Separate public endpoints from authenticated admin endpoints through routes and policies, not through duplicate business implementations.
- Generate OpenAPI documentation only if a real maintenance or frontend integration need is established; avoid adding generators without agreement.

## 9. Explicit non-goals

- No Blade, Livewire, Inertia, SSR, HTML view rendering, SPA asset hosting or frontend UI implementation in Go.
- No Eloquent clone, Active Record, reflection DI container, facades or global service locator.
- No mandatory Redis, Kafka, RabbitMQ, microservices or distributed architecture.
- No speculative multi-tenant platform, plugin marketplace, generic workflow engine or all-purpose CRUD generator.
- No rewriting identity, response contracts or existing modules without an identified defect and approval.

## 10. Paseo Supervisor — kickoff prompt (copy/paste)

You are working on the `golang-core` repository. The approved architecture is **Modular Application Core, API-only**. Read this implementation plan and inspect the actual repository before proposing any code changes.

**First task: P00 only — repository baseline and gap audit.**

1. Verify current branch and working-tree state; inspect `backend/`, `admin/`, `website/` and existing docs.
2. Verify the previous Paseo task status: native `fetch` API client in `admin/`, `/api` proxy, and `login → me → logout` against existing `identity` session API. Do not assume completion.
3. Inventory existing Go foundations: Gin, pgx, Goose, identity, HTTP contracts, validation, module wiring, permissions, jobs, cache, storage and CLI.
4. Return a compact evidence-based gap matrix, relevant file paths, exact checks run and pass/fail/unknown status.
5. Compare findings to P01–P15, mark each as existing/partial/missing/deferred, and recommend the **single next smallest implementation card**.
6. **Do not edit files, install dependencies, create cards automatically, start a run, or commit/push.** Wait for explicit approval.

Respect current conventions and avoid redesigning the repository. Keep `backend/` API-only; `admin/` and `website/` remain separate frontend applications.

## 11. Paseo implementation-card template

**Card:** PXX — [capability]  
**Evidence:** [repo paths and observed gaps from P00]  
**Goal:** [one measurable backend outcome]  
**In scope:** [minimal coherent changes]  
**Out of scope:** [adjacent work explicitly excluded]  
**Contracts:** [routes, JSON schema, errors, permissions, migration if any]  
**Security/performance:** [limits, authorization, SQL safety, timeouts, operational impact]  
**Acceptance tests:** [happy path, failure path, regression, integration if needed]  
**Approval gates:** [dependency additions, schema changes, Git operations, production actions]  
**Report:** [files changed, tests executed, results, unresolved issues]

## 12. Completion definition

This roadmap is **not** considered complete when all abstractions exist. It is successful when actual CRM/CMS features can be delivered quickly through independent, testable API modules with stable contracts, secure authorization, reliable database operations, low operational overhead, and minimal duplication. Measure developer effort and maintenance complexity as well as runtime performance.
