# Trạng thái chuẩn

Mốc này gồm identity, phân quyền động [RBAC](rbac.md) và module nghiệp vụ đầu tiên là [content](content.md). `admin/` đã nối với API ở phần đăng nhập: client cookie/CSRF, trang `/auth/login`, route guard và logout. Màn hình nghiệp vụ để sau, mỗi module một lượt.

## Repo gồm hai phần

| Phần | Trạng thái |
| --- | --- |
| `backend/` | API Go đang chạy: health, readiness, identity (login, me, logout), module content (tạo, chi tiết, danh sách, sửa, xóa mềm, vòng đời `draft`/`scheduled`/`published`/`archived` qua sáu route chuyển trạng thái và worker đăng theo lịch trong process API, hai route đọc công khai `/api/v1/public/contents`), taxonomy, RBAC (tám route quản lý role và phép gán role, kiểm tra quyền trên mọi route Content), CLI tạo user, dọn session và bootstrap RBAC |
| `admin/` | Shell giao diện Vite + React, gốc từ template CMS. Có trang chủ starter, menu Home, màn đăng nhập và Sign out ở header. Chưa có trang nghiệp vụ, kể cả cho content |
| `docs/` | Hợp đồng và cách mở rộng. Sổ tay lệnh nằm ở README gốc |

`admin/` không phải module nghiệp vụ và không phải lớp phân quyền. Quyền nằm ở backend ([RBAC](rbac.md)): user tạo bằng `create-user` chưa có role nào, cho tới khi operator chạy `rbac-bootstrap -admin-email` và admin gán role. User seed `admin@alvenix.vn` nhận role `developer` từ `go run ./cmd/db-seed` (cần `SEED_ADMIN_PASSWORD`, chỉ chạy ở môi trường local), không qua bootstrap.

## Hợp đồng giữ nguyên khi thêm module

Các điểm sau đã có trong code backend. Module mới dùng lại, không thay bằng kiểu xác thực khác.

- Prefix `/api/v1`. Thành công bọc trong `{"data": ...}`. Lỗi dùng `{"error": {"code","message","details?"}, "request_id"}`. Chi tiết ở [Hợp đồng HTTP](http.md).
- Phiên là cookie HttpOnly `golang_core_session`. Mutation đã đăng nhập gửi `X-CSRF-Token` và `Origin` đúng `APP_ORIGIN`. Không dùng JWT, không lưu session token ở `localStorage`. Chi tiết ở [Identity](identity.md).
- Không bật CORS. Trình duyệt và API cùng origin. Dev đi qua proxy của Vite (`/api` sang API, giữ path và `Origin`), không gọi thẳng từ `localhost:5173` sang port của API. `make dev` đặt `APP_ORIGIN` bằng origin của admin.
- Một module backend là `internal/modules/<tên>`: service không import Gin, SQL ở package `postgres`, HTTP ở adapter riêng, nối dây trong `cmd/api`. Cách làm ở [Mở rộng core](extending.md).
- API không tự chạy migration và không tự đọc `.env`. `make dev` là lệnh đọc `.env` rồi export ra process.

## Việc cố ý chưa làm

- Client HTTP của admin là `admin/src/lib/api/`: gửi cookie, trả `data` của envelope, ném `ApiError` đọc `error.code`/`error.message`. Không đặt token vào header và không lưu token ở `localStorage`.
- `authRoutes` trong `admin/src/routes.tsx` chỉ có `/auth/login`. Menu profile ở header bật. User card ở sidebar vẫn tắt.
- Chưa có đăng ký công khai và quên mật khẩu. RBAC đã có ở backend ([RBAC](rbac.md)); `admin/` chưa có màn hình quản lý role.
- README trong `admin/` vẫn mô tả shell (component, menu, thêm trang). Đường dẫn template ngoài repo chỉ để đối chiếu UI, không phải quy trình tạo module của `golang-core`.

## Thứ tự khi bắt đầu một module

1. Chốt việc module đó làm trên API: dữ liệu, route, lỗi, và route nào cần đăng nhập.
2. Làm backend theo [Mở rộng core](extending.md), kèm test không cần database.
3. Chỉ khi module cần màn hình thì mới sửa `admin/`: một trang, một mục menu, và lời gọi qua `admin/src/lib/api/` theo hợp đồng cookie/CSRF. Không đổi cả shell trong cùng lượt với module đầu tiên.
4. Sửa tài liệu của đúng module đó trong `docs/` khi hợp đồng chung thay đổi.

Trang quản trị mới nằm trong `<Route element={<RequireAuth />}>` ở `admin/src/App.tsx` để chưa đăng nhập thì chuyển về `/auth/login`.
