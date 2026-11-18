# SQL migrations

Năm migration hiện có:

- `20261109000100_identity.sql`: bảng `users`/`sessions` cho opaque-session identity.
- `20261114000100_content.sql`: bảng `contents` (Content v1).
- `20261117000100_content_soft_delete.sql`: cột `deleted_at` cho soft delete (Content v2). Down bỏ cột và làm mất trạng thái xóa mềm. Hợp đồng route nằm ở [docs/content.md](../../docs/content.md).
- `20261117100100_rbac.sql`: bốn bảng RBAC `roles`, `permissions`, `user_roles`, `role_permissions` (chỉ schema, không seed). Seed do CLI `cmd/rbac-bootstrap` làm, xem README gốc. Down xóa bốn bảng theo thứ tự phụ thuộc và làm mất mọi role, permission và phép gán.
- `20261118000100_taxonomy.sql`: bốn bảng `categories`, `tags`, `content_categories`, `content_tags` (Taxonomy, chỉ schema; hợp đồng route nằm ở [docs/taxonomy.md](../../docs/taxonomy.md)). Down xóa bốn bảng theo thứ tự phụ thuộc, không đụng `contents`. Thứ tự khi deploy là bắt buộc: `goose up` rồi `go run ./cmd/rbac-bootstrap` (catalog 12 permission), xem README gốc; chạy trên production cần được phê duyệt trước.

API không tự chạy migration. Không chạy Down trên database dev hoặc database có dữ liệu.

Down chỉ chạy trong test integration, và chỉ trong schema ngẫu nhiên do chính test tạo bên trong `golang_core_test` đã được cấp phép; test drop schema đó khi xong và không tạo hay drop database. Các package làm việc này: Content (`internal/modules/content/postgres`: Down của `20261114000100_content.sql` và `20261117000100_content_soft_delete.sql`), RBAC (`internal/modules/rbac/postgres`: `20261117100100_rbac.sql`) và Taxonomy (`internal/modules/taxonomy/postgres`: `20261118000100_taxonomy.sql`), mỗi test rồi Up lại. Test identity, test E2E ở `internal/app` và smoke chỉ chạy Up.

Từ `backend/`, sau khi export environment theo README gốc:

```sh
goose -env=none create meaningful_schema_change sql
# Viết SQL thật cho -- +goose Up và -- +goose Down trước khi chạy:
goose -env=none up
goose -env=none status
```

`GOOSE_MIGRATION_DIR=./migrations`. Goose quản lý bảng version riêng khi
chạy migration. API không tự chạy Goose. Không ghi credential trong SQL.
