# A03.2 Users implementation and QA hand-off

Implementation is awaiting final QA. A03.1 acceptance is human-confirmed through Lead;
no prerequisite re-audit was performed. There is no authorized implementation commit yet.
Do not pin this working tree to its unchanged HEAD or mark any acceptance criterion passed.
No Backend production file, dependency or auth protocol changed. A03.3 is not started.

## Fast evidence (2026-11-25)

Commands ran from the repository root, using existing dependencies, without application
servers, Chromium, PostgreSQL connections, migrations, bootstrap execution or installs.

- `cd admin && npm run format:check`: exit 0, all files formatted.
- `cd admin && npm run lint`: exit 0, 0 errors, 13 existing warnings in shell/identity/harness.
- `cd admin && npm run typecheck`: exit 0, source plus both browser suites/configs checked.
- `cd admin && npm run test:unit`: exit 0, 6 files / 170 tests passed, 0 failed, 0 skipped;
  includes 48 Users cases, the existing identity regressions and 3 expected-status transport cases.
- `cd admin && npm run build`: exit 0, TypeScript and Vite production build passed.
- `cd admin && python3 -m unittest discover -s scripts -p '*_test.py'`: exit 0,
  8 tests passed with subprocess/network/database/server side effects stubbed.
- `cd backend && unset IDENTITY_TEST_DATABASE_URL && go test ./...`: exit 0;
  database suites opt out. This nonverbose command does not enumerate individual skips.
- `cd backend && unset IDENTITY_TEST_DATABASE_URL && go test -race -count=1 -v ./...`:
  exit 0; 2,147 PASS, 0 FAIL, 211 SKIP test events (includes subtests). This TEST_POLICY
  fast-tier opt-out run enumerates actual skips; database tests and intentional matrix
  exclusions are not acceptance evidence. No database variable or connection was used.

Intermediate verification found a test matcher typing error, three rounds of RTL fixture/expectation
failures (9, then 2, then 1 failing test), and no production gate failures. Those issues were corrected;
the final commands above passed. The older gate tests now assert hidden/inert retention during
revalidation and still assert initial denial never mounts content.

## Criterion hand-off

C1: Users-only registry/menu, list/new/detail, required permissions, page 1/per_page 20,
q/active filtering, atomic page reset, server totals, cancellation and generation ownership
are implemented. RTL covers denied/guest request counts and abort-ignoring list/detail/assignment
responses. `tests/users.spec.ts` authors actual-route fixture loading/list/query/empty/error/detail/new
and guest/forbidden observations. QA must execute it with existing A01–A02 fixture regressions.

C2: Independent supplied-field PATCH guards, creation without active/roles fields, Unicode/byte
password validation, confirmation cancellation, pending guards, field/conflict/network/500 errors
and failed draft retention are covered in RTL. Same-identity 403 revalidation hides/inerts the
mounted route, pauses loads, removes portaled dialogs/select menus, and restores drafts without
mutation replay; denial/navigation/logout/identity/transition removes them. Passwords clear on
cancel/success and never enter persistent storage. Fixture and real lifecycle observations remain
QA work. No hard delete or password persistence exists.

C3: `management_protected` comes only from User DTO. Self email/password/status/assignment
writes are disabled; unprotected credential-authorized self-revoke captures identity generation
before dispatch. Transport requires actual 204; unexpected 200 and failures do not invalidate.
Confirmed current-generation self-revoke clears identity/permissions/CSRF/wire authority and
fences delayed `/me`; actual late old 204 cannot clear a newer login. RTL covers those cases.
Real suite authors current/other-session revocation and direct self/protected Backend denials.

C4: Current assignments (`users.roles.read`), picker (`roles.read`), replacement
(`users.roles.manage`, plus both reads to construct a complete set) are independent. All eight
permission combinations and assignment actors lacking User read are covered. Full replacement
retains assignment UUIDs absent from picker. Developer choices are excluded; self/protected are
readonly; admin choice additionally honors `roles.manage`. 403 refresh/409 retain failed drafts
without success or replay. QA must observe picker/readonly states, live replacement/readback,
stale permission denial, developer protection and last-admin rollback in Chromium.

C5: `tests/integration/users.spec.ts` contains two zero-API-mock real Chromium scenarios.
The first creates through UI, logs into two real target sessions, changes email/password with
revocation and credential rejection, deactivates/reactivates with old sessions remaining 401,
replaces roles with full readback, checks direct permission/CSRF/Origin/self/protected/developer
assignment denials, exercises a real stale-permission UI write once, and self-revokes current
and other administrator sessions. The second uses the separate protected developer actor and
sole active system-admin target so status/assignment reach 409 rather than self/protected 403;
readback and the target session prove rollback. All contexts close in finally blocks.
These scenarios are authored and typechecked, not executed acceptance evidence.

C6: Run the six Admin gates on the final merged authorized commit, configured Backend race
regressions, and real integration sequentially under TEST_POLICY (one heavy resource at a time).
Existing A01–A02 suites remain in the configured suites. Registry changes contain only Users;
no speculative Roles imports or placeholders exist. A future started A03.3 must confirm
`rolesRoutes: AppRoute[]` and `rolesMenuItems: MenuItem[]`, append each once and validate the
actual merged build. Do not claim combined/full-A03 completion or open A04 from this card.

## QA commands and resource cleanup

After repository-specific commit authorization and an explicitly verified commit, QA owns:

1. Repeat the five Admin fast gates above on that commit.
2. `cd backend && go test -race -count=1 -v ./...` with the operator-approved dedicated
   `IDENTITY_TEST_DATABASE_URL` configured, following all TEST_POLICY prerequisites.
3. `cd admin && npm run test:smoke` (the sixth Admin gate, includes `tests/users.spec.ts`).
4. `cd admin && npm run test:integration` (includes existing real A02 session suite).

The developer did not execute any of these heavy commands. Missing tools/browser/approved
DB inputs, skipped or unobserved scenarios remain Blocked, never pass. QA does not install
prerequisites or create a PostgreSQL server/database/role to make these commands pass.

The integration runner validates numeric loopback/operator/database/schema ownership and
migrations before synchronizing full RBAC with the existing bootstrap in the random run schema.
It then creates independent run-owned management actors, preserves the original category actor
and role with zero initial grants, and uses conflict-safe category catalog inserts. This is not
dev/prod bootstrap. Browser credentials are only memory/env; real traces/screenshots/video stay
off. The Python unit suite executes no real bootstrap or resources.

Preserve sanitized test counts and runner cleanup evidence. Stop/wait only owned process groups
before dropping the verified owned schema. A failed cleanup is nonzero and must retain its
generated orphan schema/PID report for inspection; never kill unrelated processes. Pin separate
scorecard rows `a03-2-admin-users-role-assignment-f6230c.C1` through `.C6` to the authorized
verified commit and include configured skip counts and cleanup results. No resource cleanup
claim from stubbed Python tests substitutes for actual QA cleanup evidence.
