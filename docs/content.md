# Content

Module `internal/modules/content` là module nghiệp vụ đầu tiên của CMS. API có mười bốn route (cùng hai route liên kết media ở mục "Media của content"): năm thao tác tạo, xem chi tiết, xem danh sách, sửa từng phần (PATCH) và xóa mềm (DELETE), sáu route chuyển trạng thái (`publish`, `schedule`, `cancel-schedule`, `unpublish`, `archive`, `restore`) trên vòng đời bốn trạng thái, cùng ba route thùng rác. Mỗi route đòi một permission RBAC (mục Phân quyền); sáu route chuyển trạng thái đòi `content.publish`. Danh sách lọc được theo category và tag (`category_id`, `tag_id`); category, tag và liên kết với content do module [Taxonomy](taxonomy.md) quản lý. Worker trong `cmd/api` tự đăng nội dung `scheduled` đến hạn (mục "Worker đăng theo lịch"). Hai route đọc công khai `GET /api/v1/public/contents` và `GET /api/v1/public/contents/:slug` chỉ trả nội dung `published` (mục "Public Content Read API"). Ba route thùng rác (mục "Khôi phục, xóa vĩnh viễn và danh sách đã xóa"): `undelete` và `GET /contents/deleted` đòi `content.restore`, `purge` đòi `content.purge`. Hai route public và route giao media công khai có rate limit theo IP (mục Public Content Read API). Chưa có quy trình phê duyệt hay tìm kiếm. `admin/` có màn Content (danh sách, form, vòng đời, gắn nhãn, media và thùng rác), xem [Admin](../admin/README.md). Role và phép gán role do API quản lý RBAC xử lý, xem [RBAC](rbac.md). Module theo quy ước ba lớp ở [Mở rộng core](extending.md).

## Vòng đời

Mỗi bản ghi có đúng một trong bốn trạng thái. `scheduled_at` và `published_at` luôn khớp trạng thái (CHECK `contents_lifecycle_check`).

| Trạng thái | Ý nghĩa | `scheduled_at` | `published_at` | Có trên Public API |
| --- | --- | --- | --- | --- |
| `draft` | Bản nháp. POST luôn tạo trạng thái này; `cancel-schedule`, `unpublish` và `restore` đưa về đây | `null` | `null` | không |
| `scheduled` | Hẹn đăng vào một thời điểm sau lúc đặt lịch | thời điểm hẹn | `null` | không, kể cả khi `scheduled_at` đã qua và worker chưa đăng |
| `published` | Đã đăng | `null` | thời điểm đăng | có |
| `archived` | Lưu trữ | `null` | `null` | không |

Bảng trạng thái nguồn của từng route nằm ở mục "Chuyển trạng thái". Ngoài sáu route đó, chỉ worker đổi trạng thái, và chỉ theo một hướng: `scheduled` đến hạn sang `published`.

**Quyết định K1: POST chỉ tạo `draft`, PATCH không đổi trạng thái.**

- POST nhận `status` thiếu, `""` hoặc `"draft"`. Mọi giá trị khác (`published`, `scheduled`, `archived`, giá trị lạ) trả 400 `VALIDATION_ERROR`, field `status`, code `oneof`, và không tạo bản ghi.
- PATCH không bao giờ ghi `status`, `scheduled_at` hay `published_at`. `status` gửi lên chỉ được so với trạng thái hiện tại: khác nhau trả 400 `status`/`oneof` và dòng không đổi, bằng nhau thì bỏ qua và các field còn lại vẫn được áp dụng. PATCH `title` trên bản ghi `published` giữ `status` và `published_at`, và tiêu đề mới hiện ngay trên Public API.
- Muốn đổi trạng thái dùng sáu route ở mục "Chuyển trạng thái". Danh sách `GET /contents` lọc được theo cả bốn giá trị của `status` (`?status=draft|scheduled|published|archived`), giá trị khác trả 400 `oneof`.

**Lưu trữ (`archive`) khác xóa mềm (`DELETE`).**

| | `archived` | Xóa mềm |
| --- | --- | --- |
| Cách đặt | `POST /:id/archive` (từ `draft`, `scheduled`, `published`) | `DELETE /:id` (từ mọi trạng thái) |
| Admin API | GET, PATCH và danh sách (`?status=archived`) vẫn thấy | GET, PATCH, sáu route chuyển trạng thái trả 404; danh sách không có |
| Hoàn tác | `POST /:id/restore` đưa về `draft` | `POST /:id/undelete` (mục "Khôi phục, xóa vĩnh viễn...") |
| Public API | ẩn | ẩn |
| Slug | vẫn bị giữ | vẫn bị giữ: POST hoặc PATCH dùng lại slug trả 409 |

## Package

| Package | Nội dung |
| --- | --- |
| `content` | `Content`, `Status`, `ListParams`, `ListResult`, `UpdateParams`, `Repository` (`Create`, `ByID`, `List`, `Update`, `Delete` và sáu phép chuyển trạng thái `Publish`, `Schedule`, `CancelSchedule`, `Unpublish`, `Archive`, `Restore`), `Transition` (bảng trạng thái nguồn), `ErrNotFound`, `ErrSlugExists`, `ErrInvalidState`, `Service` (kiểm tra và chuẩn hóa input, dịch sentinel sang `*apperror.Error`). Không import Gin, pgx, `net/http` hay identity |
| `content/postgres` | `New(pool)`. SQL tham số hóa, map lỗi pgx sang sentinel |
| `content/contenthttp` | `New(service, auth, csrf, authz)` và `Register(api)`. `auth` và `csrf` là `gin.HandlerFunc` do `cmd/api` truyền vào từ `Auth()` và `CSRF()`; `authz` là `rbachttp.Authorizer`, ở production là `*rbac.AuthorizationService`. Package import `rbac` và `rbachttp` (permission và middleware), không import identity |

Nối dây ở `cmd/api/main.go` (`contentpg.New(pool)` → `content.NewService` → `rbac.NewAuthorizationService(rbacpg.New(pool))` → `contenthttp.New(service, auth.Auth(), auth.CSRF(), authz)`) và `app.NewRouter(..., auth, contentAPI)`. Handler `nil` thì `NewRouter` bỏ qua.

## Dữ liệu

Bảng `contents` (migration `backend/migrations/20261114000100_content.sql`, cột `deleted_at` thêm bởi `20261117000100_content_soft_delete.sql`, vòng đời bốn trạng thái và hai cột thời điểm thêm bởi `20261119000100_content_lifecycle.sql`):

