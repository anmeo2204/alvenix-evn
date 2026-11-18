# Content

Module `internal/modules/content` là module nghiệp vụ đầu tiên của CMS. API có năm thao tác: tạo, xem chi tiết, xem danh sách, sửa từng phần (PATCH) và xóa mềm (DELETE). Mỗi route đòi một permission RBAC (mục Phân quyền). Danh sách lọc được theo category và tag (`category_id`, `tag_id`); category, tag và liên kết với content do module [Taxonomy](taxonomy.md) quản lý. Chưa có khôi phục, xóa vĩnh viễn, xem bản ghi đã xóa, publish workflow, tìm kiếm hay màn hình trong `admin/`. Role và phép gán role do API quản lý RBAC xử lý, xem [RBAC](rbac.md). Module theo quy ước ba lớp ở [Mở rộng core](extending.md).

## Package

| Package | Nội dung |
| --- | --- |
| `content` | `Content`, `Status`, `ListParams`, `ListResult`, `UpdateParams`, `Repository` (`Create`, `ByID`, `List`, `Update`, `Delete`), `ErrNotFound`, `ErrSlugExists`, `Service` (kiểm tra và chuẩn hóa input, dịch sentinel sang `*apperror.Error`). Không import Gin, pgx, `net/http` hay identity |
| `content/postgres` | `New(pool)`. SQL tham số hóa, map lỗi pgx sang sentinel |
| `content/contenthttp` | `New(service, auth, csrf, authz)` và `Register(api)`. `auth` và `csrf` là `gin.HandlerFunc` do `cmd/api` truyền vào từ `Auth()` và `CSRF()`; `authz` là `rbachttp.Authorizer`, ở production là `*rbac.AuthorizationService`. Package import `rbac` và `rbachttp` (permission và middleware), không import identity |

Nối dây ở `cmd/api/main.go` (`contentpg.New(pool)` → `content.NewService` → `rbac.NewAuthorizationService(rbacpg.New(pool))` → `contenthttp.New(service, auth.Auth(), auth.CSRF(), authz)`) và `app.NewRouter(..., auth, contentAPI)`. Handler `nil` thì `NewRouter` bỏ qua.

## Dữ liệu

Bảng `contents` (migration `backend/migrations/20261114000100_content.sql`, cột `deleted_at` thêm bởi `20261117000100_content_soft_delete.sql`):

| Cột | Kiểu | Ràng buộc |
| --- | --- | --- |
| `id` | `uuid` | khóa chính, `gen_random_uuid()` |
| `title` | `text` | không rỗng sau trim, tối đa 255 ký tự (CHECK `contents_title_check`) |
| `slug` | `text` | unique `contents_slug_key`, khớp `^[a-z0-9-]+$`, tối đa 255 (CHECK `contents_slug_check`) |
| `body` | `text` | mặc định `''` |
| `status` | `text` | `draft` (mặc định) hoặc `published` (CHECK `contents_status_check`) |
| `created_at`, `updated_at` | `timestamptz` | mặc định `now()` |
| `deleted_at` | `timestamptz` | NULL; khác NULL nghĩa là đã xóa mềm. Không có trong `Content` và không bao giờ có trong response |

Index `contents_status_created_at_idx (status, created_at DESC, id DESC)` hỗ trợ lọc theo status với sort mặc định. Down của migration đầu chỉ `DROP TABLE contents`; không chạy trên database có dữ liệu.

Migration `20261117000100_content_soft_delete.sql`: Up `ALTER TABLE contents ADD COLUMN deleted_at timestamptz NULL`; Down `ALTER TABLE contents DROP COLUMN deleted_at`. Up giữ nguyên mọi dòng hiện có với `deleted_at = NULL`. Không có trigger: `updated_at` do câu `UPDATE` của PATCH đặt. Ràng buộc `contents_slug_key` và index trên giữ nguyên.

**Giới hạn của Down:** xóa cột `deleted_at` làm mất trạng thái xóa mềm, nên mọi bản ghi đã xóa mềm xuất hiện lại như bản ghi bình thường (các cột v1 giữ nguyên). Vì vậy không chạy Down trên database có dữ liệu thật; nếu buộc phải chạy, sao lưu và ghi lại id các bản ghi đã xóa trước.

Client không đặt được `id`, timestamp và `deleted_at`: các field đó và mọi field JSON lạ bị bỏ qua, kể cả trong PATCH. Timestamp trả về dạng RFC 3339 UTC.

## Route

