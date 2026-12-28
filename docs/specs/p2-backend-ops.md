# Spec P2: củng cố backend vận hành (WL-FD41)

Mục tiêu: starter fork được, deploy được, tin được. Không làm: FTS, approval workflow, email/notification, multi-tenant, audit module, admin CMS UI. Spec này là kế hoạch của card; sau khi giao, hợp đồng thật nằm ở `docs/*.md` và spec này được xóa hoặc rút gọn.

## Giả định đã chốt (đổi thì báo lại)

- Cấu hình mới chỉ qua biến môi trường, có mặc định an toàn, validate ở `config.Load`.
- Restore xóa mềm và purge **dùng lại permission `content.delete`**, không thêm permission vào catalog (tránh bắt buộc chạy lại `rbac-bootstrap` vì catalog đổi).
- Route restore xóa mềm khác route `POST /:id/restore` đang có (archived → draft).
- Rate limit `/public/*` là in-memory, một process, giống limiter login. Không dùng Redis.
- Session cleanup chạy bằng worker nhẹ trong `cmd/api` (bật mặc định), cron mẫu là phương án thay thế trong doc.

## Hạng mục

### 1. Rate limit `/public/*`
- Middleware ở `internal/platform/httpapi` (hoặc package con), gắn cho `/api/v1/public/contents*` và `/api/v1/public/media/*`. Khóa theo `c.ClientIP()`. Tái dùng mã cửa sổ cố định của `identityhttp/limiter.go` (chuyển sang chỗ dùng chung, không viết cái thứ hai).
- Env: `PUBLIC_RATE_LIMIT` (số request mỗi cửa sổ mỗi IP, mặc định 120, `0` = tắt), cửa sổ cố định 1 phút. Giới hạn số entry, có sweep như limiter login.
- Vượt ngưỡng: 429 `RATE_LIMITED`, message `Too many requests`, header `Retry-After`, `Cache-Control: no-store`. Envelope theo `docs/http.md`.
- Chỉ method GET/HEAD được tính; 405 vẫn giữ nguyên hành vi hiện tại. `/health` và `/ready` không bị giới hạn.
- Media delivery: gồm `GET /public/media/:id/file` và `/variants/:variant`. Giới hạn theo request, không theo byte.

### 2. Trusted proxy allowlist
- Env `TRUSTED_PROXIES`: danh sách CIDR/IP phân tách dấu phẩy, mặc định rỗng (giữ `SetTrustedProxies(nil)` như hiện tại). Parse lỗi thì `config.Load` thất bại (fail closed).
- `NewRouter` gọi `SetTrustedProxies(cfg.TrustedProxies)`; thêm `RemoteIPHeaders` chỉ `X-Forwarded-For`. `APP_ORIGIN` vẫn không đọc từ `Host`/`X-Forwarded-*`.
- Cập nhật `docs/identity.md` (bỏ câu "server không có danh sách trusted proxy") và `docs/architecture.md` nếu liên quan. Rate limit login hưởng IP thật.
- Test: có/không có proxy tin cậy, header giả từ nguồn không tin cậy bị bỏ qua, XFF nhiều hop.

### 3. Content soft-delete: restore / purge / list deleted
- Route mới (Admin, `Auth()` + `CSRF()` cho mutation, `content.delete`):
  - `POST /api/v1/contents/:id/undelete` → 200 trả content đã khôi phục (đặt `deleted_at = NULL`, giữ nguyên `status`, `scheduled_at`, `published_at`; `updated_at = now()`). Chưa xóa hoặc không có → 404.
  - `DELETE /api/v1/contents/:id/purge` → 204, xóa vĩnh viễn chỉ khi `deleted_at IS NOT NULL`. Bản ghi chưa xóa mềm → 404. Còn media tham chiếu (`content_id ... ON DELETE RESTRICT`) → 409 `CONFLICT`, không đổi dòng. Liên kết category/tag cascade.
  - `GET /api/v1/contents/deleted` (phân trang như list, sort theo `deleted_at desc`) cần `content.delete`. Response có `deleted_at` ở một DTO riêng; DTO `Content` thường vẫn không lộ `deleted_at`.
- Bản ghi `scheduled` đã quá hạn được khôi phục: worker sẽ đăng ở chu kỳ kế tiếp (ghi rõ trong doc). Slug của dòng đã xóa vẫn bị giữ cho tới khi purge (hợp đồng hiện tại), sau purge slug được dùng lại.
- Không cần migration (cột `deleted_at` có sẵn). Nếu thêm index cho list deleted thì qua migration Goose mới, có Down.
- Layer: `content.Repository` thêm `Undelete`, `Purge`, `ListDeleted`; service dịch sentinel; HTTP trong `contenthttp`; SQL tham số hóa `$n`.
- Cập nhật `docs/content.md`: bỏ câu "Chưa có hoàn tác xóa mềm, xóa vĩnh viễn, xem bản ghi đã xóa", thêm bảng route, lỗi, phân quyền, mục test. Cập nhật `docs/baseline.md` và `docs/rbac.md` (ma trận route).

### 4. Session cleanup định kỳ
- Worker trong `cmd/api` (`identity` hoặc package worker cạnh `ScheduledPublisher`): gọi `service.CleanupSessions` mỗi `SESSION_CLEANUP_INTERVAL` (mặc định `1h`, `0` = tắt, tối thiểu 1 phút), chạy một lượt ngay khi start, có `Shutdown(ctx)` như các worker khác, lỗi log an toàn (không log nội dung lỗi nhạy cảm) và chu kỳ sau vẫn chạy.
- Giữ `cmd/cleanup-sessions` làm đường thủ công/cron. Doc vận hành nêu cron mẫu (`0 * * * * cd backend && ./cleanup-sessions`) cho ai tắt worker hoặc chạy nhiều instance (xóa là idempotent, an toàn khi nhiều instance cùng chạy).
- Cập nhật `docs/identity.md` (dòng "không có scheduler"), `docs/architecture.md` (mục worker).