| Cột | Kiểu | Ràng buộc |
| --- | --- | --- |
| `id` | `uuid` | khóa chính, `gen_random_uuid()` |
| `title` | `text` | không rỗng sau trim, tối đa 255 ký tự (CHECK `contents_title_check`) |
| `slug` | `text` | unique `contents_slug_key`, khớp `^[a-z0-9-]+$`, tối đa 255 (CHECK `contents_slug_check`) |
| `body` | `text` | mặc định `''`; HTML đã sanitize khi ghi (xem mục Định dạng body) |
| `status` | `text` | `draft` (mặc định), `scheduled`, `published` hoặc `archived` (CHECK `contents_status_check`) |
| `scheduled_at` | `timestamptz` | NULL; khác NULL khi và chỉ khi `status = scheduled` (CHECK `contents_lifecycle_check`) |
| `published_at` | `timestamptz` | NULL; khác NULL khi và chỉ khi `status = published` (cùng CHECK) |
| `created_at`, `updated_at` | `timestamptz` | mặc định `now()` |
| `deleted_at` | `timestamptz` | NULL; khác NULL nghĩa là đã xóa mềm. Không có trong `Content` và không bao giờ có trong response |

Index `contents_status_created_at_idx (status, created_at DESC, id DESC)` hỗ trợ lọc theo status với sort mặc định. Down của migration đầu chỉ `DROP TABLE contents`; không chạy trên database có dữ liệu.

Migration `20261117000100_content_soft_delete.sql`: Up `ALTER TABLE contents ADD COLUMN deleted_at timestamptz NULL`; Down `ALTER TABLE contents DROP COLUMN deleted_at`. Up giữ nguyên mọi dòng hiện có với `deleted_at = NULL`. Không có trigger: `updated_at` do câu `UPDATE` của PATCH đặt. Ràng buộc `contents_slug_key` và index trên giữ nguyên.

**Giới hạn của Down:** xóa cột `deleted_at` làm mất trạng thái xóa mềm, nên mọi bản ghi đã xóa mềm xuất hiện lại như bản ghi bình thường (các cột v1 giữ nguyên). Vì vậy không chạy Down trên database có dữ liệu thật; nếu buộc phải chạy, sao lưu và ghi lại id các bản ghi đã xóa trước.

Migration `20261119000100_content_lifecycle.sql` (Up): bỏ `contents_status_check` hai giá trị, thêm hai cột `scheduled_at` và `published_at` (`timestamptz NULL`), đặt `published_at = updated_at` cho các dòng `published` có sẵn, thêm lại `contents_status_check` với bốn giá trị, thêm `contents_lifecycle_check` và partial index `contents_scheduled_at_idx (scheduled_at, id) WHERE status = 'scheduled' AND deleted_at IS NULL` cho worker. Không có migration nào khác trong P08 (Public API dùng `contents_slug_key` sẵn có).

**Giới hạn của Down (lifecycle):** Down làm mất thông tin vòng đời. Dòng `scheduled` và `archived` thành `draft`, lịch hẹn, trạng thái lưu trữ và `published_at` bị bỏ cùng hai cột, rồi `contents_status_check` quay về hai giá trị. Dòng `published` giữ `published` nhưng mất thời điểm đăng. Không chạy Down trên database dev hoặc database có dữ liệu. Down chỉ chạy trong test integration của `content/postgres`, trong schema ngẫu nhiên do chính test tạo; test E2E ở `internal/app` và smoke chỉ chạy Up.

Client không đặt được `id`, timestamp, `scheduled_at`, `published_at` và `deleted_at` qua POST hay PATCH: các field đó và mọi field JSON lạ bị bỏ qua. `scheduled_at` chỉ được đặt bởi route `schedule`, `published_at` chỉ được đặt bởi route `publish` hoặc worker; các route chuyển trạng thái còn lại và worker đặt lại chúng về `null` khi trạng thái không còn cần. Timestamp trả về dạng RFC 3339 UTC.

## Route

Tất cả route yêu cầu session. Không có session hoặc session hết hạn trả 401 `UNAUTHORIZED`. Mọi POST (kể cả sáu route chuyển trạng thái), PATCH và DELETE còn qua `CSRF()`: thiếu hoặc sai `X-CSRF-Token`, hoặc Origin khác `APP_ORIGIN`, trả 403 `FORBIDDEN`. Cuối cùng mỗi route qua `RequirePermission` (mục Phân quyền): thiếu quyền trả 403 `FORBIDDEN`. Lỗi theo envelope ở [Hợp đồng HTTP](http.md).

Mọi response của route Content, kể cả 401 và 403, có header `Cache-Control: no-store`.

| Method | Path | Xác thực | Thành công | Lỗi |
| --- | --- | --- | --- | --- |
| POST | `/api/v1/contents` | `Auth()`, `CSRF()`, `content.create` | 201 `{"data": <content>}` | 400, 401, 403, 409 |
| GET | `/api/v1/contents/:id` | `Auth()`, `content.read` | 200 `{"data": <content>}` | 400, 401, 403, 404 |
| PATCH | `/api/v1/contents/:id` | `Auth()`, `CSRF()`, `content.update` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409 |
| DELETE | `/api/v1/contents/:id` | `Auth()`, `CSRF()`, `content.delete` | 204, không có body | 400, 401, 403, 404 |
| POST | `/api/v1/contents/:id/undelete` | `Auth()`, `CSRF()`, `content.restore` | 200 `{"data": <content>}` | 400, 401, 403, 404 |
| DELETE | `/api/v1/contents/:id/purge` | `Auth()`, `CSRF()`, `content.purge` | 204, không có body | 400, 401, 403, 404, 409 |
| GET | `/api/v1/contents/deleted` | `Auth()`, `content.restore` | 200 `{"data":{"items":[...],"pagination":{...}}}` | 400, 401, 403 |
| GET | `/api/v1/contents` | `Auth()`, `content.list` | 200 `{"data":{"items":[...],"pagination":{...}}}` | 400, 401, 403 |
| POST | `/api/v1/contents/:id/publish` | `Auth()`, `CSRF()`, `content.publish` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409, 500 |
| POST | `/api/v1/contents/:id/schedule` | `Auth()`, `CSRF()`, `content.publish` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409, 500 |
| POST | `/api/v1/contents/:id/cancel-schedule` | `Auth()`, `CSRF()`, `content.publish` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409, 500 |
| POST | `/api/v1/contents/:id/unpublish` | `Auth()`, `CSRF()`, `content.publish` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409, 500 |
| POST | `/api/v1/contents/:id/archive` | `Auth()`, `CSRF()`, `content.publish` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409, 500 |
| POST | `/api/v1/contents/:id/restore` | `Auth()`, `CSRF()`, `content.publish` | 200 `{"data": <content>}` | 400, 401, 403, 404, 409, 500 |

