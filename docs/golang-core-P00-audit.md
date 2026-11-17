# P00: Repository Baseline & Gap Audit

- **Repo:** `golang-core`, branch `master` @ `163957e`
- **Thời điểm:** 2026-11-14
- **Phạm vi:** chỉ đọc repo và chạy kiểm tra. Không sửa code, không thêm dependency, không tạo card, không commit/push.
- **Tài liệu đối chiếu:** `docs/GOLANG_CORE_IMPLEMENTATION_PLAN.md`

Trạng thái kiểm chứng dùng theo mục 1 của plan: `verified`, `present but untested`, `missing`, `unknown`.

## Kết luận

- Task "fetch" API client và login → me → logout đã được merge vào `master` (`980323c`).
- Backend đang có nền HTTP, database, identity và CLI.
- P06–P15 chưa có gì, vì chưa có module nghiệp vụ nào cần đến.
- Hạng mục code tiếp theo cần bạn chọn một entity nghiệp vụ thật (mục 7).

## 1. Trạng thái repository

| Mục | Kết quả |
|---|---|
| Branch | `master`, working tree sạch, **đi trước `origin/master` 3 commit** (chưa push), nên CI chưa chạy trên 3 commit này |
| Commit liên quan | `83f357c` (admin cookie/CSRF client), merge `980323c`, merge QA `163957e`, `895cb76` (thêm plan) |
| Branch `kanban/*` | Cả 3 branch đều không còn commit nào ngoài `master` |
| Thư mục | `backend/`, `admin/`, `docs/`, `.github/workflows/backend.yml`. **Không có `website/`** |
| Go module | `golang-core/backend`, go 1.27.1 |
| Dependency trực tiếp | gin 1.12.0, pgx/v5 5.12.0, validator/v10 10.30.1, x/crypto 0.48.0, x/term 0.40.0. Không có ORM, JWT hay Redis |
| Migration | `backend/migrations/20261109000100_identity.sql` (Goose) |

## 2. Lệnh đã chạy và kết quả

| Lệnh | Thư mục | Kết quả |
|---|---|---|
| `gofmt -l .` | `backend/` | Không có file nào lệch format |
| `go vet ./...` | `backend/` | Pass |
| `go test -count=1 ./...` | `backend/` | Pass 7 package: app, config, identity, identityhttp, identity/postgres, database, apperror |
| `go build ./cmd/...` (vào thư mục tạm) | `backend/` | Build được `api`, `create-user`, `cleanup-sessions` |
| `go test -v ./internal/modules/identity/postgres` | `backend/` | `TestPostgresIntegration` **SKIP** vì không có `IDENTITY_TEST_DATABASE_URL` |
| `python3 scripts/smoke.py` | `backend/` | **Không chạy**, cùng lý do |
| `npx tsc -p tsconfig.app.json --noEmit` | `admin/` | Pass |
| `npx eslint .` | `admin/` | 0 lỗi, 8 cảnh báo `react-refresh/only-export-components` |

Không chạy `npm run build` vì lệnh này ghi vào `admin/dist/`.

## 3. Task fetch client và login → me → logout

Card Kanbanly `a9c85e59` ("API client và Auth v1 cho React admin"): trạng thái Done, pipeline `admin-auth-v1` ở trạng thái `integrated`, code đã lên `master` tại `980323c`. Các tiêu chí C1–C10 trên card vẫn ở trạng thái `ungraded`. Scorecard QA thuộc run trước, công cụ SLP của run hiện tại không đọc được.

| Thành phần | Bằng chứng | Kiểm chứng bằng | Trạng thái |
|---|---|---|---|
| Client `fetch`: base `/api/v1`, `credentials: 'same-origin'`, trả `data`, 204 → `undefined`, `ApiError` đủ trường, abort tách khỏi lỗi mạng | `admin/src/lib/api/client.ts`, `errors.ts` | đọc code, `tsc` | verified |
| Không còn Bearer, `VITE_API_BASE_URL`, import `lumi-fe-core`. `localStorage` chỉ dùng cho layout/skin | grep `admin/src`, `LayoutContext.tsx` | grep | verified |
| Không thêm dependency | `admin/package.json` không đổi kể từ `07232d8` | `git diff` | verified |
| Proxy `/api` giữ path và Origin | `admin/vite.config.ts` (`changeOrigin: false`, `API_PROXY_TARGET`), `Makefile` (`APP_ORIGIN=http://localhost:5173` hoặc origin Tailscale) | đọc code | verified |
| Auth state và guard: gọi `/me` khi load, state trong memory, chưa đăng nhập về `/auth/login`, sign out | `features/identity/AuthProvider.tsx`, `RequireAuth.tsx`, `useSignOut.ts`; `App.tsx`, `routes.tsx`, `layout/ProfileMenu.tsx`, `layout/SidebarUserCard.tsx` | đọc code | verified (code) |
| Backend login/me/logout, CSRF, Origin, rate limit | `identityhttp/handler.go:34-36`; `TestLoginMeLogout`, `TestCSRFAndOrigin`, `TestFixationAndRateLimit` | `go test` (test double) | verified |
| Chạy thật với PostgreSQL qua proxy (C4, C5 của card) | Không có bằng chứng trong run này | none | **unknown** |
| Kiểm tra trên màn hình (C6–C9 của card) | Repo không có headless browser suite | none | **unknown**, cần kiểm tra trên màn hình |

## 4. Inventory backend

