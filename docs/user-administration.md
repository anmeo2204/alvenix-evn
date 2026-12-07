# User administration API (A03.1)

All paths below use `/api/v1`, the existing success/error envelopes, server request IDs,
`Cache-Control: no-store`, HttpOnly session cookies and the existing Origin/CSRF middleware.
Authentication and permission checks precede ID/body field validation. PATCH first requires
at least one relevant write permission, then checks every supplied field's permission before
validating its ID or values. A malformed JSON document cannot supply a field set.

| Method/path | Permission | Result |
| --- | --- | --- |
| GET `/users` | `users.read` | 200 `{items: User[], pagination: {page,per_page,total,total_pages}}` |
| GET `/users/:id` | `users.read` | 200 User |
| POST `/users` | `users.manage` | email/password; 201 active User without roles |
| PATCH `/users/:id` | email: `users.credentials.manage`; active: `users.manage` | at least one field; both require both permissions, atomically; 200 User |
| PUT `/users/:id/password` | `users.credentials.manage` | password; 204 |
| DELETE `/users/:id/sessions` | `users.credentials.manage` | revoke all sessions; 204, even when none exist |

User has exactly `id`, `email`, `active`, `created_at`, `updated_at`,
`management_protected`. Timestamps are UTC RFC3339. Protection is computed from current
case-insensitive developer membership. No assignments, permissions, hashes or sessions appear
in this DTO. Login/me retains its existing two-field user. `users.read` does not grant
`users.roles.read`. User bodies cannot assign roles/permissions/protection/hash; unknown keys
are ignored and never persisted. PATCH accepts only email/active, never a password.

List defaults: page=1, per_page=20 (1..100); page must be a positive signed-64-bit integer.
`active` is exactly `true` or `false`, absent means all. `q` is trimmed and matches a literal,
case-insensitive email substring (`%`, `_`, backslash have no wildcard meaning) or exact full
UUID. Sort is always created_at DESC, id DESC. Invalid/repeated/unknown query fields return
400 with field details; no clamping. Empty totals have total_pages=0 and items=[]; overflow
pages preserve totals and return []. Items and total share a read snapshot.

Email uses the existing normalization and validation. Passwords are never normalized/truncated:
minimum 15 Unicode characters, maximum 128 UTF-8 bytes. Administrators deliver credentials
outside the system; passwords never appear in responses or logs. No public registration,
reset/email delivery, hard delete or forced first-login password change is introduced.

Actual email changes, password replacement, deactivation and every explicit revoke increment
internal auth_generation and delete all target sessions in the same transaction. Unchanged
normalized email does not revoke. Reactivation preserves generation and cannot revive sessions.
Explicit revoke preserves all public fields/timestamps. Self email/password/status/role changes
are forbidden; self-revoke requires credentials permission and an unprotected target, revokes
the current session, and makes its next request 401.

Developer membership protects every user-management write and assignment replacement, including
no-op assignments, developer actors and mixed-case legacy non-system developer roles. The
role itself cannot be created/renamed-to/edited/deleted/assigned/removed through management APIs.
Developer all-catalog authorization still applies to ordinary targets. Custom roles cannot be
granted roles.manage, users.roles.manage, users.manage or users.credentials.manage; users.read
is grantable. Existing system/self/held-role and assigned-role restrictions remain enforced.

Writers use READ COMMITTED: system-admin role FOR UPDATE first; distinct actor/target users
FOR UPDATE in UUID order; remaining roles in UUID order; sessions last. Shared persistence
helpers revalidate actor active status, exact principal session ownership/expiry using current
time after waits, live permissions and developer target membership. Ordinary logout linearizes
against that session check. No pool-based authorization runs inside a writer transaction.
Status and assignment changes share a post-write active-system-admin invariant and rollback
when none remain; developer never counts. Missing serialization row returns sanitized 409 and
writes nothing, without implicit bootstrap. Password hashing stays outside transaction locks.

Login captures generation with the credential before Argon2. Session insertion holds the user
FOR SHARE and requires active plus matching generation before insert/previous-token deletion;
the response uses the fresh locked email.
A mismatch yields the existing sanitized 401 without a cookie. Thus a login either commits
before a revoker and is deleted, or observes the changed generation and cannot insert a session.
Generation overflow fails closed and rolls back.

Errors: 400 VALIDATION_ERROR with field details; 401 invalid session/credential; 403 missing
permission/self/protected target; 404 authorized missing resource; 409 normalized-email conflict,
last-admin/assigned-role/configuration conflict; 500 sanitized persistence failure. Failures roll
back field, generation, assignment and session changes together.

## Deployment and verification

Apply forward migration `20261125000100_auth_generation.sql` using the existing explicit
migration procedure before starting the new application. API startup neither migrates nor
bootstraps. Coordinate bootstrap/seed as maintenance with **all management writers quiesced**;
retain admin-first system-role ordering. Explicitly run the existing `rbac-bootstrap` CLI per
[RBAC deployment instructions](rbac.md) to synchronize the new permissions into the admin
matrix. Existing logged-in admins see them on their next `/auth/me` after bootstrap. Editor,
viewer and custom-role grants remain unchanged. Never infer deployment bootstrap from this
feature's tests; no dev/prod bootstrap was run.

Feature checks follow [testing](testing.md) with IDENTITY_TEST_DATABASE_URL unset. Required PostgreSQL
suite authorship is in `rbac/postgres/administration_integration_test.go`: verified-login barriers,
row-lock/commit ordering and rollback; status/status, status/assignment and assignment/assignment;
actor role/permission/status/session loss, developer target protection and held/assigned races.
Query tracers and pg_blocking_pids observe actual waits; no sleeps provide concurrency evidence.
Configured PostgreSQL race, Chromium fixture, real integration and smoke remain sequential final
QA hand-offs. Database opt-out skips are not acceptance passes. Final criterion evidence must
be pinned to an explicitly authorized verified commit; this feature makes no screen/full-A03 claim.