Tất cả route yêu cầu session. Không có session hoặc session hết hạn trả 401 `UNAUTHORIZED`. POST, PATCH và DELETE còn qua `CSRF()`: thiếu hoặc sai `X-CSRF-Token`, hoặc Origin khác `APP_ORIGIN`, trả 403 `FORBIDDEN`. Cuối cùng mỗi route qua `RequirePermission` (mục Phân quyền): thiếu quyền trả 403 `FORBIDDEN`. Lỗi theo envelope ở [Hợp đồng HTTP](http.md).

Mọi response của route Content, kể cả 401 và 403, có header `Cache-Control: no-store`.

| Method | Path | Xác thực | Thành công | Lỗi |
| --- | --- | --- | --- | --- |
| POST | `/api/v1/contents` | `Auth()`, `CSRF()`, `content.create` | 201 `{"data": <content>}` | 400, 401, 403, 409 |
| GET | `/api/v1/contents/:id` | `Auth()`, `content.read` | 200 `{"data": <content>}` | 400, 401, 403, 404 |
| PATCH | `/api/v1/contents/:id` | `Auth()`, `CSRF()`, `content.update` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409 |
| DELETE | `/api/v1/contents/:id` | `Auth()`, `CSRF()`, `content.delete` | 204, không có body | 400, 401, 403, 404 |
| GET | `/api/v1/contents` | `Auth()`, `content.read` | 200 `{"data":{"items":[...],"pagination":{...}}}` | 400, 401, 403 |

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

`id` phải đúng dạng UUID `8-4-4-4-12` (hoa hay thường đều nhận), nếu không trả 400 với `details[].field = "id"`, code `uuid`. Không có bản ghi, hoặc bản ghi đã xóa mềm, trả 404 `NOT_FOUND`.

### PATCH `/:id`

Cập nhật từng phần. Body là JSON object với bất kỳ field nào trong `title`, `slug`, `body`, `status`, tối đa 1 MiB. Field vắng giữ nguyên giá trị đang lưu. Mỗi field gửi lên theo đúng quy tắc và code lỗi của POST (bảng POST ở trên; `title` được trim trước khi lưu). Khác POST: `status` gửi lên là `""` bị từ chối `oneof` (POST coi `""` là vắng và dùng `draft`).

| Tình huống | Kết quả |
| --- | --- |
| Gửi `"body": ""` | 200, body được đặt thành chuỗi rỗng |
| Field là JSON `null` (`title`, `slug`, `body` hoặc `status`) | 400 `VALIDATION_ERROR`, `details[].field` là tên field, code `required`. Không có nghĩa "xóa giá trị" |
| Không có field nào cập nhật được (`{}`, hoặc chỉ `id`, `created_at`, `updated_at`, `deleted_at`, field lạ) | 400 `VALIDATION_ERROR`, không có `details` |
| Field sai kiểu JSON | 400, `details[].field` là tên field, code `type` |
| JSON hỏng, không phải object, `null` ở gốc, vượt 1 MiB | 400 `VALIDATION_ERROR` |
| `id` không đúng dạng UUID | 400, field `id`, code `uuid` |
| `slug` trùng bản ghi khác, kể cả bản ghi đã xóa mềm | 409 `CONFLICT` |
| `slug` bằng slug hiện tại của chính bản ghi đó | 200, không phải xung đột |
| Không có bản ghi hoặc bản ghi đã xóa mềm | 404 `NOT_FOUND` |

**Thứ tự kiểm tra của PATCH**: quyền (403) → ở handler: JSON hỏng, sai kiểu và field là `null` (code `required`) → `id` sai dạng (400, code `uuid`) → không có field cập nhật được (400, không có `details`) → luật của field (400, gom mọi field lỗi trong một response) → database: không có bản ghi (404), `slug` trùng (409). Khi cả `id` và body đều không hợp lệ, lỗi ở handler (JSON hỏng, sai kiểu, field `null`) được báo trước lỗi `id`, còn lỗi `id` được báo trước lỗi không có field cập nhật được và lỗi luật field; status luôn là 400.

PATCH hợp lệ luôn đặt `updated_at = now()`, kể cả khi giá trị gửi lên bằng giá trị cũ, và không đổi `id`, `created_at`. PATCH bị từ chối (400, 404, 409) không đổi dòng nào, `updated_at` giữ nguyên. Response 200 là content đã cập nhật, không có `deleted_at`.

Request và response:

```http
PATCH /api/v1/contents/123e4567-e89b-42d3-a456-426614174000
X-CSRF-Token: <token>
Content-Type: application/json

{"title":"  New title  ","body":""}
```

