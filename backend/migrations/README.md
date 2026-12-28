# SQL migrations

Bảy migration hiện có:

- `20261109000100_identity.sql`: bảng `users`/`sessions` cho opaque-session identity.
- `20261114000100_content.sql`: bảng `contents` (Content v1).
- `20261117000100_content_soft_delete.sql`: cột `deleted_at` cho soft delete (Content v2). Down bỏ cột và làm mất trạng thái xóa mềm. Hợp đồng route nằm ở [docs/content.md](../../docs/content.md).
- `20261117100100_rbac.sql`: bốn bảng RBAC `roles`, `permissions`, `user_roles`, `role_permissions` (chỉ schema, không seed). Permission do CLI `cmd/permission-sync` đăng ký (role `developer` do seed hoặc `-grant-developer` tạo), xem README gốc. Down xóa bốn bảng theo thứ tự phụ thuộc và làm mất mọi role, permission và phép gán.
- `20261118000100_taxonomy.sql`: bốn bảng `categories`, `tags`, `content_categories`, `content_tags` (Taxonomy, chỉ schema; hợp đồng route nằm ở [docs/taxonomy.md](../../docs/taxonomy.md)). Down xóa bốn bảng theo thứ tự phụ thuộc, không đụng `contents`. Thứ tự khi deploy là bắt buộc: `goose up` rồi `go run ./cmd/permission-sync` (đăng ký permission còn thiếu, gồm `content.publish`), xem README gốc; chạy trên production cần được phê duyệt trước.
- `20261119000100_content_lifecycle.sql`: vòng đời 4 trạng thái cho Content (`draft`, `scheduled`, `published`, `archived`). Up mở rộng `contents_status_check` lên bốn giá trị, thêm hai cột `scheduled_at` và `published_at` (`timestamptz NULL`), backfill `published_at = updated_at` cho dòng `published`, thêm `contents_lifecycle_check` (`scheduled_at` khác NULL khi và chỉ khi `status = 'scheduled'`, `published_at` khác NULL khi và chỉ khi `status = 'published'`) và partial index `contents_scheduled_at_idx (scheduled_at, id) WHERE status = 'scheduled' AND deleted_at IS NULL` cho worker. Sáu route chuyển trạng thái của Admin API và worker đăng theo lịch trong process API (`FOR UPDATE SKIP LOCKED`, dùng index này) dùng schema này; hai route đọc công khai dùng `contents_slug_key` sẵn có, không có migration nào khác trong P08 ([docs/content.md](../../docs/content.md)). **Down làm mất thông tin vòng đời**: dòng `scheduled` và `archived` thành `draft`, mất lịch hẹn, trạng thái lưu trữ và thời điểm publish (`published_at`), rồi bỏ hai cột và khôi phục CHECK hai giá trị. Chỉ chạy Down trong schema ngẫu nhiên của test.
- `20261127000100_taxonomy_split_manage_permissions.sql`, `20261127000200_media_folder_permissions.sql`: tách `categories.manage`, `tags.manage`, `media.manage` thành quyền theo thao tác; role đang giữ quyền gộp nhận đủ quyền mới. Down gộp lại.

- `20261120000100_media.sql`: năm bảng metadata `media_folders`, `media`, `media_variants`, `media_jobs`, `content_media`. UUID độc lập với `(storage_backend, original_key)`; Media mặc định `private`, trạng thái `uploading`. FK tham chiếu dùng RESTRICT; variant duy nhất theo Media/key, một featured/content và một job queued/running theo Media/type. Index hỗ trợ Media chưa xóa, job đến hạn và tra cứu tham chiếu ngược. `safe_error_code` tối đa 64 ký tự, `safe_error_message` tối đa 500: bên ghi chỉ được đưa nội dung đã lọc, không credential, stack trace hay exception payload thô. Không có API/storage/worker trong migration này. Down xóa toàn bộ metadata Media; không chạy trên database có dữ liệu.

Thứ tự P09.1: áp dụng Up P00–P08 trước Media Up, rồi chủ động chạy `go run ./cmd/permission-sync` để đăng ký các quyền mới. Bảy quyền Media là `media.read/upload/update/delete/restore/publish/manage`; `developer` chỉ được bypass với quyền thuộc catalog, role tùy chỉnh nhận quyền qua API. API không tự đăng ký permission. Production cần phê duyệt vận hành như README gốc.

