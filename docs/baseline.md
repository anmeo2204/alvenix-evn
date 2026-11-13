# Trạng thái chuẩn

Mốc này là điểm xuất phát trước khi xây module nghiệp vụ. Code `admin/` giữ nguyên như lúc đưa vào repo. Việc nối UI, đăng nhập trên trình duyệt và từng màn hình để sau, mỗi module một lượt.

## Repo gồm hai phần

| Phần | Trạng thái |
| --- | --- |
| `backend/` | API Go đang chạy: health, readiness, identity (login, me, logout), CLI tạo user và dọn session |
| `admin/` | Shell giao diện Vite + React, copy nguyên từ template CMS. Có trang chủ starter và menu Home. Chưa có trang nghiệp vụ, chưa có màn đăng nhập, chưa gọi được API Go |
| `docs/` | Hợp đồng và cách mở rộng. Sổ tay lệnh nằm ở README gốc |

`admin/` không phải module nghiệp vụ và không phải lớp phân quyền. User trong database không có role.

## Hợp đồng giữ nguyên khi thêm module

Các điểm sau đã có trong code backend. Module mới dùng lại, không thay bằng kiểu xác thực khác.

- Prefix `/api/v1`. Thành công bọc trong `{"data": ...}`. Lỗi dùng `{"error": {"code","message","details?"}, "request_id"}`. Chi tiết ở [Hợp đồng HTTP](http.md).
- Phiên là cookie HttpOnly `golang_core_session`. Mutation đã đăng nhập gửi `X-CSRF-Token` và `Origin` đúng `APP_ORIGIN`. Không dùng JWT, không lưu session token ở `localStorage`. Chi tiết ở [Identity](identity.md).
- Không bật CORS. Trình duyệt và API cùng origin. Dev sau này đi qua proxy, không gọi thẳng từ `localhost:5173` sang port của API.
- Một module backend là `internal/modules/<tên>`: service không import Gin, SQL ở package `postgres`, HTTP ở adapter riêng, nối dây trong `cmd/api`. Cách làm ở [Mở rộng core](extending.md).
- API không tự chạy migration và không tự đọc `.env`. `make dev` là lệnh đọc `.env` rồi export ra process.

## Việc cố ý chưa làm

- Chưa sửa `admin/src/lib/api.ts`. File này còn client của template: Bearer token trong `localStorage`, không gửi cookie, đọc `message` ở gốc body. API Go không triển khai kiểu đó. Body lỗi nằm ở `error.message`.
- `admin/.env.example` ghi `http://localhost:4000/api`. API local của repo này là `http://127.0.0.1:8080/api/v1`. `make dev` chỉ đổi địa chỉ nghe khi `TAILSCALE_IP` có giá trị; chưa đặt proxy trong Vite, admin và API vẫn hai origin.
- `admin/src/routes.tsx` để `authRoutes` rỗng. Profile và user card đang tắt.
- Chưa có đăng ký công khai, quên mật khẩu, hay RBAC.
- README trong `admin/` vẫn mô tả shell (component, menu, thêm trang). Đường dẫn template ngoài repo chỉ để đối chiếu UI, không phải quy trình tạo module của `golang-core`.

## Thứ tự khi bắt đầu một module

1. Chốt việc module đó làm trên API: dữ liệu, route, lỗi, và route nào cần đăng nhập.
2. Làm backend theo [Mở rộng core](extending.md), kèm test không cần database.
3. Chỉ khi module cần màn hình thì mới sửa `admin/`: một trang, một mục menu, và lời gọi đúng hợp đồng cookie/CSRF. Không đổi cả shell trong cùng lượt với module đầu tiên.
4. Sửa tài liệu của đúng module đó trong `docs/` khi hợp đồng chung thay đổi.

Client template trong `admin/src/lib/api.ts` được thay lúc làm module đầu tiên có gọi API, không sửa trước.