```json
{"data":{"id":"123e4567-e89b-42d3-a456-426614174000","title":"New title","slug":"my-first-post","body":"","status":"draft","created_at":"2026-11-14T12:00:00Z","updated_at":"2026-11-17T06:30:00Z"}}
```

Lỗi `null`:

```json
{"error":{"code":"VALIDATION_ERROR","message":"Request validation failed","details":[{"field":"title","code":"required"}]},"request_id":"server-generated-id"}
```

### DELETE `/:id`

Xóa mềm: đặt `deleted_at = now()`, không xóa dòng khỏi bảng và không đổi `updated_at` hay `created_at`. Trả 204 không có body. Không có bản ghi hoặc bản ghi đã xóa mềm (kể cả gọi DELETE lần thứ hai) trả 404 `NOT_FOUND`. `id` sai dạng trả 400 như GET.

```http
DELETE /api/v1/contents/123e4567-e89b-42d3-a456-426614174000
X-CSRF-Token: <token>
```

Sau khi xóa mềm:

- GET `/:id` và PATCH trả 404; GET danh sách không có bản ghi đó, và `total`, `total_pages` chỉ đếm bản ghi chưa xóa (có hoặc không có `status`).
- Slug vẫn bị giữ: POST hoặc PATCH dùng slug đó trả 409, vì `contents_slug_key` vẫn áp dụng cho dòng đã xóa mềm. Chưa có khôi phục hay xóa vĩnh viễn; muốn dùng lại slug phải xử lý trực tiếp trong database.

### GET danh sách

| Query | Giá trị | Mặc định |
| --- | --- | --- |
| `page` | số nguyên từ 1 đến 10.000.000 | 1 |
| `per_page` | số nguyên từ 1 đến 100 | 20 |
| `status` | `draft` hoặc `published`; vắng thì không lọc | không lọc |
| `sort` | `created_at`, `updated_at`, `title` | `created_at` |
| `order` | `asc`, `desc` | `desc` |
| `category_id` | UUID của một category; vắng thì không lọc | không lọc |
| `tag_id` | UUID của một tag; vắng thì không lọc | không lọc |

Giá trị sai trả 400 với `details[].field` là tên tham số (code `type` cho số không hợp lệ, `min`/`max` ngoài khoảng, `oneof` cho tập giá trị). Không tự kẹp giá trị. Giá trị rỗng như `status=` là sai. Tham số lạ bị bỏ qua. Ở bước đầu, handler gom cùng một response các lỗi `page`/`per_page` không phải số (`type`), `status` rỗng (`oneof`) và `category_id`/`tag_id` sai dạng UUID (`uuid`); nếu có lỗi nào ở đây thì chưa kiểm tra khoảng của `page`/`per_page` và giá trị `sort`/`order`/`status` còn lại.

Response:

```json
{"data":{"items":[],"pagination":{"page":1,"per_page":20,"total":0,"total_pages":0}}}
```

`total_pages = ceil(total / per_page)`, bằng 0 khi `total = 0`. `page` vượt quá số trang trả 200 với `items: []` và metadata đúng. `items` luôn là mảng, không bao giờ `null`.

Bộ lọc `category_id` và `tag_id` (liên kết do route `/contents/:id/categories` và `/contents/:id/tags` của [Taxonomy](taxonomy.md) quản lý):

- Giá trị phải đúng dạng UUID `8-4-4-4-12` (hoa hay thường đều nhận, được so sánh dạng chữ thường). Sai dạng, rỗng (`category_id=`) hoặc không có giá trị trả 400 với `details[].field` là tên tham số, code `uuid`; không phải "không lọc".
- Hai bộ lọc kết hợp bằng AND với nhau và với `status`: `?category_id=A&tag_id=B` chỉ giữ content vừa gắn category A vừa gắn tag B.
- Chỉ tính liên kết **trực tiếp**: lọc theo category cha không trả content chỉ gắn category con. Muốn lấy cả cây, gọi từng category.
- UUID đúng dạng nhưng không có category hoặc tag nào là hợp lệ và trả 200 với `items: []`, `total: 0`, `total_pages: 0`; không phải 404.
- Tham số lặp lại chỉ lấy giá trị đầu (`?category_id=A&category_id=B` lọc theo A); giá trị sau không được kiểm tra.
- Content chỉ xuất hiện một lần dù gắn nhiều category hay tag. Content đã xóa mềm không bao giờ có trong kết quả, dù còn dòng liên kết. `total`, `total_pages`, `sort`, `order` và phân trang áp dụng sau khi lọc.

