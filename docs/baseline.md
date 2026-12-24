# Trạng thái chuẩn

Mốc này gồm identity, RBAC, content, taxonomy, media và admin (Users/Roles cùng admin tham chiếu Content, Taxonomy, Media). `admin/` đăng nhập bằng cookie/CSRF; quyền sống ở backend.

## Repo gồm hai phần

| Phần | Trạng thái |
| --- | --- |
| `backend/` | API: health/ready; identity (login, me, logout); user administration; RBAC (catalog, permission-sync, quản lý role); content (CRUD, soft delete, undelete/purge/list deleted, vòng đời draft/scheduled/published/archived, worker đăng lịch, `/public/contents`); taxonomy; media (upload/library/worker, local và tùy chọn S3, thùng rác: list deleted, restore, purge ngay, liệt kê variants); CLI `create-user`, `cleanup-sessions`, `permission-sync`, `db-seed`, `recover-media` |
| `admin/` | Shell Vite + React: đăng nhập, Sign out, trang Users và Roles/Permissions, cùng admin tham chiếu Content (danh sách, form, vòng đời, gắn nhãn và media), Categories/Tags và Media (upload, folder, picker, thùng rác `/media/trash` với restore và xóa vĩnh viễn, xem variants), mỗi trang theo permission |
| `docs/` | Hợp đồng sống (mục lục ở [README](README.md)). Lệnh vận hành ở README gốc |

`admin/` không phải lớp phân quyền. User tạo bằng `create-user` chưa có role cho tới khi `permission-sync -grant-developer <email>` hoặc developer gán role. Seed local `admin@alvenix.vn` nhận `developer` từ `go run ./cmd/db-seed` (cần `SEED_ADMIN_PASSWORD`, chỉ môi trường local).

## Hướng starter (starter B)

golang-core là starter cho dự án CMS. Fork và chạy vòng đầu: [Starter](starter.md). Consumer fork lấy identity, RBAC, envelope HTTP và session/CSRF làm nền, rồi thêm module nghiệp vụ.

Quyết định giữ nguyên (nguồn ở các mục dưới và [Identity](identity.md), [Mở rộng core](extending.md)): cookie session, không JWT, không CORS, không DI container, không Redis; module ba lớp; API không tự migration và không đọc `.env`.

Thứ tự phase: **P0 → P2 → P1 → P3**.

| Phase | Nội dung |
| --- | --- |
| P0 | Khóa hợp đồng starter (mục "Stable và mở rộng được" bên dưới) |
| P2 | Harden/ops: rate limit `/public/*`, `TRUSTED_PROXIES`, thùng rác content, worker dọn session, rehash Argon2, [checklist deploy](../README.md#checklist-deploy) |
| P1 | Admin tham chiếu Content → Taxonomy → Media (`admin/`, qua `admin/src/lib/api/`) |
| P3 | Đóng gói starter: fork checklist, smoke path, day-1 extend ([Starter](starter.md)) |

Tên phase lấy từ roadmap "golang-core starter (B → ops → admin ref)". Chi tiết từng phase nằm ở `docs/specs/` và [Starter](starter.md).

## Stable và mở rộng được

**Stable.** Đổi là breaking: phải cập nhật README và docs cùng lúc theo [extending](extending.md).

| Khu vực | Gồm | Nguồn |
| --- | --- | --- |
| Identity | Cookie `golang_core_session`, login/me/logout, schema `users`/`sessions`, mật khẩu, rate limit | [identity](identity.md) |
| RBAC | Catalog permission, role developer, permission-sync, middleware, route quản lý role | [rbac](rbac.md) |
| HTTP envelope | Prefix `/api/v1`, `{"data"}`, `{"error":{code,message,details?},"request_id"}`, mã lỗi, request ID | [http](http.md) |
| Session/CSRF | `X-CSRF-Token` + `Origin` khớp `APP_ORIGIN` cho mutation đã đăng nhập | [identity](identity.md) |

**Ổn định shape, mở rộng có doc.** Route và shape field hiện có không đổi nghĩa; được thêm field/route/giá trị mới nếu ghi vào doc module.

| Khu vực | Gồm | Nguồn |
| --- | --- | --- |
| Content | CRUD, soft delete (undelete, purge, list deleted), vòng đời draft/scheduled/published/archived, `/public/contents` | [content](content.md) |
| Taxonomy | Category, tag, liên kết content, ngoại lệ X1 | [taxonomy](taxonomy.md) |
| Media | Upload/library/worker, local và S3 | [media-library](../backend/docs/media-library.md), [media-worker](../backend/docs/media-worker.md) |

Quy tắc mở rộng cho consumer:

- Thêm bằng module mới theo [extending](extending.md); không sửa hành vi module stable.
- Thêm field vào response chỉ ở dạng additive; không đổi tên, xóa hay đổi kiểu field đang có.
- Permission mới thêm vào catalog; không đổi tên permission hiện có.
- Mọi mở rộng cập nhật doc module tương ứng trong cùng thay đổi.

## Hợp đồng giữ nguyên khi thêm module

- Prefix `/api/v1`. Thành công `{"data": ...}`. Lỗi `{"error": {"code","message","details?"}, "request_id"}`. Chi tiết [HTTP](http.md).
- Cookie HttpOnly `golang_core_session`. Mutation đã đăng nhập gửi `X-CSRF-Token` và `Origin` đúng `APP_ORIGIN`. Không JWT, không token ở `localStorage`. [Identity](identity.md).
- Không bật CORS. Dev qua proxy Vite (`/api` → API). `make dev` đặt `APP_ORIGIN` bằng origin admin.
- Module backend: `internal/modules/<tên>` — service không import Gin; SQL ở `postgres`; HTTP ở adapter; nối dây trong `cmd/api`. [Mở rộng core](extending.md).
- API không tự migration và không tự đọc `.env`.

## Việc cố ý chưa làm

- Chưa có đăng ký công khai và quên mật khẩu.
- Chưa kiểm tra password phổ biến hoặc đã bị lộ; ngưỡng tối thiểu 8 ký tự là rủi ro đã chấp nhận, xem lại trước production ([Identity](identity.md)).
- Cố ý để sau, không thuộc starter: search FTS, approval workflow, email/notification, multi-tenant, audit module đầy đủ.
- Admin chưa có rich-text và drag-drop; các màn content, taxonomy, media chỉ là bản tham chiếu, không phải UX CMS đầy đủ.
- Menu profile ở header bật; user card sidebar vẫn tắt (nếu còn trong shell).

## Thứ tự khi bắt đầu một module

1. Chốt API: dữ liệu, route, lỗi, auth.
2. Backend theo [extending](extending.md), kèm test không cần database khi được.
3. Chỉ khi cần màn hình mới sửa `admin/`: một trang, một mục menu, gọi qua `admin/src/lib/api/`.
4. Cập nhật đúng tài liệu module trong `docs/` (hoặc `backend/docs/` cho media) khi hợp đồng đổi.

Trang quản trị mới nằm trong `<Route element={<RequireAuth />}>` (và `RequirePermission` khi cần) ở admin.
