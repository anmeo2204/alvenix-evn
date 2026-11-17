# Content

Module `internal/modules/content` là module nghiệp vụ đầu tiên của CMS. API v1 chỉ có ba thao tác: tạo, xem chi tiết và xem danh sách. Chưa có sửa, xóa, publish workflow, tìm kiếm, phân quyền hay màn hình trong `admin/`. Module theo quy ước ba lớp ở [Mở rộng core](extending.md).

## Package

| Package | Nội dung |
| --- | --- |
| `content` | `Content`, `Status`, `ListParams`, `ListResult`, `Repository` (`Create`, `ByID`, `List`), `ErrNotFound`, `ErrSlugExists`, `Service` (kiểm tra và chuẩn hóa input, dịch sentinel sang `*apperror.Error`). Không import Gin, pgx, `net/http` hay identity |
| `content/postgres` | `New(pool)`. SQL tham số hóa, map lỗi pgx sang sentinel |
| `content/contenthttp` | `New(service, auth, csrf)` và `Register(api)`. `auth` và `csrf` là `gin.HandlerFunc` do `cmd/api` truyền vào từ `Auth()` và `CSRF()`; package không import identity |

Nối dây ở `cmd/api/main.go` (`contentpg.New(pool)` → `content.NewService` → `contenthttp.New(service, auth.Auth(), auth.CSRF())`) và `app.NewRouter(..., auth, contentAPI)`. Handler `nil` thì `NewRouter` bỏ qua.

## Dữ liệu

Bảng `contents` (migration `backend/migrations/20261114000100_content.sql`):

| Cột | Kiểu | Ràng buộc |
| --- | --- | --- |
| `id` | `uuid` | khóa chính, `gen_random_uuid()` |
| `title` | `text` | không rỗng sau trim, tối đa 255 ký tự (CHECK `contents_title_check`) |
| `slug` | `text` | unique `contents_slug_key`, khớp `^[a-z0-9-]+$`, tối đa 255 (CHECK `contents_slug_check`) |
| `body` | `text` | mặc định `''` |
| `status` | `text` | `draft` (mặc định) hoặc `published` (CHECK `contents_status_check`) |
| `created_at`, `updated_at` | `timestamptz` | mặc định `now()` |

Index `contents_status_created_at_idx (status, created_at DESC, id DESC)` hỗ trợ lọc theo status với sort mặc định. Down chỉ `DROP TABLE contents`; không chạy trên database có dữ liệu.

Client không đặt được `id` và timestamp: field đó và mọi field JSON lạ bị bỏ qua. Timestamp trả về dạng RFC 3339 UTC.

## Route

Tất cả route yêu cầu session. Không có session hoặc session hết hạn trả 401 `UNAUTHORIZED`. POST còn qua `CSRF()`: thiếu hoặc sai `X-CSRF-Token`, hoặc Origin khác `APP_ORIGIN`, trả 403 `FORBIDDEN`. Lỗi theo envelope ở [Hợp đồng HTTP](http.md).

Mọi response của route Content, kể cả 401 và 403, có header `Cache-Control: no-store`.

| Method | Path | Xác thực | Thành công | Lỗi |
| --- | --- | --- | --- | --- |
| POST | `/api/v1/contents` | `Auth()` rồi `CSRF()` | 201 `{"data": <content>}` | 400, 401, 403, 409 |
| GET | `/api/v1/contents/:id` | `Auth()` | 200 `{"data": <content>}` | 400, 401, 404 |
| GET | `/api/v1/contents` | `Auth()` | 200 `{"data":{"items":[...],"pagination":{...}}}` | 400, 401 |

Content:

```json
{"id":"123e4567-e89b-42d3-a456-426614174000","title":"My first post","slug":"my-first-post","body":"","status":"draft","created_at":"2026-11-14T12:00:00Z","updated_at":"2026-11-14T12:00:00Z"}
```

### POST

Body `{"title","slug","body?","status?"}`, tối đa 1 MiB (vượt quá trả 400 `VALIDATION_ERROR`).

