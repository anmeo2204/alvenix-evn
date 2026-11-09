# Business Context

Record confirmed goals, users, domain terminology and business constraints here.
Link existing product documentation; leave unknowns explicit instead of inventing requirements.

## Confirmed repository context (2026-11-09)
- `README.md` describes a Go/Gin API foundation with health/readiness and identity login, current-user and logout; administrative user provisioning and expired-session cleanup are CLI operations.
- No public registration or admin/RBAC is implemented. Browser clients use the same origin, HttpOnly opaque session cookies and synchronizer CSRF tokens. These are documented current scope, not new product requirements.
- Product audience, broader roadmap and release acceptance beyond README journeys are UNVERIFIED: no product spec is present.