Content luôn có đúng chín field, trong mọi response của POST, GET, danh sách, PATCH và sáu route chuyển trạng thái. `scheduled_at` và `published_at` là `null` hoặc RFC 3339 UTC (đuôi `Z`), không bao giờ vắng:

```json
{"id":"123e4567-e89b-42d3-a456-426614174000","title":"My first post","slug":"my-first-post","body":"","status":"draft","scheduled_at":null,"published_at":null,"created_at":"2026-11-14T12:00:00Z","updated_at":"2026-11-14T12:00:00Z"}
```

Ví dụ một bản ghi `published`: `"status":"published","scheduled_at":null,"published_at":"2026-11-20T01:30:00Z"`; một bản ghi `scheduled`: `"status":"scheduled","scheduled_at":"2026-12-01T00:00:00Z","published_at":null`.

### POST

Body `{"title","slug","body?","status?"}`, tối đa 1 MiB (vượt quá trả 400 `VALIDATION_ERROR`).

| Field | Quy tắc | Code lỗi |
| --- | --- | --- |
| `title` | trim hai đầu; rỗng sau trim; tối đa 255 ký tự Unicode; không chứa NUL | `required`, `max`, `format` |
| `slug` | bắt buộc; `^[a-z0-9-]+$`; tối đa 255; không tự chuyển đổi | `required`, `format`, `max` |
| `body` | thiếu thì `""`; không chứa NUL; được sanitize trước khi lưu | `format` |
| `status` | thiếu, `""` hoặc `"draft"` thì tạo `draft`; mọi giá trị khác (`published`, `scheduled`, `archived`, giá trị lạ) bị từ chối và không tạo bản ghi | `oneof` |

JSON hỏng hoặc sai kiểu cũng là 400 (sai kiểu có code `type`). Slug đã tồn tại trả 409 `CONFLICT`: PostgreSQL báo `23505` trên `contents_slug_key`, adapter đổi thành `ErrSlugExists`, service đổi thành `apperror.Conflict`.

### Định dạng body và chống XSS

`body` là HTML đã sanitize, do trình soạn rich-text của admin (Tiptap) tạo ra. `content.Service` sanitize ở `Create` và `Update` (sau bước kiểm NUL và media), trước khi gọi repository, nên mọi client ghi qua API đều bị lọc, không chỉ admin. Allowlist (`bluemonday`): `p, br, strong, em, u, s, code, pre, blockquote, h1-h3, ul, ol, li, hr`, `a[href]` (scheme `http`, `https`, `mailto`, `tel`, `media`; thêm `rel="noreferrer"`), và `style="text-align: left|center|right|justify"` trên `p, h1-h3`. Mọi thứ khác (`script`, `iframe`, thuộc tính `on*`, `javascript:`, style khác) bị bỏ. Public API trả nguyên giá trị đã lưu.

- Bản ghi lưu trước khi có sanitize không được lọc lại; cần backfill riêng nếu có dữ liệu cũ (ngoài phạm vi, chưa có migration).
- Body cũ là text thường: khi mở bằng editor, Tiptap bọc thành `<p>...</p>` và các xuống dòng bị gộp. Lưu lại sẽ ghi HTML này.
- Editor trống gửi `""` (admin chuẩn hóa `<p></p>` về chuỗi rỗng).

### GET `/:id`

`id` phải đúng dạng UUID `8-4-4-4-12` (hoa hay thường đều nhận), nếu không trả 400 với `details[].field = "id"`, code `uuid`. Không có bản ghi, hoặc bản ghi đã xóa mềm, trả 404 `NOT_FOUND`.

### PATCH `/:id`

Cập nhật từng phần. Body là JSON object với bất kỳ field nào trong `title`, `slug`, `body`, `status`, tối đa 1 MiB. Field vắng giữ nguyên giá trị đang lưu. Mỗi field gửi lên theo đúng quy tắc và code lỗi của POST (bảng POST ở trên; `title` được trim trước khi lưu). Khác POST: `status` gửi lên là `""` bị từ chối `oneof` (POST coi `""` là vắng và dùng `draft`). **PATCH không bao giờ đổi `status`, `scheduled_at` hay `published_at`.** `status` gửi lên chỉ được so với trạng thái hiện tại: bằng nhau thì bỏ qua (các field còn lại vẫn được áp dụng), khác nhau thì 400 `oneof`, ví dụ `draft` sang `published` hay `published` sang `draft`. Muốn đổi trạng thái dùng sáu route chuyển trạng thái bên dưới.

| Tình huống | Kết quả |
| --- | --- |
| Gửi `"body": ""` | 200, body được đặt thành chuỗi rỗng |
| `status` bằng trạng thái hiện tại của bản ghi, hoặc không gửi `status` | 200; `status`, `scheduled_at`, `published_at` giữ nguyên (PATCH `title` trên bản ghi `published` giữ `published_at`) |
| `status` khác trạng thái hiện tại, hoặc không thuộc bốn trạng thái | 400 `VALIDATION_ERROR`, field `status`, code `oneof`; dòng không đổi |
| Field là JSON `null` (`title`, `slug`, `body` hoặc `status`) | 400 `VALIDATION_ERROR`, `details[].field` là tên field, code `required`. Không có nghĩa "xóa giá trị" |
| Không có field nào cập nhật được (`{}`, hoặc chỉ `id`, `created_at`, `updated_at`, `deleted_at`, field lạ) | 400 `VALIDATION_ERROR`, không có `details` |
| Field sai kiểu JSON | 400, `details[].field` là tên field, code `type` |
| JSON hỏng, không phải object, `null` ở gốc, vượt 1 MiB | 400 `VALIDATION_ERROR` |
| `id` không đúng dạng UUID | 400, field `id`, code `uuid` |
| `slug` trùng bản ghi khác, kể cả bản ghi đã xóa mềm | 409 `CONFLICT` |
| `slug` bằng slug hiện tại của chính bản ghi đó | 200, không phải xung đột |
| Không có bản ghi hoặc bản ghi đã xóa mềm | 404 `NOT_FOUND` |

