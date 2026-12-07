# Trạng thái chuẩn

Mốc này gồm identity, RBAC, content, taxonomy, media và admin Users/Roles. `admin/` đăng nhập bằng cookie/CSRF; quyền sống ở backend.

## Repo gồm hai phần

| Phần | Trạng thái |
| --- | --- |
| `backend/` | API: health/ready; identity (login, me, logout); user administration; RBAC (catalog, bootstrap, quản lý role); content (CRUD, soft delete, vòng đời draft/scheduled/published/archived, worker đăng lịch, `/public/contents`); taxonomy; media (upload/library/worker, local và tùy chọn S3); CLI `create-user`, `cleanup-sessions`, `rbac-bootstrap`, `db-seed` |
| `admin/` | Shell Vite + React: đăng nhập, Sign out, trang Users và Roles/Permissions (theo permission). Chưa có màn content, taxonomy hay media |
| `docs/` | Hợp đồng sống (mục lục ở [README](README.md)). Lệnh vận hành ở README gốc |

`admin/` không phải lớp phân quyền. User tạo bằng `create-user` chưa có role cho tới khi `rbac-bootstrap -admin-email` hoặc admin gán role. Seed local `admin@alvenix.vn` nhận `developer` từ `go run ./cmd/db-seed` (cần `SEED_ADMIN_PASSWORD`, chỉ môi trường local).

## Hợp đồng giữ nguyên khi thêm module

- Prefix `/api/v1`. Thành công `{"data": ...}`. Lỗi `{"error": {"code","message","details?"}, "request_id"}`. Chi tiết [HTTP](http.md).
- Cookie HttpOnly `golang_core_session`. Mutation đã đăng nhập gửi `X-CSRF-Token` và `Origin` đúng `APP_ORIGIN`. Không JWT, không token ở `localStorage`. [Identity](identity.md).
- Không bật CORS. Dev qua proxy Vite (`/api` → API). `make dev` đặt `APP_ORIGIN` bằng origin admin.
- Module backend: `internal/modules/<tên>` — service không import Gin; SQL ở `postgres`; HTTP ở adapter; nối dây trong `cmd/api`. [Mở rộng core](extending.md).
- API không tự migration và không tự đọc `.env`.

## Việc cố ý chưa làm

- Chưa có đăng ký công khai và quên mật khẩu.
- Admin chưa có UI cho content, taxonomy, media.
- Menu profile ở header bật; user card sidebar vẫn tắt (nếu còn trong shell).

## Thứ tự khi bắt đầu một module

1. Chốt API: dữ liệu, route, lỗi, auth.
2. Backend theo [extending](extending.md), kèm test không cần database khi được.
3. Chỉ khi cần màn hình mới sửa `admin/`: một trang, một mục menu, gọi qua `admin/src/lib/api/`.
4. Cập nhật đúng tài liệu module trong `docs/` (hoặc `backend/docs/` cho media) khi hợp đồng đổi.

Trang quản trị mới nằm trong `<Route element={<RequireAuth />}>` (và `RequirePermission` khi cần) ở admin.
