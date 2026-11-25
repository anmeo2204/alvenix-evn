# A03.3 Roles and permission catalog handoff

Feature implementation only; rendered and database acceptance remain **unverified** until combined QA cycle 2. No Git writes, Backend production changes, tooling installation, servers, Chromium or PostgreSQL runs were made by this feature stage. Keep the roadmap unchanged and stop before A04.

## Production registration dependency

The separately assigned integrator must import/spread `rolesRoutes` from `admin/src/features/roles/registration.tsx` once after existing Users routes in `admin/src/routes.tsx`, and `rolesMenuItems` once after Home/Users in `admin/src/data/menu.ts`. This feature deliberately leaves both registries untouched. Exports register `/roles` and `/permissions`, both requiring `roles.read`; menu keys/labels/paths are `roles`/Roles/`/roles` and `permissions`/Permissions/`/permissions`. English nav keys exist.

Before grading, verify `/users`, `/users/new`, `/users/:id`, `/roles`, `/permissions` exactly once and Home/Users/Roles/Permissions preserved. The fixture visits production App routes; the real harness consumes only the production route registry and filtered production menu (excluding its existing Home link). Missing wiring fails these authored browser scenarios. No local feature registration is substituted.

## Feature behavior and fast coverage

`admin/src/features/roles/` contains the local API, pages, registration and local load/error helpers. Calls reuse the accepted cookie/CSRF client with permission context, no pagination or role-detail GET, and actual204 required for delete. Backend role ordering/IDs/system flags and complete permission arrays are preserved. Metadata PATCH contains changed fields only. The catalog is read-only.

Roles read/manage and own-assignment read are independent. Only verified `users.roles.read` permits own-assignment lookup. Known held IDs disable permission editing; unknown status permits the Backend verdict and retains the draft on denial. System and case-insensitive developer roles are read-only regardless of actor. All four protected permission additions are disabled. Complete selections include visibly marked values absent from the catalog. Confirmation freezes the full replacement, additions/removals and empty set; identity/navigation/authority transitions fence results and remove portals. Mutations are never retried/replayed. A successful permission write uses shared `auth.refresh`; a verification error remains distinct from write failure.

Colocated RTL/API tests cover exact paths/verbs/bodies/CSRF/204, [] replacement, read/manage matrices, independent assignment reads, readonly and held roles, Backend ordering, empty/read error/manual retry, abort-ignoring stale loads, identity/navigation/authority changes, stale confirmations/completions, create validation/pending duplicate submission, changed-only PATCH, complete absent values, confirmation cancel, retained400/403/409/500/network metadata and permission drafts, and successful write followed by failed refresh. Existing Users/A01–A02 tests are preserved.

## Authored browser evidence (not executed)

- `admin/tests/roles.spec.ts`: actual production guest/empty states, custom create/rename/delete lifecycle, routes/menu and read-only catalog; retained conflict, full empty replacement/removal/cancel; same-identity403 draft retention; forbidden content/portal removal.
- `admin/tests/integration/roles.spec.ts`: no API interception. Dedicated actors exercise UI custom-role create/edit/delete; permission replacement; assignment to an existing target session; next `/me`, direct Backend authority and refresh-driven UI grant/revoke without relogin or session revocation; direct denied roles/catalog reads; assigned-delete409 and held-PUT403 with unchanged readback; system and mixed-case non-system developer PATCH/PUT/DELETE403 for ordinary manager and developer actors; developer name create/rename refusal409; each protected permission addition400 with unchanged readback. Actual developer `/me` permissions are compared with the live catalog. Cleanup restores manager assignments, unassigns target, deletes test custom IDs and closes contexts; runner owns final schema teardown even on assertion failure.

## Single real gate, two independent phases

QA-approved revised brief: questions `81f97e31-7422-44d0-bda1-a547c92600f9`, `6ebc9726-85da-475d-bd6f-94e64cb8b9a5`, `85376c8c-d1ee-45de-a7db-97c3b2ea8837`. Source estimate: existing session+Users19 logins, Roles3, versus process-local20/15-minute Backend limiter. These are source estimates, not observed counts.

`cd admin && npm run test:integration` discovers the full configured suite with Playwright `--list --reporter=json`, retaining its projects/settings. An explicit nonempty/disjoint/exhaustive file partition selects unchanged `session.spec.ts` + `users.spec.ts` first, then `roles.spec.ts`. Unknown/missing/overlapping files or zero tests fail. Each phase creates a fresh schema/API/web and repeats all approved tool/database/account/loopback/server/client/port/CREATE, ownership/search_path, migrations and listener preflight. Stop/wait owned processes and confirm owned-schema deletion before starting the next phase. No limiter changes, IP spoofing, time changes, sleeps to evade limits, session transfer or concurrent stack phases.