### 5. Argon2 rehash-on-login
- Thêm hàm `NeedsRehash(encoded) bool` ở `identity/password.go` so tham số PHC (m, t, p, version, độ dài key) với hằng hiện hành.
- Trong `Service.Login`, sau khi verify thành công, user active, và `NeedsRehash`: hash lại password và cập nhật `password_hash` qua method repository mới (`UpdatePasswordHash(ctx, userID, oldHash, newHash)` với điều kiện `WHERE password_hash = oldHash` để không đè khi đổi password đồng thời; không đổi `auth_generation`, không thu hồi session).
- Lỗi rehash/ghi không làm login thất bại: log `warn` cố định, login vẫn tiếp tục. Giữ hash slot của Argon2 (không vượt giới hạn 4 lượt đồng thời).
- Không rehash khi sai password, user inactive, hoặc hash hỏng.
- Test: hash tham số cũ được nâng cấp và login lần sau dùng hash mới; hash hiện hành không ghi; ghi lỗi vẫn login được; điều kiện `oldHash` (đua đổi password). Cập nhật `docs/identity.md` (bỏ "Chưa tự rehash").

### 6. Làm sạch wiring `cmd/api`
- Dùng một `contentpg`, `mediapg`, `identitypg`, `taxonomypg` instance mỗi loại (hiện `mediapg.New(pool)`, `identitypg.New(pool)`, `taxonomypg.New(pool)` được tạo lặp).
- Shutdown rõ ràng: gom các worker (publisher, image worker, session cleanup) vào một danh sách `backgroundWorker` truyền cho `shutdown`, bỏ cờ `publisherStopped` và defer thứ hai; log theo tên worker. Giữ ngữ nghĩa: chung một giới hạn 10 giây, exit code 0 chỉ khi mọi thành phần dừng đúng hạn, pool đóng sau cùng.
- Cập nhật `cmd/api/shutdown_test.go` cho signature mới. Không đổi hành vi HTTP.

### 7. Checklist deploy trong docs
- Mục mới trong README gốc (và liên kết từ `docs/README.md`, `docs/baseline.md`): thứ tự `goose -env=none up` → `go run ./cmd/rbac-bootstrap -admin-email ...` → khởi động API → `go run ./cmd/recover-media -limit 100` (định kỳ). Kèm: biến môi trường production bắt buộc (`APP_ENV=production`, `APP_ORIGIN` HTTPS, `SESSION_COOKIE_SECURE`), biến mới (`TRUSTED_PROXIES`, `PUBLIC_RATE_LIMIT`, `SESSION_CLEANUP_INTERVAL`), health/ready, rollback (không chạy Down trên dữ liệu thật), cron mẫu cho `recover-media` và `cleanup-sessions`.
- Cập nhật `backend/.env.example` với biến mới.

## Acceptance criteria

1. Route `/api/v1/public/contents*` và `/api/v1/public/media/*` trả 429 `RATE_LIMITED` kèm `Retry-After` khi vượt `PUBLIC_RATE_LIMIT`; test dùng router thật và đồng hồ giả, không cần database.
2. `TRUSTED_PROXIES` rỗng bỏ qua `X-Forwarded-For`; đặt đúng CIDR thì rate limit tính theo IP client thật; giá trị sai làm start thất bại. Có test.
3. Content đã xóa mềm khôi phục được qua `POST /contents/:id/undelete`; purge chỉ áp dụng cho bản ghi đã xóa mềm và trả 409 khi còn media tham chiếu; có route list deleted. Hợp đồng nằm trong `docs/content.md`.
4. `cmd/api` chạy worker dọn session định kỳ, tắt được qua env, dừng sạch khi shutdown; `cmd/cleanup-sessions` vẫn dùng được; doc vận hành có cron mẫu.
5. Login nâng cấp hash Argon2 có tham số cũ lên tham số hiện hành, không làm login thất bại khi ghi lỗi, không đè password đổi đồng thời.
6. `cmd/api` không còn tạo repository lặp; mọi worker dừng qua một đường shutdown chung, exit code đúng.
7. README gốc có checklist deploy `goose up` → `rbac-bootstrap` → API → `recover-media`; `.env.example` cập nhật.
8. Tài liệu `docs/identity.md`, `content.md`, `rbac.md`, `architecture.md`, `baseline.md`, `http.md` (nếu đổi mã lỗi) khớp hành vi mới.
9. Kiểm thử tầng fast xanh (`docs/testing.md`): `gofmt -l .`, `go vet ./...`, `unset IDENTITY_TEST_DATABASE_URL && go test ./...`, build mọi `cmd/*`. Test cần database (undelete/purge SQL, rehash update) viết sẵn, tự skip khi thiếu `IDENTITY_TEST_DATABASE_URL`, chạy ở tầng engine khi QA yêu cầu.

## Thứ tự gợi ý (theo ROI, độc lập nhau)

1 → 2 → 4 → 6 (chung wiring worker) → 3 → 5 → 7 (cuối, tổng hợp env và doc).

## Rủi ro và điểm lưu ý

- Rate limit in-memory không chia sẻ giữa nhiều instance và reset khi restart (ghi trong doc).
- Purge là không hoàn tác; chỉ chạy được trên bản ghi đã xóa mềm và dưới `content.delete`. Nếu cần quyền tách riêng thì thêm permission mới kèm `rbac-bootstrap` (ngoài phạm vi P2).
- Rehash ghi DB trong request login: giữ tải Argon2 trong giới hạn hash slot hiện có.
