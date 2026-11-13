# Mở rộng core

Thêm một năng lực nghiệp vụ bằng một module backend. Làm từng module, backend trước, màn hình sau. Mốc hiện tại nằm ở [Trạng thái chuẩn](baseline.md).

Giữ identity, envelope HTTP và schema `users`/`sessions` làm hợp đồng dùng chung: đổi chúng thì cập nhật README và tài liệu trong `docs/` cùng lúc. Shell `admin/` không được tính là module. `admin/src/lib/api.ts` còn client Bearer của template; lời gọi từ trình duyệt, khi có, phải theo [Identity](identity.md).

## Module mới

Tạo `backend/internal/modules/<tên>/` theo identity:

1. **Service và repository** trong package module. Interface repository nhận `context.Context`. Lỗi nghiệp vụ là `*apperror.Error`. Không import Gin, pgx hay `net/http`.
2. **SQL** trong `<tên>/postgres`, nhận pool có sẵn. Map lỗi unique/not-found sang sentinel của module (`ErrNotFound`, lỗi trùng khóa) để service dịch sang `apperror`.
3. **HTTP** trong package adapter, ví dụ `<tên>http`. Bind bằng `httpapi.BindJSON`, trả bằng `httpapi.Success` / `httpapi.Fail`, truyền `c.Request.Context()` xuống service.
4. **Nối dây** trong `cmd/api`: tạo repository từ pool, tạo service, tạo handler. `internal/app.NewRouter` nhận handler và gọi `Register` trên group `/api/v1`.

Route đọc đã xác thực dùng `auth.Auth()`. Route ghi đã xác thực dùng `auth.Auth()` rồi `auth.CSRF()`, và kiểm tra Origin theo cách login đang làm. Lấy người gọi bằng `identity.PrincipalFromContext`.

Không thêm ORM, JWT hay Redis cho đến khi hợp đồng core đổi có chủ đích.

## Migration

API không tự migrate. Từ `backend/`, sau khi export `GOOSE_DRIVER`, `GOOSE_DBSTRING` và `GOOSE_MIGRATION_DIR=./migrations`:

```sh
goose -env=none create meaningful_schema_change sql
```

Viết SQL cho `-- +goose Up` và `-- +goose Down` trước khi `goose -env=none up`. Goose giữ bảng version riêng. Không ghi credential trong file SQL. Không chạy Down trên database đang có dữ liệu.

Chi tiết cài Goose v3.29.0 và biến môi trường nằm ở README gốc.

## Cấu hình mới

Thêm field vào `config.Config` và kiểm tra trong `config.Load`. Biến đã đặt nhưng rỗng là cấu hình sai. Process thoát mã 1 trước khi mở pool hoặc listener. Ghi mặc định vào `backend/.env.example` không kèm credential; file này chỉ để tham khảo.

## Test

`go test ./...` từ `backend/` phải chạy được không cần database. Dùng test double cho config, HTTP và repository.

Integration PostgreSQL chỉ chạy khi biến môi trường trỏ tới database local riêng (identity đang dùng `IDENTITY_TEST_DATABASE_URL` và database `golang_core_test`). Test tạo schema ngẫu nhiên, chạy Up, rồi drop đúng schema đó. Không reset `public` và không chạy Down. Không tự tạo database.

Lệnh format, vet, build và smoke nằm ở README gốc, mục Kiểm tra và CI.

## Việc không làm trong core này

- Không load `.env` trong process.
- Không migrate lúc startup.
- Không log secret, body, cookie, token, URL database hay lỗi driver thô.
- Không tin `X-Forwarded-For` khi chưa có danh sách proxy được khai báo.
- Không mở CORS cross-origin. Client cùng origin với `APP_ORIGIN`.