The unchanged session+Users phase has its original fixtures. Only the Roles phase adds `ADMIN_ROLES_MANAGER/TARGET/DEVELOPER` accounts. Manager holds exactly one legacy fixture role with `roles.read`, `roles.manage`, `users.roles.read`, `users.roles.manage`; this raw test mapping is **not** an API grant. Developer holds the original shared developer role updated exactly once to `DeVeLoPeR`, `is_system=false`. Target starts unassigned. Readbacks assert original Users IDs/assignment sets and system-admin identity/flag unchanged, one developer role, two initial active system-admin holders, no Roles actor admin assignments and category zero grants. The real tests separately assert normal protected-permission API400 denials.

Each phase prints configured/selected files, discovered tests, observed pass/fail/skip/unexecuted/unobserved/error counts, exit and cleanup status. Missing/invalid reports mark their test counts unobserved (not passed or presumed unexecuted). JSON execution reports must match configured test identifiers/files exactly. Required skips, zero/missing tests, preflight/report/cleanup failures return nonzero. An earlier failure stops the gate and labels the later phase blocked/unexecuted; it cannot be overwritten. Aggregate results include both phases. Report artifacts live only in the owned temporary directory, without stored browser traces/screenshots/credentials. Stubbed stdlib runner tests exercise partition/discovery, serialization, report zero/skip rejection, failure propagation, invariant readbacks and owned cleanup; these are not database evidence.

## Inherited direct Backend coverage

No Backend files were changed. `backend/internal/modules/rbac/management/service_test.go`: `TestSystemRolesAreImmutable`, `TestReplaceRolePermissionsStatefulRules`, `TestDeveloperProtectionAndNewProtectedPermissions` cover direct service restrictions including developer protection and protected management permissions. `backend/internal/app/management_authz_test.go` covers real-router Auth/CSRF/Origin/permission ordering, role contract/CRUD/replacement and system protections. `backend/internal/app/management_security_test.go` includes `TestManagementEscalationSystemRolesInAnyCase`, `TestManagementEscalationHeldRolePermissionsInAnyCase`, `TestManagementEscalationManagePermissionsNeverReachACustomRole`, `TestManagementEscalationNoSystemRoleNameForCustomRoles` and fail-closed/sanitization tests. Memory repositories do not substitute for configured PostgreSQL or the new direct live browser-spec requests.

## Final QA execution and evidence

On the actual integrated commit, run five Admin fast gates and stubbed runner tests, then serialize configured Backend `cd backend && go test -race -count=1 -v ./...`, identity smoke `cd backend && python3 scripts/smoke.py`, fixture `cd admin && npm run test:smoke`, and the single two-phase real gate `cd admin && npm run test:integration` under TEST_POLICY. Max one heavy resource per host. Provisioned dependencies/Chromium/OS libraries/Python/Go/psql/Goose/lsof and approved dedicated `golang_core_test` with explicit matching `ADMIN_INTEGRATION_DB_USER` are required; obtain the URL privately. Do not install tools or create databases/roles. Missing prerequisites, skipped/unexecuted real tests or failed cleanup are Blocked/nonzero, never a fixture substitute.

Record exits, pass/fail/skip counts and phase cleanup at the same pinned integrated commit, with exact scorecard rows `a03-3-admin-roles-permission-catalog-fd0322.C1` through `.C6`. Branch fast checks are not full acceptance. Retain sanitized evidence and failure artifacts according to existing policy; inspect only owned resources if cleanup fails. Supervisor updates Completed only after full A03 acceptance/merge.

## Feature-stage fast results

Working changes are based on `a51c5c4f878a80c96b102b3828221cc5bd1f0c6f`; no feature commit was created. Final checks from the repository root:

- `cd admin && npm run format:check`: exit0.
- `cd admin && npm run lint`: exit0; 0 errors, 13 existing warnings, none in the Roles feature.
- `cd admin && npm run typecheck`: exit0.
- `cd admin && npm run test:unit`: exit0; 7 files, 200 passed, 0 failed/skipped (30 additive Roles tests; original170 retained).
- `cd admin && npm run build`: exit0.
- `cd admin && python3 -m unittest discover -s scripts -p '*_test.py'`: exit0; 22 passed, 0 failures/skips; all effects stubbed.
- `cd backend && unset IDENTITY_TEST_DATABASE_URL && go test ./...`: exit0; 28 ok packages, 5 packages without tests; nonverbose output does not supply individual test counts.
- `cd backend && unset IDENTITY_TEST_DATABASE_URL && go test -race -count=1 -v ./...`: exit0; 492 top-level PASS records, 109 top-level SKIP records, 0 FAIL; including nested records, 2147 PASS and 211 SKIP. Every skip reports the missing dedicated database URL; none is PostgreSQL acceptance evidence.

Final sanitized Admin gate logs and Backend race output are under `/tmp/a03-3-admin-{format,lint,typecheck,unit,build}.log` and `/tmp/a03-3-backend-race.log` in this workspace host (temporary, not commit-pinned QA evidence). Earlier type/test failures were corrected before these final passes. The three new fixture tests and one new real test are authored/typechecked only; no browser discovery, Chromium, configured database, smoke or real stack was executed here. Both real phases and combined C1–C6 acceptance remain pending QA.
