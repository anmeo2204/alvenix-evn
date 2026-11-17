# Engineering Rules

Follow existing project rules and patterns in the code being changed.
If ENGINEERING_STANDARDS.md exists beside this file, read its applicable rules too; this file does not replace them.
Link coding conventions and architecture boundaries here. Test commands and tiers remain in TEST_POLICY.md.

## Existing backend conventions (reviewed 2026-11-13)
- Follow `README.md` for response envelopes, sanitized errors/logging, same-origin session/CSRF behavior and migration operations; use existing `internal/platform/httpapi` and shared application errors rather than duplicating handlers.
- Keep identity service/repository contracts independent of Gin; wire adapters at the composition root. Match the current code and `context/ARCHITECTURE.md`.
- App configuration comes from process environment, not automatic `.env` loading. Never copy credential/token values into docs, reports or commands.
- Follow `backend/migrations/README.md`: no automatic API migrations and no Down against dev or any database with data. Tests needing a database use a dedicated local `golang_core_test`, never dev/production. The only Down exception (decision D8): the RBAC integration test (`internal/modules/rbac/postgres`) runs the RBAC migration's Down and Up inside its own random schema in the permitted `golang_core_test`, then drops that schema; it never creates or drops a database.
- Formatting/vet/test/build commands and current baselines are in TEST_POLICY.md, evidenced by `.github/workflows/backend.yml`, README and existing tests.

## Admin shell conventions (2026-11-13)
- Follow `admin/AGENTS.md` and `admin/README.md`. Use components, layout and tokens already in `admin/src`. Do not import the external Lumi template or copy its demo pages.
- The shell is not the API. When a brief includes a screen that calls the backend, use the cookie, CSRF and `/api/v1` contract in `docs/baseline.md`. `admin/src/lib/api.ts` is still the template bearer client.
- From `admin/`, the documented non-writing checks are `npm run format:check`, `npm run lint` and `npm run build`. `npm run format` rewrites files. `npm run dev` and `npm run preview` start a server and are not feature-pipeline checks. No unit or browser test script exists in `admin/package.json`.
