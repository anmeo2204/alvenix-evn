# UAT-04 — Backend Login Security Review

**Ngày:** 2026-12-04  
**Baseline:** `c6ebdf7bab25cb9424adf516c52488f371a93061` (golang-security skill installed)  
**Model:** Direct Agent trên Paseo + PSS (không SLP Orchestrator)  
**Phạm vi:** Phân tích chỉ-đọc chức năng đăng nhập Backend — không sửa application source, không cài công cụ, không tạo worktree/sub-agent.

**Hạng mục tập trung:** input validation, SQL injection, password hashing, session cookie, CSRF, rate limiting, authentication bypass.

---

## Verdict

**Không có bằng chứng authentication bypass hay SQL injection trên luồng login.**  
Login khớp hợp đồng cookie session + Origin/CSRF + Argon2id + query parameterized. Còn **2 finding High** (entropy fail-open; credential seed yếu/hardcoded) và **2 finding Medium** (rate limit in-process; IP quota sau reverse proxy).

---

## 1. Phạm vi và nguồn đối chiếu

| Mục | Giá trị |
| --- | --- |
| Project root | `/Volumes/Work/alvenix/projects/golang-core` |
| Code dưới review | `backend/internal/modules/identity/**`, `identityhttp/**`, `postgres/repository.go`, `seeders/user.go`, `cmd/db-seed`, `internal/app/routes.go`, `internal/config/config.go`, `cmd/api` timeouts |
| Hợp đồng | `docs/baseline.md`, `docs/identity.md`, `docs/http.md`, `docs/user-administration.md` |
| Skill procedural | `.agents/skills/golang-security` (v1.2.2) |
| `.agents/rules/`, `.agents/knowledge/` | Trống — không có rule path bổ sung / xung đột |
| Sub-agent `review-security` | Không chạy (yêu cầu phiên: không sub-agent/worktree) |

**Ghi chú contract vs skill:** ví dụ JWT trong `golang-security/references/architecture.md` **không** ghi đè `docs/baseline.md` (session cookie, không JWT).

---

## 2. Findings (có bằng chứng source)

| Severity | Location | Finding |
| --- | --- | --- |
| High | `backend/internal/modules/identity/service.go:162-166` | `randomToken()` gọi `crypto/rand.Read` nhưng **bỏ qua lỗi**. Session token và CSRF dùng hàm này khi login. Nếu `Read` fail, buffer zero vẫn được encode → token yếu/đoán được. `HashPassword` kiểm tra lỗi `rand.Read` đúng cách (`password.go:45-47`). |
| High | `backend/seeders/user.go:12-15`, `cmd/db-seed/main.go` | Admin seed `admin@alvenix.vn` / `[REDACTED]` (**8 ký tự**, dưới ngưỡng 15 của contract) hardcode trong repo; `HashSeedPassword` bỏ qua min-length; login vẫn verify hash này. `db-seed` không chặn `APP_ENV=production`. |
| Medium | `identityhttp/limiter.go`, `handler.go:38,55-70`; `docs/identity.md` | Rate limit login **in-memory, một process**, capacity 10k, reset khi restart. Multi-instance → mỗi process một quota. Hết capacity → từ chối key mới. Contract đã ghi nhận. |
| Medium | `handler.go:55` + `routes.go:48`; `docs/identity.md` | IP key dùng `c.RemoteIP()` với `SetTrustedProxies(nil)` (đúng — không tin `X-Forwarded-For`). Sau reverse proxy không forward client IP, mọi user chung một IP quota → 429 chéo / IP limit yếu; vẫn còn email limit 5/15 phút. |

---

## 3. Đối chiếu hạng mục

### 3.1 Input validation — đạt contract

- Body ≤ 16 KiB (`MaxBytesReader`); JSON một value; `email`/`password` required (`handler.go`, `httpapi/binding.go`).
- Email: normalize + ASCII / `mail.ParseAddress` / max 254; email invalid → cùng 401 như sai mật khẩu (chống enumeration).
- Password login: không truncate; oversized/non-UTF8 không match; tạo user vẫn ≥15 rune / ≤128 byte.

### 3.2 SQL injection — không finding

- `UserByEmail`, `ReplaceSession`, `SessionByHash` dùng placeholder `$1…` (`postgres/repository.go`). Không nối chuỗi SQL từ input login.

### 3.3 Password hashing — đạt contract (trừ seed)