QA: `TestIntegrationMediaSchema` trong `internal/modules/rbac/postgres` dùng guard local `golang_core_test`, schema ngẫu nhiên và chỉ Up; so sánh dữ liệu cũ trước/sau Media, kiểm tra CHECK/UNIQUE/FK và bootstrap. Chạy `go test -v ./... -run TestIntegrationMediaSchema` với `IDENTITY_TEST_DATABASE_URL` do QA cấp; không chạy Down. Feature checks để biến này unset.

API không tự chạy migration. Không chạy Down trên database dev hoặc database có dữ liệu.

Down chỉ chạy trong test integration, và chỉ trong schema ngẫu nhiên do chính test tạo bên trong `golang_core_test` đã được cấp phép; test drop schema đó khi xong và không tạo hay drop database. Các package làm việc này: Content (`internal/modules/content/postgres`: Down của `20261114000100_content.sql`, `20261117000100_content_soft_delete.sql` và `20261119000100_content_lifecycle.sql`), RBAC (`internal/modules/rbac/postgres`: `20261117100100_rbac.sql`) và Taxonomy (`internal/modules/taxonomy/postgres`: `20261118000100_taxonomy.sql`), mỗi test rồi Up lại. Test identity, test E2E ở `internal/app` và smoke chỉ chạy Up.

Từ `backend/`, sau khi export environment theo README gốc:

```sh
goose -env=none create meaningful_schema_change sql
# Viết SQL thật cho -- +goose Up và -- +goose Down trước khi chạy:
goose -env=none up
goose -env=none status
```

`GOOSE_MIGRATION_DIR=./migrations`. Goose quản lý bảng version riêng khi
chạy migration. API không tự chạy Goose. Không ghi credential trong SQL.

Seeder không nằm trong thư mục này và không ghi vào `goose_db_version`. `goose up` không đổ dữ liệu. Sau khi migration đã chạy, từ `backend/`:

```sh
go run ./cmd/db-seed
```

Lệnh đó tương đương `php artisan db:seed`: `DatabaseSeeder` gọi `RoleSeeder` rồi `UserSeeder`. `-class UserSeeder` hoặc `-class RoleSeeder` chạy một class. `UserSeeder` cần `SEED_ADMIN_PASSWORD` theo password policy của Identity; `db-seed` chỉ chạy với `APP_ENV=development|test` đặt rõ và database local. Chạy lại không tạo trùng email hay tên role và không đổi password, trạng thái hay role của tài khoản đã có. `RoleSeeder` chạy riêng không gán role và thất bại, rollback nếu role cùng tên sai contract.

P09.6 adds private `contents.publish_attempts`, `publish_retry_at`, and
`publish_error` fields in `20261123000100_content_publish_retry.sql`. These fields
are worker state and never appear in Content JSON. Apply this migration before
running the updated API/worker; the API does not apply migrations automatically.

P09.7 adds nullable `media.purged_at` and a due tombstone index in
`20261124000100_media_retention.sql`. Soft delete uses existing `deleted_at` and
`retention_until`; only verified cleanup sets `purged_at`. Deploy in order:
`goose -env=none up`, then `go run ./cmd/permission-sync`, then start the updated
API and schedule `go run ./cmd/recover-media -limit 100`. Do not run Down against
data. A Local-to-S3 default change does not migrate stored bytes; keep both
historical backends reachable for restore, purge and recovery.

## A03.1 authentication generation

`20261125000100_auth_generation.sql` adds internal `users.auth_generation bigint NOT NULL DEFAULT 0` with a nonnegative constraint. Apply Up explicitly before the upgraded API. Credential/status/session mutations increment it atomically with session revocation; login fences insertion against the captured generation. Down discards fencing history: do not run it on dev/production or databases with data. Coordinate explicit `permission-sync`/seed with management writers quiesced; neither API startup nor migration runs permission-sync. See [User administration deployment](../../docs/user-administration.md).

## Category sort order

`20261126000100_category_sort_order.sql` adds `categories.sort_order integer NOT NULL DEFAULT 0` (check `>= 0`). Existing rows keep 0, so each level stays in name order until reordered. Apply Up before the upgraded API; the API does not run migrations. Down drops the column and the manual order: do not run it on databases with data. See [Taxonomy](../../docs/taxonomy.md).
