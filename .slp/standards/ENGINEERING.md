# Engineering Rules

Follow existing project rules and patterns in the code being changed.
If ENGINEERING_STANDARDS.md exists beside this file, read its applicable rules too; this file does not replace them.
Link coding conventions and architecture boundaries here. Test commands and tiers remain in TEST_POLICY.md.

## Existing backend conventions (2026-11-09)
- Follow `README.md` for response envelopes, sanitized errors/logging, same-origin session/CSRF behavior and migration operations; use existing `internal/platform/httpapi` and shared application errors rather than duplicating handlers.
- Keep identity service/repository contracts independent of Gin; wire adapters at the composition root. Match the current code and `context/ARCHITECTURE.md`.
- App configuration comes from process environment, not automatic `.env` loading. Never copy credential/token values into docs, reports or commands.
- Follow `backend/migrations/README.md`: no automatic API migrations and no Down against a database with data. Tests needing a database use a dedicated local `golang_core_test`, never dev/production.
- Formatting/vet/test/build commands and current baselines are in TEST_POLICY.md, evidenced by `.github/workflows/backend.yml`, README and existing tests.