| Field | Quy tắc | Code lỗi |
| --- | --- | --- |
| `title` | trim hai đầu; rỗng sau trim; tối đa 255 ký tự Unicode; không chứa NUL | `required`, `max`, `format` |
| `slug` | bắt buộc; `^[a-z0-9-]+$`; tối đa 255; không tự chuyển đổi | `required`, `format`, `max` |
| `body` | thiếu thì `""`; không chứa NUL | `format` |
| `status` | thiếu thì `draft`; chỉ `draft` hoặc `published` | `oneof` |

JSON hỏng hoặc sai kiểu cũng là 400 (sai kiểu có code `type`). Slug đã tồn tại trả 409 `CONFLICT`: PostgreSQL báo `23505` trên `contents_slug_key`, adapter đổi thành `ErrSlugExists`, service đổi thành `apperror.Conflict`.

### GET `/:id`

`id` phải đúng dạng UUID `8-4-4-4-12` (hoa hay thường đều nhận), nếu không trả 400 với `details[].field = "id"`, code `uuid`. Không có bản ghi trả 404 `NOT_FOUND`.

### GET danh sách

| Query | Giá trị | Mặc định |
| --- | --- | --- |
| `page` | số nguyên từ 1 đến 10.000.000 | 1 |
| `per_page` | số nguyên từ 1 đến 100 | 20 |
| `status` | `draft` hoặc `published`; vắng thì không lọc | không lọc |
| `sort` | `created_at`, `updated_at`, `title` | `created_at` |
| `order` | `asc`, `desc` | `desc` |

Giá trị sai trả 400 với `details[].field` là tên tham số (code `type` cho số không hợp lệ, `min`/`max` ngoài khoảng, `oneof` cho tập giá trị). Không tự kẹp giá trị. Giá trị rỗng như `status=` là sai. Tham số lạ bị bỏ qua. Nếu `page` hoặc `per_page` không phải số, lỗi trả cùng lúc với `status` rỗng nhưng chưa kiểm tra `sort`/`order`/`status` còn lại.

Response:

```json
{"data":{"items":[],"pagination":{"page":1,"per_page":20,"total":0,"total_pages":0}}}
```

`total_pages = ceil(total / per_page)`, bằng 0 khi `total = 0`. `page` vượt quá số trang trả 200 với `items: []` và metadata đúng. `items` luôn là mảng, không bao giờ `null`.

Thứ tự luôn thêm `id` cùng chiều với `order` làm tie-breaker, nên duyệt qua các trang không lặp hay sót item khi nhiều item trùng giá trị sort. Sort `title` dùng collation mặc định của database.

## SQL

Mọi giá trị (id, status, limit, offset, dữ liệu ghi) đi qua tham số `$n`. Mệnh đề `ORDER BY` lấy từ bảng cố định trong `postgres/repository.go`, khóa là cặp `(sort, order)` đã qua service; cặp ngoài bảng trả lỗi, không ghép chuỗi của client vào SQL. `COUNT(*)` và truy vấn trang chạy là hai câu riêng với cùng điều kiện lọc, không trong một transaction, nên `total` có thể lệch một chút nếu có ghi đồng thời.

## Test

- `go test ./internal/modules/content/...`: service (repository giả) và `contenthttp` (`httptest`, `Auth()`/`CSRF()` giả). Không cần database.
- `internal/app/content_auth_csrf_test.go`: dựng `NewRouter` như `cmd/api` với `Auth()`/`CSRF()` thật từ `identityhttp.New`, đăng nhập thật qua `/api/v1/auth/login` (repository identity và content trong memory). Phủ: chưa đăng nhập thì GET/POST trả 401; đã đăng nhập mà thiếu token, sai token, Origin lạ, hoặc thiếu cả Origin lẫn Referer thì POST trả 403 và không tạo gì; POST hợp lệ trả 201, rồi list và GET theo id trả 200. Không cần database.
- `postgres/repository_integration_test.go`: chạy khi export `IDENTITY_TEST_DATABASE_URL` tới `golang_core_test` local, mỗi test một schema ngẫu nhiên rồi drop đúng schema đó, như identity. Phủ create, slug trùng, get/404, phân trang (total 0, vượt trang cuối, tie-break qua các trang), lọc status, đủ tổ hợp sort/order, chuỗi SQL trong sort/order/status, và migration Up rồi Down trên schema ngẫu nhiên. Không đặt biến này thì test skip.