| Capability | Đã có? | Bằng chứng | Kiểm chứng bằng | Gap | Đề xuất |
|---|---|---|---|---|---|
| Envelope, error mapping, request ID, recovery | có | `internal/platform/httpapi/*`, `internal/shared/apperror`, `internal/shared/requestid` | `app/contract_test.go` | Không có | Giữ nguyên |
| Binding/validation | có | `httpapi/binding.go` `BindJSON` | `TestJSONBinding` | Field lạ trong JSON bị bỏ qua (không bật `DisallowUnknownFields`). Chưa có quy ước validation ở tầng service | Bạn quyết định có chặn field lạ không |
| Module wiring | có một phần | `cmd/api/main.go`; `app.NewRouter(..., auth *identityhttp.Handler)` với guard `!= nil`; `docs/extending.md` | `routes_test.go` | Mới chỉ có identity áp dụng. Mỗi module mới phải thêm một tham số vào `NewRouter` và sửa 4 chỗ gọi trong test | Chứng minh bằng module thật thứ hai |
| Transaction | có một phần | `identity/postgres/repository.go:34` (`pool.Begin`) | integration test (bị skip) | Chưa có quy ước chung, chưa dịch lỗi unique/foreign key thành conflict | Làm cùng module đầu tiên |
| Pagination/filter/sort | chưa có | grep không thấy | none | Chưa có list endpoint nào | Làm cùng module đầu tiên |
| Authorization/RBAC | chưa có | Docs ghi cố ý chưa làm | none | Không có | Chờ use case thật |
| Storage, audit, queue, cache, mail, events | chưa có | grep không thấy. Rate limiter login là in-memory, không phải cache | none | Không có | Chờ workload thật |
| CLI | có một phần | `cmd/create-user`, `cmd/cleanup-sessions` | build | Không có seed, không có scheduler | Chưa cần làm |
| Config/logging | có | `internal/config`, `log/slog` trong `cmd/api` | `config` tests | Không có | Giữ nguyên |
| CI | có | `.github/workflows/backend.yml`: fmt, vet, `test -race` với PostgreSQL 18, smoke | chưa chạy trên `163957e` | Không kiểm tra `admin/` | Push để CI chạy |

## 5. Đối chiếu P01–P15

| Card | Phân loại | Ghi chú |
|---|---|---|
| P01 Module boundaries | có một phần | Quy ước có trong docs và identity. Chưa có module thứ hai để chứng minh quy ước dùng được |
| P02 Binding/validation | đã có | Thu hẹp thành quyết định có chặn field lạ hay không. Đổi việc này ảnh hưởng client đang dùng nên cần duyệt |
| P03 Query conventions | chưa có | Cần một list endpoint thật |
| P04 Transaction conventions | có một phần | Làm cùng module đầu tiên có thao tác ghi nhiều bảng |
| P05 Identity hardening | gần như đã có | Unit/HTTP test, integration test và smoke đã có. Chỉ thiếu bằng chứng chạy với PostgreSQL thật. Đổi thành việc kiểm chứng, không viết code |
| P06 RBAC | chưa có, chưa cần | Cần use case CRM/CMS cụ thể |
| P07 Storage | chưa cần | Chờ use case |
| P08 Audit | chưa cần | Chờ use case |
| P09 Queue | chưa cần | Chờ workload thật |
| P10 Scheduler | chưa cần | Có thể dùng cron của OS gọi `cleanup-sessions` |
| P11 Cache | chưa cần | Chưa có số đo hotspot |
| P12 Mail | chưa cần | Chờ use case |
| P13 Events | chưa cần | Chưa có hai consumer độc lập |
| P14 CLI | có một phần | Chưa cần làm riêng |
| P15 Scaffolding | chưa cần | Cần 2–3 module thật trước |

## 6. Chỗ lệch giữa plan và repo

- Plan nhắc tới `website/`, nhưng repo không có thư mục này.
- Plan đặt P05 ở phase sau. Thực tế phần lớn P05 đã xong, chỉ thiếu bằng chứng chạy với PostgreSQL thật.
- Plan để P01, P03, P04 thành các card riêng. Repo chưa có module nghiệp vụ nào để chứng minh những quy ước này. Làm riêng từng card dễ tạo ra abstraction khi chưa có ai dùng, điều mà mục 0 và mục 9 của plan đã cấm.

## 7. Đề xuất

### Thứ tự đã điều chỉnh

1. Kiểm chứng baseline (không sửa code).
2. Module nghiệp vụ đầu tiên, gộp P01, P03 và P04.
3. P06, khi đã có use case phân quyền.
4. Các card còn lại theo nhu cầu thật.

### Bước 1. Kiểm chứng baseline

Có hai cách để chuyển các mục `unknown` ở mục 3 sang `verified`:

- Push 3 commit để CI chạy integration test và smoke. Việc này cần bạn tự làm hoặc cho phép rõ ràng.
- Export `IDENTITY_TEST_DATABASE_URL` trỏ tới `golang_core_test` (dùng prompt ẩn), rồi từ `backend/` chạy:

  ```sh
  go test -v ./internal/modules/identity/postgres -run TestPostgresIntegration
  python3 scripts/smoke.py
  ```

Ngoài ra, bạn cần tự kiểm tra trên màn hình các bước C6–C9 của card admin.

### Bước 2. Card code nhỏ nhất tiếp theo

Module nghiệp vụ đầu tiên, gồm create, get và list có pagination, theo đúng `docs/extending.md`. Module này kiểm chứng trên code thật:

- P01: nối dây module thứ hai.
- P03: list có allowlist sort và page có giới hạn.
- P04: dịch lỗi unique thành 409.

Card chỉ làm backend, không làm RBAC, không sửa `admin/`.

### Bạn cần quyết định

1. Entity đầu tiên là gì? Ví dụ `customers` như trong docs, hoặc một entity CMS.
2. List endpoint dùng offset (`page`/`per_page`) hay cursor?
3. Có chặn field lạ trong JSON không? Mặc định giữ nguyên như hiện tại.