Thứ tự luôn thêm `id` cùng chiều với `order` làm tie-breaker, nên duyệt qua các trang không lặp hay sót item khi nhiều item trùng giá trị sort. Sort `title` dùng collation mặc định của database.

## Phân quyền

Mỗi route gắn `rbachttp.RequirePermission(authz, perm)` lúc `Register`, nên permission ngoài catalog `panic` ngay khi dựng route (D2 của RBAC). Code Content không so tên role; quyền chỉ đến từ mapping role → permission trong database, là hợp của mọi role của user.

| Route | Permission | `admin` | `editor` | `viewer` |
| --- | --- | --- | --- | --- |
| GET `/contents`, GET `/contents/:id` | `content.read` | có | có | có |
| POST `/contents` | `content.create` | có | có | không |
| PATCH `/contents/:id` | `content.update` | có | có | không |
| DELETE `/contents/:id` | `content.delete` | có | không | không |

Cột role theo `rbac.SystemRoles()`. Role tên `admin` không có mapping thì không có quyền nào.

Thứ tự middleware, ngay sau `noStore`:

- Đọc: `Auth()` → `RequirePermission(content.read)` → handler.
- Ghi: `Auth()` → `CSRF()` → `RequirePermission(<perm>)` → handler.

Hệ quả:

- Không có session: 401. `CSRF()` chạy trước quyền, nên token hoặc Origin sai trả 403 mà không hỏi database về quyền, kể cả với user có đủ quyền.
- Quyền chạy trước handler, tức trước khi validate `id` (D1). User thiếu quyền nhận 403 `FORBIDDEN` cho `id` sai dạng hoặc không tồn tại, không phải 400/404. User có quyền vẫn nhận 400/404 như mô tả ở các mục dưới. Nhờ vậy user thiếu quyền không dò được bản ghi nào tồn tại.
- Lỗi khi kiểm tra quyền trả 500 `INTERNAL_ERROR` (fail closed), không bao giờ 200 hay 403.
- Mọi response 403 có envelope lỗi với `request_id` và `Cache-Control: no-store`.
- User chưa có role nào nhận 403 trên cả năm route. Sau khi deploy, không user nào tự được cấp quyền (kể cả user đã tồn tại). Operator chạy `go run ./cmd/rbac-bootstrap -admin-email <email>` từ `backend/` để cấp `admin` cho một user active; xem [README](../README.md). Sau đó admin gán role cho user khác qua `PUT /api/v1/users/:id/roles`, xem [RBAC](rbac.md).

## SQL

Mọi giá trị (id, status, `category_id`, `tag_id`, limit, offset, dữ liệu ghi) đi qua tham số `$n`. Mọi truy vấn đọc và ghi trên `contents` có `deleted_at IS NULL`: `ByID`, câu `COUNT(*)` và câu trang của List (cả hai biến thể có và không có `status`, là chuỗi cố định), `UPDATE` của PATCH và `UPDATE` của DELETE. Create không đổi: `INSERT` vẫn đụng `contents_slug_key`, nên slug của dòng đã xóa mềm trả 409.

PATCH là một câu: `UPDATE contents SET title = COALESCE($2, title), slug = COALESCE($3, slug), body = COALESCE($4, body), status = COALESCE($5, status), updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING ...`. Field vắng truyền NULL nên giữ giá trị cũ; `body` rỗng là giá trị khác NULL nên được ghi. Không có dòng trả `ErrNotFound`. DELETE là `UPDATE contents SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`; 0 dòng bị ảnh hưởng trả `ErrNotFound`.

Bộ lọc liên kết là hai đoạn cố định `AND EXISTS (SELECT 1 FROM content_categories WHERE content_id = contents.id AND category_id = $n)` và tương tự với `content_tags`, đặt chung điều kiện cho câu `COUNT(*)` và câu trang. Content chỉ đọc hai bảng liên kết, không `JOIN` và không đọc `categories` hay `tags` (ngoại lệ X1, xem [Taxonomy](taxonomy.md)).

Mệnh đề `ORDER BY` lấy từ bảng cố định trong `postgres/repository.go`, khóa là cặp `(sort, order)` đã qua service; cặp ngoài bảng trả lỗi, không ghép chuỗi của client vào SQL. `COUNT(*)` và truy vấn trang chạy là hai câu riêng với cùng điều kiện lọc, không trong một transaction, nên `total` có thể lệch một chút nếu có ghi đồng thời.