**Thứ tự kiểm tra của PATCH**: quyền (403) → ở handler: JSON hỏng, sai kiểu và field là `null` (code `required`) → `id` sai dạng (400, code `uuid`) → không có field cập nhật được (400, không có `details`) → luật của field (400, gom mọi field lỗi trong một response, kể cả `status` ngoài bốn trạng thái) → khi có `status`: không có bản ghi (404, đứng trước so sánh) rồi `status` khác trạng thái hiện tại (400 `oneof`) → database: không có bản ghi (404), `slug` trùng (409). Việc so `status` là một lần đọc trước câu `UPDATE`, không nằm trong cùng transaction với nó. Khi cả `id` và body đều không hợp lệ, lỗi ở handler (JSON hỏng, sai kiểu, field `null`) được báo trước lỗi `id`, còn lỗi `id` được báo trước lỗi không có field cập nhật được và lỗi luật field; status luôn là 400.

PATCH hợp lệ luôn đặt `updated_at = now()`, kể cả khi giá trị gửi lên bằng giá trị cũ, và không đổi `id`, `created_at`. PATCH bị từ chối (400, 404, 409) không đổi dòng nào, `updated_at` giữ nguyên. Response 200 là content đã cập nhật, không có `deleted_at`.

Request và response:

```http
PATCH /api/v1/contents/123e4567-e89b-42d3-a456-426614174000
X-CSRF-Token: <token>
Content-Type: application/json

{"title":"  New title  ","body":""}
```

```json
{"data":{"id":"123e4567-e89b-42d3-a456-426614174000","title":"New title","slug":"my-first-post","body":"","status":"draft","scheduled_at":null,"published_at":null,"created_at":"2026-11-14T12:00:00Z","updated_at":"2026-11-17T06:30:00Z"}}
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
- Slug vẫn bị giữ: POST hoặc PATCH dùng slug đó trả 409, vì `contents_slug_key` vẫn áp dụng cho dòng đã xóa mềm. Chưa có khôi phục hay xóa vĩnh viễn; muốn dùng lại slug thì khôi phục (`undelete`) hoặc xóa vĩnh viễn (`purge`), xem mục kế tiếp.

### Khôi phục, xóa vĩnh viễn và danh sách đã xóa

Ba route Admin: `undelete` và `GET /contents/deleted` dùng `content.restore`, `purge` dùng `content.purge`. Sau migration `20261128000100` phải chạy `permission-sync`; role giữ `content.delete` trước đó được migration cấp cả hai quyền mới. `Auth()`, `CSRF()` cho hai route ghi; mọi response có `Cache-Control: no-store`; 403 đứng trước 400/404. Route `undelete` khác `POST /:id/restore` (archived → draft).

| Method | Path | Thành công | Lỗi |
| --- | --- | --- | --- |
| POST | `/api/v1/contents/:id/undelete` | 200 `{"data": <content>}` | 400, 401, 403, 404 |
| DELETE | `/api/v1/contents/:id/purge` | 204, không có body | 400, 401, 403, 404, 409 |
| GET | `/api/v1/contents/deleted?page=&per_page=` | 200 `{"data":{"items":[...],"pagination":{...}}}` | 400, 401, 403 |

- **undelete**: đặt `deleted_at = NULL` và `updated_at = now()`; giữ nguyên `status`, `scheduled_at`, `published_at`. Bản ghi `scheduled` đã quá hạn được worker đăng ở chu kỳ kế tiếp; bản ghi `published` hiện lại ở route public. Bản ghi chưa xóa mềm hoặc không có trả 404.
- **purge**: `DELETE` dòng vĩnh viễn, không hoàn tác, chỉ khi `deleted_at IS NOT NULL`. Bản ghi chưa xóa mềm hoặc không có trả 404 (không bao giờ xóa bản ghi đang sống). Còn media tham chiếu (`content_media.content_id ... ON DELETE RESTRICT`) trả 409 `CONFLICT` và dòng không đổi; gỡ liên kết media trước. Liên kết category và tag cascade. Sau purge slug dùng lại được.
- **list deleted**: cùng phân trang như list (`page`, `per_page`, mặc định 1 và 20, tối đa 100), sắp theo `deleted_at DESC, id DESC`. Mỗi item là content chín field cộng `deleted_at` (RFC 3339 UTC). Chỉ route này có `deleted_at`; DTO content thường không bao giờ lộ nó.
- Slug của dòng đã xóa mềm vẫn bị giữ tới khi purge.
- **Màn admin**: `/contents/trash` (nút Trash trong `ContentList`), route và nút Trash chỉ hiện với `content.restore`, nút Delete permanently chỉ hiện với `content.purge`. Danh sách phân trang theo `deleted_at`; Restore gọi `undelete` không cần xác nhận; Delete permanently luôn mở Modal xác nhận và chỉ Confirm mới gọi `purge`. 409 hiện thông báo còn media gắn vào, 404 tải lại danh sách. Chưa có xem chi tiết, chọn nhiều hàng hay dọn sạch thùng rác.

### Chuyển trạng thái

Sáu route `POST /api/v1/contents/:id/<tên>` đổi trạng thái của một bản ghi. Thành công trả 200 với content chín field, `updated_at` mới. Bảng sau là luật của repository (một `UPDATE` có điều kiện trên trạng thái nguồn, nên hai request song song không cùng thắng):

| Route | Trạng thái nguồn | Kết quả | `scheduled_at` | `published_at` |
| --- | --- | --- | --- | --- |
| `publish` | `draft`, `scheduled` | `published` | `null` | thời điểm hiện tại |
| `schedule` | `draft`, `scheduled` | `scheduled` | thời điểm trong body | `null` |
| `cancel-schedule` | `scheduled` | `draft` | `null` | `null` |
| `unpublish` | `published` | `draft` | `null` | `null` |
| `archive` | `draft`, `scheduled`, `published` | `archived` | `null` | `null` |
| `restore` | `archived` | `draft` | `null` | `null` |

Trạng thái nguồn không nằm trong bảng trả 409 `CONFLICT`, dòng không đổi, và response không có `details`. Mỗi cặp (route, trạng thái nguồn) ngoài bảng là một 409.

- `publish`, `cancel-schedule`, `unpublish`, `archive`, `restore` bỏ qua request body (kể cả khi không phải JSON).
- `schedule` đọc body `{"scheduled_at": "<RFC 3339>"}`, tối đa 1 MiB. Thời điểm phải có múi giờ (`2026-12-01T09:00:00+07:00` hoặc `...Z`, cho phép phần giây thập phân) và được lưu dạng UTC. Lỗi luôn có field `scheduled_at` và không lặp lại giá trị client gửi: thiếu key hoặc `null` là `required`, không phải chuỗi là `type`, chuỗi không phải RFC 3339 là `format`, thời điểm không sau lúc hiện tại là `min`. JSON hỏng, body rỗng hay quá 1 MiB là 400 `VALIDATION_ERROR` như các route khác. Gọi `schedule` trên bản ghi đang `scheduled` hẹn lại: `scheduled_at` đổi sang giá trị mới.
- `:id` hoa hay thường đều nhận. Bản ghi không có hoặc đã xóa mềm trả 404 `NOT_FOUND`, kể cả khi trạng thái hiện tại không phải nguồn của route (404 đứng trước 409).

Thứ tự kiểm tra: `Auth()` (401) → `CSRF()` (403, chưa hỏi quyền) → `RequirePermission(content.publish)` (403) → `:id` sai dạng (400, field `id`, code `uuid`; ở `schedule` đứng trước khi đọc body, nên không bao giờ báo cùng lỗi body) → body của `schedule` (400) → thời điểm không ở tương lai (400 `min`) → database: 404, rồi 409. Mọi response, kể cả 400, 401, 403, 404, 409 và 500, có `Cache-Control: no-store`; lỗi theo envelope có `request_id`.

```http
POST /api/v1/contents/123e4567-e89b-42d3-a456-426614174000/schedule
X-CSRF-Token: <token>
Content-Type: application/json