- Argon2id `m=19MiB,t=2,p=1`, salt 16, key 32, PHC, `ConstantTimeCompare`.
- Dummy hash khi user missing; inactive/sai pass → cùng 401; tối đa 4 Argon2 đồng thời.
- Chưa rehash khi login — đúng `docs/identity.md`, không phải bypass.

### 3.4 Session cookie — đạt contract

- Tên `golang_core_session`; `HttpOnly`; `Path=/`; không `Domain`; `SameSite=Lax`; `Secure` theo config; production bắt buộc secure + HTTPS `APP_ORIGIN`.
- Token 32 byte → base64url 43 ký tự; DB chỉ lưu SHA-256; login rotate + xóa token cũ trong transaction; JSON không lộ raw session token.

### 3.5 CSRF / Origin — đạt contract

- Login: `Origin` (hoặc Referer chỉ khi Origin vắng) khớp `APP_ORIGIN`; từ chối `null` / Host / forwarded giả.
- Logout và mutation: CSRF 43-byte + `subtle.ConstantTimeCompare`, rồi Origin; thiếu CSRF → 403, session giữ.
- Không JWT; không lưu session token ở `localStorage`.

### 3.6 Rate limiting — có control, residual Medium

- Cửa sổ 15 phút: 20/IP + 5/email (đã normalize), kể cả lần thành công; `429 RATE_LIMITED` + `Retry-After`; email key = SHA-256 trong memory.
- Residual: in-process / multi-instance và IP sau proxy (mục Findings).

### 3.7 Authentication bypass — không bằng chứng

- `Authenticate`: độ dài/encoding token chặt; hết hạn / user inactive → 401.
- Revoke / đổi password / đổi email / deactivate: `auth_generation++` và `DELETE FROM sessions` cùng transaction; login fence generation lúc `ReplaceSession`.
- Không lấy identity từ header client; `TrustedProxies` nil.

---

## 4. HTTP timeouts (bối cảnh DoS)

`cmd/api/main.go`: `ReadHeaderTimeout=5s`, `ReadTimeout=15s`, `WriteTimeout=15s`, `IdleTimeout=60s` — khớp checklist rate-limit/DoS của skill (không nâng thành finding riêng cho login).

---

## 5. Skills và tài liệu tham chiếu đã dùng

### Skills

| Path | Vai trò trong review |
| --- | --- |
| `.agents/skills/golang-security/SKILL.md` | Skill chính — audit/review Go security |
| `.agents/skills/golang-security/references/checklist.md` | Checklist theo domain |
| `.agents/skills/golang-security/references/cookies.md` | Cookie flags |
| `.agents/skills/golang-security/references/cryptography.md` | Argon2 / `crypto/rand` |
| `.agents/skills/golang-security/references/injection.md` | SQL parameterized |
| `.agents/skills/golang-security/references/architecture.md` | Rate limit / anti-pattern (JWT examples bị hợp đồng project thắng) |
| `.agents/skills/golang-security/references/secrets.md` | Hardcoded credentials |
| `.agents/skills/golang-security/references/network.md` | Timing / session context |
| `~/.agents/skills/review-security/SKILL.md` | Đã đọc; **không chạy** sub-agent theo ràng buộc phiên |

### Tài liệu project

| Path | Vai trò |
| --- | --- |
| `AGENTS.md` | Quy trình đọc docs/skills |
| `docs/README.md` | Mục lục |
| `docs/baseline.md` | Hợp đồng session cookie / không JWT |
| `docs/identity.md` | Cookie, CSRF, Argon2, rate limit |
| `docs/http.md` | Route login/me/logout |
| `docs/user-administration.md` | `auth_generation` / revoke session fencing |

---

## 6. Khuyến nghị tiếp theo (không thực hiện trong UAT-04)

1. Kiểm tra lỗi `crypto/rand.Read` trong `randomToken()` (và UUID `CreateUser` nếu cùng pattern) — fail closed.
2. Xử lý credential seed: đổi mật khẩu ≥15, không hardcode production-usable secret, và/hoặc chặn `db-seed` khi `APP_ENV=production`.
3. Rate limit: shared store (Redis/DB) nếu chạy multi-instance; làm rõ trusted-proxy / real client IP khi deploy sau reverse proxy, không mở `TrustedProxies` một cách thiếu kiểm soát.

---

**Kết luận UAT-04:** Review login hoàn tất trên baseline đã cài `golang-security`. Không phát hiện bypass/SQLi; ưu tiên remediation hai finding High trước khi coi defense-in-depth login là đủ cho môi trường production-facing.