## Test

- `go test ./internal/modules/content/...`: service (repository giả, có xóa mềm) và `contenthttp` (`httptest`, `Auth()`/`CSRF()` giả). Phủ cả PATCH (cập nhật từng phần, `body` rỗng, `null`, payload không có field, code lỗi như POST, 404, 409, id sai, body quá 1 MiB) và DELETE (204 không body, DELETE lần hai 404, GET/list không còn bản ghi, slug vẫn bị giữ), cùng `Cache-Control: no-store` trên mọi response. Không cần database.
- `contenthttp/handler_test.go` còn phủ phân quyền với `Authorizer` giả: mỗi route hỏi đúng một permission của nó cho đúng user; thiếu quyền trả 403 kèm envelope và `no-store`, không chạm repository; 403 trước 400/404 với `id` sai hoặc không tồn tại; CSRF/Origin sai và không có session không bao giờ hỏi authorizer; lỗi authorizer trả 500 không lộ chi tiết.
- `internal/app/content_authz_test.go`: dựng router thật với `rbac.AuthorizationService` trên `PermissionChecker` giả, gán role cho user đăng nhập qua `rbac.SystemRoles()` nên ma trận admin/editor/viewer lấy từ mapping trong code. Phủ từng permission riêng cho GET/POST/PATCH/DELETE (thiếu quyền: 403, bản ghi không đổi), user không role (403 kể cả `id` sai/không tồn tại, trong khi user có quyền nhận 400/404), editor không DELETE, viewer chỉ đọc, role tên `admin` không có mapping bị từ chối, và viewer cộng role tùy chỉnh `content.delete` cho quyền hợp.
- `internal/app/content_auth_csrf_test.go`: dựng `NewRouter` như `cmd/api` với `Auth()`/`CSRF()` thật từ `identityhttp.New`, đăng nhập thật qua `/api/v1/auth/login` (repository identity và content trong memory), user giữ role `admin` của hệ thống. Phủ: chưa đăng nhập thì GET/POST/PATCH/DELETE trả 401; đã đăng nhập mà thiếu token, sai token, Origin lạ, hoặc thiếu cả Origin lẫn Referer thì POST, PATCH và DELETE trả 403, không đổi gì và checker quyền chưa được gọi; POST hợp lệ trả 201, rồi list và GET theo id trả 200; PATCH hợp lệ trả 200, DELETE trả 204, sau đó GET theo id và list không còn bản ghi. Không cần database.
- `postgres/repository_integration_test.go`: chạy khi export `IDENTITY_TEST_DATABASE_URL` tới `golang_core_test` local, mỗi test một schema ngẫu nhiên rồi drop đúng schema đó, như identity. Phủ create, slug trùng, get/404, phân trang (total 0, vượt trang cuối, tie-break qua các trang), lọc status, đủ tổ hợp sort/order, chuỗi SQL trong sort/order/status, và migration Up rồi Down trên schema ngẫu nhiên. Phần v2: PATCH từng phần (`updated_at` tăng, `created_at` giữ nguyên, `body` rỗng), PATCH 404 trên bản ghi thiếu hoặc đã xóa mềm, PATCH 409 (slug của dòng khác hoặc dòng đã xóa mềm) mà không đổi dòng, slug của chính dòng không xung đột, DELETE đặt `deleted_at` nhưng dòng còn trong bảng và `updated_at`/`created_at` giữ nguyên, DELETE lần hai 404, `ByID`/List/count loại bản ghi đã xóa (có và không có `status`), Create với slug đã xóa mềm trả `ErrSlugExists`, và migration soft delete: áp migration đầu, thêm dữ liệu, Up giữ dữ liệu với `deleted_at = NULL`, xóa mềm một dòng, Down giữ nguyên các cột v1 và dòng đã xóa hiện lại. Không đặt biến này thì test skip.
- Bộ lọc `category_id`/`tag_id`: `content/list_filter_test.go` (service), `contenthttp/list_filter_test.go` (parse query, giá trị đầu của tham số lặp lại, code `uuid`) và `postgres/list_filter_integration_test.go` (PostgreSQL thật: chỉ liên kết trực tiếp, AND, UUID không tồn tại trả danh sách rỗng, loại content xóa mềm, kết hợp với `status`, sort và phân trang). Hành trình HTTP đầy đủ qua router thật nằm ở E2E nghiệm thu `internal/app/taxonomy_e2e_integration_test.go` ([Taxonomy](taxonomy.md), mục Test).