{"scheduled_at":"2026-12-01T09:00:00+07:00"}
```

```json
{"data":{"id":"123e4567-e89b-42d3-a456-426614174000","title":"My first post","slug":"my-first-post","body":"","status":"scheduled","scheduled_at":"2026-12-01T02:00:00Z","published_at":null,"created_at":"2026-11-14T12:00:00Z","updated_at":"2026-11-20T01:00:00Z"}}
```

### GET danh sách

| Query | Giá trị | Mặc định |
| --- | --- | --- |
| `page` | số nguyên từ 1 đến 10.000.000 | 1 |
| `per_page` | số nguyên từ 1 đến 100 | 20 |
| `status` | `draft`, `scheduled`, `published` hoặc `archived`; vắng thì không lọc | không lọc |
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

### Media của content

Hai route gắn media vào content (module Media sở hữu bản ghi media, xem [media-library](../backend/docs/media-library.md)):

| Method | Path | Xác thực | Thành công | Lỗi |
| --- | --- | --- | --- | --- |
| GET | `/api/v1/contents/:id/media` | `Auth()`, `content.read` | 200 `{"data":{"media":[{"media_id","role","position"}]}}` | 400, 401, 403, 404 |
| PUT | `/api/v1/contents/:id/media` | `Auth()`, `CSRF()`, `content.update` | 200, cùng shape | 400, 401, 403, 404, 409 |

`role` là `featured`, `gallery` hoặc `attachment`. Tối đa một `featured`; `(role, position)` và `(role, media_id)` không trùng; `position` bắt buộc, từ 0. PUT thay toàn bộ danh sách (`[]` xóa hết) nên client phải gửi lại cả các mục không sửa, kể cả `attachment`. Danh sách trả về sắp theo role (`featured`, `gallery`, `attachment`) rồi `position`.

## Phân quyền

Mỗi route gắn `rbachttp.RequirePermission(authz, perm)` lúc `Register`, nên permission ngoài catalog `panic` ngay khi dựng route (D2 của RBAC). Code Content không so tên role; quyền chỉ đến từ mapping role → permission trong database, là hợp của mọi role của user.

| Route | Permission | bundle `admin` | bundle `editor` | bundle `viewer` |
| --- | --- | --- | --- | --- |
| GET `/contents` | `content.list` | có | có | có |
| GET `/contents/:id` | `content.read` | có | có | có |
| POST `/contents` | `content.create` | có | có | không |
| PATCH `/contents/:id` | `content.update` | có | có | không |
| DELETE `/contents/:id` | `content.delete` | có | không | không |
| POST `/contents/:id/undelete`, GET `/contents/deleted` | `content.restore` | có | không | không |
| DELETE `/contents/:id/purge` | `content.purge` | có | không | không |
| POST `/contents/:id/publish`, `/schedule`, `/cancel-schedule`, `/unpublish`, `/archive`, `/restore` | `content.publish` | có | có | không |
| GET `/contents/:id/media` | `content.read` | có | có | có |
| PUT `/contents/:id/media` | `content.update` | có | có | không |

Ba cột `admin`, `editor`, `viewer` là các bundle fixture của test (`internal/modules/rbac/rbactest`), không phải role của sản phẩm: role built-in duy nhất là `developer`, có mọi permission theo tên role. Role tên `admin` không có mapping thì không có quyền nào.

Thứ tự middleware, ngay sau `noStore`:

- Đọc: `Auth()` → `RequirePermission(content.list` hoặc `content.read)` → handler.
- Ghi: `Auth()` → `CSRF()` → `RequirePermission(<perm>)` → handler.

Hệ quả:

- Không có session: 401. `CSRF()` chạy trước quyền, nên token hoặc Origin sai trả 403 mà không hỏi database về quyền, kể cả với user có đủ quyền.
- Quyền chạy trước handler, tức trước khi validate `id` (D1). User thiếu quyền nhận 403 `FORBIDDEN` cho `id` sai dạng hoặc không tồn tại, không phải 400/404. User có quyền vẫn nhận 400/404 như mô tả ở các mục dưới. Nhờ vậy user thiếu quyền không dò được bản ghi nào tồn tại.
- Lỗi khi kiểm tra quyền trả 500 `INTERNAL_ERROR` (fail closed), không bao giờ 200 hay 403.
- Mọi response 403 có envelope lỗi với `request_id` và `Cache-Control: no-store`.
- User chưa có role nào nhận 403 trên cả mười bốn route. Role tùy chỉnh chỉ có `content.update` (không có `content.publish`) cũng nhận 403 trên sáu route chuyển trạng thái. `content.publish` nằm trong catalog: sau khi deploy cần chạy `permission-sync` để permission có trong database trước khi gán cho role tùy chỉnh, xem [RBAC](rbac.md). Sau khi deploy, không user nào tự được cấp quyền (kể cả user đã tồn tại). Operator chạy `go run ./cmd/permission-sync -grant-developer <email>` từ `backend/` để cấp `developer` cho một user active; xem [README](../README.md). Sau đó developer tạo role tùy chỉnh và gán cho user khác qua `PUT /api/v1/users/:id/roles`, xem [RBAC](rbac.md).

## Public Content Read API

Hai route đọc không cần đăng nhập, tách khỏi Admin API (`/api/v1/contents`): `GET /api/v1/public/contents` và `GET /api/v1/public/contents/:slug`. Code ở `content/public.go` (`PublicRepository`, `PublicService`), `postgres/public.go` (thêm hai method vào `*Repository`) và `contenthttp/public.go` (`NewPublic(service)`, `Register(api)`), nối ở `cmd/api/main.go` qua tham số `registrars` của `app.NewRouter`. Không có migration hay index mới (slug đã có `contents_slug_key`).

- Không có `Auth()`, `CSRF()` hay `RequirePermission`: cookie session, nếu có, bị bỏ qua và không đổi kết quả. Chỉ method GET; POST/PUT/PATCH/DELETE trả 405 `METHOD_NOT_ALLOWED`.
- Rate limit: `GET`/`HEAD` trên `/api/v1/public/contents*` và `/api/v1/public/media/*` (gồm `/:id/file` và `/:id/variants/:variant`) đếm theo `ClientIP()` trong cửa sổ cố định 1 phút, `PUBLIC_RATE_LIMIT` request mỗi IP (mặc định 120, `0` tắt). Vượt ngưỡng trả 429 `RATE_LIMITED` ("Too many requests"), `Retry-After` (giây) và `Cache-Control: no-store`. Tính theo request, không theo byte; 405 không bị đếm; `/health` và `/ready` không bị giới hạn. In-memory một process: không chia sẻ giữa instance và reset khi restart. Sau reverse proxy phải đặt `TRUSTED_PROXIES`, nếu không mọi client dùng chung quota của IP proxy ([Identity](identity.md)).
- Chỉ trả content `status = 'published'` và `deleted_at IS NULL`. Hiển thị chỉ dựa vào `status`, không bao giờ vào `scheduled_at`. Bản ghi `scheduled` đã quá `scheduled_at` vẫn ẩn cho tới khi worker đăng (độ trễ cỡ một chu kỳ, mục "Worker đăng theo lịch"). Unpublish, archive hay xóa mềm có hiệu lực ở request kế tiếp.
- Mỗi item đúng năm field: `id`, `title`, `slug`, `body`, `published_at` (RFC 3339 UTC, không null). Không có `status`, `scheduled_at`, `created_at`, `updated_at`.
- Danh sách: `{"data":{"items":[...],"pagination":{"page","per_page","total","total_pages"}}}`, sắp xếp cố định `published_at DESC, id DESC`. Chỉ đọc `page` (mặc định 1, 1..10000000) và `per_page` (mặc định 20, 1..100): không phải số nguyên (kể cả rỗng) trả 400 `type`, ngoài khoảng trả 400 `min`/`max`. Mọi tham số khác (`status`, `sort`, `order`, `category_id`, `tag_id`...) bị bỏ qua. Trang vượt trang cuối trả `items: []` với metadata đúng.
- Chi tiết theo slug: slug rỗng, dài quá 255 byte, sai dạng `^[a-z0-9-]+$`, không tồn tại, hoặc thuộc content `draft`, `scheduled`, `archived`, đã xóa mềm đều trả cùng một 404 `NOT_FOUND` (cùng code và message, không có `details`); slug sai dạng bị loại trước khi chạm database. Handler không log hay trả lại slug.
- Mọi response (200, 400, 404, 405) có `Cache-Control: no-store`; lỗi dùng envelope chung với `request_id`. Header 405 đến từ một middleware toàn cục trong `internal/app/routes.go` chỉ áp cho hai đường dẫn này, vì Gin chỉ chạy middleware toàn cục cho 405.
- Chưa có rate limit cho hai route công khai (quyết định D10). Rate limit hiện có chỉ áp cho login ([Identity](identity.md)).
- SQL là chuỗi cố định, giá trị (`limit`, `offset`, slug) qua `$n`; `COUNT(*)` và truy vấn trang là hai câu riêng nên `total` có thể lệch nhẹ khi có ghi đồng thời.
- Test: `content/public_test.go`, `contenthttp/public_test.go`, `internal/app/public_routes_test.go` (router thật: không gọi `Auth()` hay authorizer, 405, `no-store`, Admin vẫn đòi session) chạy không cần database; `postgres/public_integration_test.go` và `internal/app/public_integration_test.go` cần `IDENTITY_TEST_DATABASE_URL`.

## Worker đăng theo lịch

Worker nằm trong tiến trình `cmd/api` (`internal/modules/content/publisher.go`), khởi động ngay sau khi pool database sẵn sàng. Nó chuyển bản ghi `scheduled` đã đến hạn (`scheduled_at <= now()`, chưa xóa mềm) sang `published`: `published_at = now()`, `scheduled_at = NULL`, `updated_at = now()`. Không có biến môi trường, route hay binary mới.

- Chu kỳ 30 giây (hằng `content.DefaultPublishInterval`, không cấu hình được); lượt đầu chạy ngay khi khởi động.
- Độ trễ đăng là **kỳ vọng**, không phải cam kết: khi worker và database hoạt động bình thường, một bản ghi đến hạn được đăng sau khoảng một chu kỳ (cỡ 30 giây, cộng thời gian xử lý lô). Không có độ trễ tối đa tuyệt đối: lượt chậm, lỗi database, nhiều bản ghi tồn đọng (mỗi lượt đăng nhiều lô) hoặc API đang tắt làm trễ thêm, và khi API chạy lại thì lượt đầu đăng phần tồn đọng.
- Mỗi lượt gồm các lô tuần tự, mỗi lô một transaction tối đa 50 dòng, theo `scheduled_at` rồi `id`, nghỉ 25 ms giữa hai lô; lô ít hơn 50 dòng kết thúc lượt. Một worker không bao giờ có hai lô chạy cùng lúc.
- Lô chọn dòng bằng `SELECT ... WHERE status = 'scheduled' AND scheduled_at <= now() AND deleted_at IS NULL ORDER BY scheduled_at, id LIMIT 50 FOR UPDATE SKIP LOCKED`, rồi một `UPDATE` cho đúng các id đó. `SKIP LOCKED` cho phép nhiều instance API chạy song song mà mỗi bản ghi chỉ được đăng một lần. Một transition thủ công đang giữ khóa dòng thì lô bỏ qua dòng đó; lô giữ khóa trước thì transition chờ, rồi nhận 409 nếu trạng thái nguồn không còn hợp lệ (ví dụ `cancel-schedule` sau khi đã `published`). `archive` vẫn thành công vì `published` là nguồn hợp lệ.
- Worker không có tác dụng phụ ngoài bảng `contents`: chỉ một `SELECT ... FOR UPDATE SKIP LOCKED` và một `UPDATE` trên `contents` trong một transaction. Không gọi dịch vụ ngoài, không gửi thông báo, không ghi bảng khác, không tạo route hay biến môi trường.
- Lô lỗi ghi một dòng log cố định `scheduled publish batch failed` với `cause_type`, và `sqlstate`/`constraint` khi hợp lệ; không có SQL, giá trị hay `Error()` của driver. Lượt chạy tiếp theo sau 30 giây. Lượt đã đăng được dòng nào ghi một dòng info chỉ có tổng số dòng (`count`).
- Shutdown: ngừng lượt và lô mới, `http.Server.Shutdown` và worker cùng chờ trong một giới hạn 10 giây. Lô đang chạy được hoàn tất; nếu chưa xong, context của lô bị hủy 2 giây trước hạn để transaction rollback (các dòng vẫn `scheduled`) kịp trong giới hạn. Exit code 0 khi cả hai dừng đúng hạn, 1 nếu HTTP shutdown lỗi hoặc worker chưa dừng. Pool đóng sau cùng.

## SQL

Mọi giá trị (id, status, `category_id`, `tag_id`, limit, offset, dữ liệu ghi) đi qua tham số `$n`. Ba câu thùng rác đi theo chiều ngược lại và đều tham số hóa: `UPDATE contents SET deleted_at = NULL, updated_at = now() WHERE id = $1 AND deleted_at IS NOT NULL`, `DELETE FROM contents WHERE id = $1 AND deleted_at IS NOT NULL` (lỗi khóa ngoại SQLSTATE 23001/23503 từ `content_media` thành `ErrReferenced`, 409) và danh sách `WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC, id DESC LIMIT $1 OFFSET $2`. Không cần migration. Mọi truy vấn đọc và ghi còn lại trên `contents` có `deleted_at IS NULL`: `ByID`, câu `COUNT(*)` và câu trang của List (cả hai biến thể có và không có `status`, là chuỗi cố định), `UPDATE` của PATCH và `UPDATE` của DELETE. Create không đổi: `INSERT` vẫn đụng `contents_slug_key`, nên slug của dòng đã xóa mềm trả 409.

PATCH là một câu: `UPDATE contents SET title = COALESCE($2, title), slug = COALESCE($3, slug), body = COALESCE($4, body), status = COALESCE($5, status), ... updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING ...`. Service không bao giờ gửi `status` (tham số `$5` luôn NULL), nên PATCH giữ nguyên `status`, `scheduled_at` và `published_at`; hai cột này chỉ đổi bằng các câu `UPDATE` có điều kiện của sáu phép chuyển trạng thái. Field vắng truyền NULL nên giữ giá trị cũ; `body` rỗng là giá trị khác NULL nên được ghi. Không có dòng trả `ErrNotFound`. DELETE là `UPDATE contents SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`; 0 dòng bị ảnh hưởng trả `ErrNotFound`.

Bộ lọc liên kết là hai đoạn cố định `AND EXISTS (SELECT 1 FROM content_categories WHERE content_id = contents.id AND category_id = $n)` và tương tự với `content_tags`, đặt chung điều kiện cho câu `COUNT(*)` và câu trang. Content chỉ đọc hai bảng liên kết, không `JOIN` và không đọc `categories` hay `tags` (ngoại lệ X1, xem [Taxonomy](taxonomy.md)).

Mệnh đề `ORDER BY` lấy từ bảng cố định trong `postgres/repository.go`, khóa là cặp `(sort, order)` đã qua service; cặp ngoài bảng trả lỗi, không ghép chuỗi của client vào SQL. `COUNT(*)` và truy vấn trang chạy là hai câu riêng với cùng điều kiện lọc, không trong một transaction, nên `total` có thể lệch một chút nếu có ghi đồng thời.

## Test

- `go test ./internal/modules/content/...`: service (repository giả, có xóa mềm) và `contenthttp` (`httptest`, `Auth()`/`CSRF()` giả). Phủ cả PATCH (cập nhật từng phần, `body` rỗng, `null`, payload không có field, code lỗi như POST, 404, 409, id sai, body quá 1 MiB) và DELETE (204 không body, DELETE lần hai 404, GET/list không còn bản ghi, slug vẫn bị giữ), cùng `Cache-Control: no-store` trên mọi response. Không cần database.
- `contenthttp/handler_test.go` còn phủ phân quyền với `Authorizer` giả: mỗi route hỏi đúng một permission của nó cho đúng user; thiếu quyền trả 403 kèm envelope và `no-store`, không chạm repository; 403 trước 400/404 với `id` sai hoặc không tồn tại; CSRF/Origin sai và không có session không bao giờ hỏi authorizer; lỗi authorizer trả 500 không lộ chi tiết.
- Publishing API: `content/status_rules_test.go` (POST chỉ nhận `draft`, PATCH so `status` với trạng thái hiện tại và không bao giờ gửi `status` xuống repository, 404 đứng trước so sánh, bộ lọc nhận bốn trạng thái), `contenthttp/publish_routes_test.go` (sáu route nhân mọi trạng thái nguồn: 200 với chín field hoặc 409 không đổi dòng; body của `schedule`; `:id` sai dạng, 404 kể cả sai nguồn, 401, CSRF/Origin sai không hỏi authorizer, thiếu `content.publish`, lỗi authorizer và repository trả 500; `no-store` và `request_id` trên mọi lỗi) và `internal/app/content_publish_authz_test.go` (router thật với `AuthorizationService` trên checker dựng từ bundle fixture `rbactest`: bundle admin và editor dùng được cả sáu route, viewer và user không role bị 403, custom role chỉ có `content.update` bị 403). Không cần database.
- `postgres/publishing_integration_test.go`, `postgres/list_filter_integration_test.go` và `postgres/lifecycle_integration_test.go`: trên PostgreSQL thật, lọc theo cả bốn trạng thái, PATCH không đổi trạng thái, các phép chuyển trạng thái. Chỉ chạy khi có `IDENTITY_TEST_DATABASE_URL`.
- Worker đăng theo lịch: `content/publisher_test.go` (repository giả, không cần database: lô 50/50/20 tuần tự có nghỉ, lượt đầu chạy ngay, không hai lô cùng lúc, hủy được kiểm trước mỗi lô và trong lúc nghỉ, lỗi lô log an toàn rồi chu kỳ sau vẫn chạy, các nhánh Shutdown), `cmd/api/shutdown_test.go` (exit code của shutdown chung giới hạn) và `postgres/publish_due_integration_test.go` (PostgreSQL thật: ma trận due/không due, giới hạn và thứ tự, tồn đọng 120 dòng qua worker, nhiều worker song song, đua với `cancel-schedule`/`archive`, hủy context giữa lô rồi rollback).
- E2E nghiệm thu P08 `internal/app/content_lifecycle_e2e_integration_test.go` (PostgreSQL thật, router của `cmd/api` với route Content, quản lý RBAC và route công khai, đăng nhập thật qua `/api/v1/auth/login`, schema ngẫu nhiên của `golang_core_test`, chỉ chạy Up, tự skip khi thiếu `IDENTITY_TEST_DATABASE_URL`). `TestIntegrationContentLifecycleAcceptance` gồm tám hành trình (số 1 đến 7 và 9): chưa đăng nhập (401 trên sáu route, hai route public không cần session); editor chạy vòng đời đầy đủ; mọi trạng thái nguồn và nguồn không hợp lệ (200 hoặc 409 không đổi dòng), xóa mềm 404, `id` sai, lỗi body của `schedule`; K1; phân quyền (viewer, role chỉ có `content.update`, user không role kể cả `id` sai); CSRF và Origin; worker (một lượt `PublishDue` và vòng lặp worker thật với chu kỳ một giờ, không chờ 30 giây); Public API. Mỗi bước kiểm content object đúng chín field và trạng thái trên Public API. Hành trình 8, `cancel-schedule` đồng thời qua HTTP so với một lượt worker nằm ở `TestIntegrationContentLifecycleCancelScheduleRacesWorker`: chỉ có hai kết quả hợp lệ (worker thắng: 409 và đã `published`; route thắng: 200, `draft`, không public). Bản ghi quá hạn trong test được tạo bằng một câu `UPDATE` trực tiếp trong schema ngẫu nhiên. Lệnh chạy ở [README](../README.md).
- `scripts/smoke.py` có hành trình vòng đời ngắn với binary thật: tạo content, publish, `GET /api/v1/public/contents/<slug>` không cookie trả 200, unpublish, cùng request trả 404.
- `internal/app/content_authz_test.go`: dựng router thật với `rbac.AuthorizationService` trên `PermissionChecker` giả, gán role cho user đăng nhập qua bundle fixture `rbactest` nên ma trận admin/editor/viewer lấy từ fixture, không phải role của sản phẩm. Phủ từng permission riêng cho GET/POST/PATCH/DELETE (thiếu quyền: 403, bản ghi không đổi), user không role (403 kể cả `id` sai/không tồn tại, trong khi user có quyền nhận 400/404), editor không DELETE, viewer chỉ đọc, role tên `admin` không có mapping bị từ chối, và viewer cộng role tùy chỉnh `content.delete` cho quyền hợp.
- `internal/app/content_auth_csrf_test.go`: dựng `NewRouter` như `cmd/api` với `Auth()`/`CSRF()` thật từ `identityhttp.New`, đăng nhập thật qua `/api/v1/auth/login` (repository identity và content trong memory), user giữ role fixture `admin` của `rbactest`. Phủ: chưa đăng nhập thì GET/POST/PATCH/DELETE trả 401; đã đăng nhập mà thiếu token, sai token, Origin lạ, hoặc thiếu cả Origin lẫn Referer thì POST, PATCH và DELETE trả 403, không đổi gì và checker quyền chưa được gọi; POST hợp lệ trả 201, rồi list và GET theo id trả 200; PATCH hợp lệ trả 200, DELETE trả 204, sau đó GET theo id và list không còn bản ghi. Không cần database.
- Thùng rác: `content/service_test.go` (service, repository giả), `internal/app/content_softdelete_test.go` (router thật: `content.delete`, CSRF, id sai, luồng xóa → list → undelete → purge, 409 khi còn media) và `postgres/softdelete_integration_test.go` (SQL thật: giữ status và mốc thời gian, 404 trên bản ghi sống, 409 không đổi dòng, slug được giải phóng sau purge).
- `postgres/repository_integration_test.go`: chạy khi export `IDENTITY_TEST_DATABASE_URL` tới `golang_core_test` local, mỗi test một schema ngẫu nhiên rồi drop đúng schema đó, như identity. Phủ create, slug trùng, get/404, phân trang (total 0, vượt trang cuối, tie-break qua các trang), lọc status, đủ tổ hợp sort/order, chuỗi SQL trong sort/order/status, và migration Up rồi Down trên schema ngẫu nhiên. Phần v2: PATCH từng phần (`updated_at` tăng, `created_at` giữ nguyên, `body` rỗng), PATCH 404 trên bản ghi thiếu hoặc đã xóa mềm, PATCH 409 (slug của dòng khác hoặc dòng đã xóa mềm) mà không đổi dòng, slug của chính dòng không xung đột, DELETE đặt `deleted_at` nhưng dòng còn trong bảng và `updated_at`/`created_at` giữ nguyên, DELETE lần hai 404, `ByID`/List/count loại bản ghi đã xóa (có và không có `status`), Create với slug đã xóa mềm trả `ErrSlugExists`, và migration soft delete: áp migration đầu, thêm dữ liệu, Up giữ dữ liệu với `deleted_at = NULL`, xóa mềm một dòng, Down giữ nguyên các cột v1 và dòng đã xóa hiện lại. Không đặt biến này thì test skip.
- Bộ lọc `category_id`/`tag_id`: `content/list_filter_test.go` (service), `contenthttp/list_filter_test.go` (parse query, giá trị đầu của tham số lặp lại, code `uuid`) và `postgres/list_filter_integration_test.go` (PostgreSQL thật: chỉ liên kết trực tiếp, AND, UUID không tồn tại trả danh sách rỗng, loại content xóa mềm, kết hợp với `status`, sort và phân trang). Hành trình HTTP đầy đủ qua router thật nằm ở E2E nghiệm thu `internal/app/taxonomy_e2e_integration_test.go` ([Taxonomy](taxonomy.md), mục Test).
