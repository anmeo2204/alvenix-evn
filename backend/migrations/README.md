# SQL migrations

Ba migration hiện có:

- `20261109000100_identity.sql`: bảng `users`/`sessions` cho opaque-session identity.
- `20261114000100_content.sql`: bảng `contents` (Content v1).
- `20261117000100_content_soft_delete.sql`: cột `deleted_at` cho soft delete (Content v2). Down bỏ cột và làm mất trạng thái xóa mềm. Hợp đồng route nằm ở [docs/content.md](../../docs/content.md).

API không tự chạy migration. Không chạy Down trên database có dữ liệu.

Từ `backend/`, sau khi export environment theo README gốc:

```sh
goose -env=none create meaningful_schema_change sql
# Viết SQL thật cho -- +goose Up và -- +goose Down trước khi chạy:
goose -env=none up
goose -env=none status
```

`GOOSE_MIGRATION_DIR=./migrations`. Goose quản lý bảng version riêng khi
chạy migration. API không tự chạy Goose. Không ghi credential trong SQL.
