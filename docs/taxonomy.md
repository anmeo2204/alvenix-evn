# Taxonomy

Module `internal/modules/taxonomy` quản lý category (có cây cha-con), tag và liên kết giữa chúng với content. API có mười sáu route: bảy cho category, năm cho tag, bốn cho liên kết của một content. Mỗi route đòi một permission RBAC (mục Phân quyền). `admin/` có màn Categories (cây) và Tags, cùng bộ chọn nhãn trong form Content. Category sắp xếp tay theo từng cấp (nút Lên/Xuống). Chưa có category nhiều cha, sắp xếp theo tên hoặc ngày tạo, kéo thả, tìm kiếm hay xóa dây chuyền một cây. Module theo quy ước ba lớp ở [Mở rộng core](extending.md); route Content nằm ở [Content](content.md), phân quyền ở [RBAC](rbac.md).

## Package

| Package | Nội dung |
| --- | --- |
| `taxonomy` | `Category`, `Tag`, `Repository`, các sentinel (`ErrCategoryNotFound`, `ErrTagNotFound`, `ErrCategorySlugTaken`, `ErrTagSlugTaken`, `ErrParentNotFound`, `ErrCycle`, `ErrCategoryHasChildren`, `ErrContentNotFound`, `ErrCategoryRefNotFound`, `ErrTagRefNotFound`) và ba service: `CategoryService`, `TagService`, `ContentLinkService` (kiểm tra input, dịch sentinel sang `*apperror.Error`). Không import Gin, pgx, `net/http`, và không import module content |
| `taxonomy/postgres` | `New(pool)`. SQL tham số hóa, một advisory lock và các khóa dòng (mục Chiến lược đồng thời). Không import `content/postgres` hay `contenthttp` |
| `taxonomy/taxonomyhttp` | `NewCategoryHandler`, `NewTagHandler`, `NewContentLinkHandler`, mỗi handler có `Register(api)`. Nhận `auth`, `csrf` (`gin.HandlerFunc` do `cmd/api` truyền từ `Auth()` và `CSRF()`) và `authz` (`rbachttp.Authorizer`, ở production là `*rbac.AuthorizationService`) |

Nối dây ở `cmd/api/main.go`: ba service dùng chung `taxonomypg.New(pool)`, ba handler nhận `auth.Auth()`, `auth.CSRF()`, `authz`, rồi `app.NewRouter(logger, pool, timeout, auth, contentAPI, rbacAPI, categoryAPI, tagAPI, contentLinkAPI)`. Handler liên kết dùng chung tiền tố `/contents` với handler Content; hai bên cùng đặt tên tham số là `:id` để Gin chấp nhận cả hai.

## Dữ liệu

Migration `backend/migrations/20261118000100_taxonomy.sql` tạo bốn bảng; `20261126000100_category_sort_order.sql` thêm cột `categories.sort_order` (dòng cũ nhận 0, nên mỗi cấp vẫn theo tên cho tới khi có người đổi chỗ; Down bỏ cột và mất thứ tự tay, không chạy trên database có dữ liệu). Down của migration xóa bốn bảng theo thứ tự phụ thuộc và không đụng `contents`; không chạy Down trên database có dữ liệu (xem [backend/migrations/README.md](../backend/migrations/README.md)).

| Bảng | Cột | Ràng buộc |
| --- | --- | --- |
| `categories` | `id uuid`, `name`, `slug`, `parent_id uuid NULL`, `sort_order integer NOT NULL DEFAULT 0`, `created_at`, `updated_at` | `categories_pkey`; `categories_slug_key` (unique); `categories_name_check` (có ký tự không phải khoảng trắng, tối đa 255 ký tự); `categories_slug_check` (`^[a-z0-9-]+$`, tối đa 255); `categories_parent_not_self_check` (`parent_id <> id`); `categories_sort_order_check` (`sort_order >= 0`); `categories_parent_id_fkey` tới `categories(id)` **không có `ON DELETE`**; index `categories_parent_id_idx` |
| `tags` | `id uuid`, `name`, `slug`, `created_at`, `updated_at` | `tags_pkey`; `tags_slug_key`; `tags_name_check`; `tags_slug_check` |
| `content_categories` | `content_id`, `category_id` | `content_categories_pkey (content_id, category_id)`; `content_categories_content_id_fkey` tới `contents(id)` `ON DELETE CASCADE`; `content_categories_category_id_fkey` tới `categories(id)` `ON DELETE CASCADE`; index `content_categories_category_id_idx` |
| `content_tags` | `content_id`, `tag_id` | `content_tags_pkey (content_id, tag_id)`; `content_tags_content_id_fkey` `ON DELETE CASCADE`; `content_tags_tag_id_fkey` `ON DELETE CASCADE`; index `content_tags_tag_id_idx` |

Hệ quả của các FK:

- Xóa category còn con bị FK từ chối (không có `ON DELETE`), service đổi thành 409. Không có xóa dây chuyền một cây: muốn xóa cây thì xóa từ lá lên.
- Xóa category hoặc tag đang gắn content xóa luôn các dòng liên kết (`CASCADE`); content không đổi.
- Content chỉ bị xóa mềm qua API (`deleted_at`), nên dòng liên kết của content đã xóa mềm vẫn nằm trong bảng. Chúng bị ẩn bởi 404 trên route liên kết và bởi bộ lọc danh sách (mục Thứ tự kiểm tra). `ON DELETE CASCADE` ở `content_id` chỉ có tác dụng khi có người xóa hẳn dòng `contents` bằng SQL.

Mọi timestamp trả về dạng RFC 3339 UTC. Client không đặt được `id`, `created_at`, `updated_at`; các field đó và mọi field JSON lạ bị bỏ qua.

## Route

Tất cả route yêu cầu session. Không có session hoặc session hết hạn trả 401 `UNAUTHORIZED`. POST, PATCH, PUT và DELETE còn qua `CSRF()`: thiếu hoặc sai `X-CSRF-Token`, hoặc Origin khác `APP_ORIGIN`, trả 403 `FORBIDDEN`. Cuối cùng mỗi route qua `RequirePermission`: thiếu quyền trả 403 `FORBIDDEN`. Lỗi theo envelope ở [Hợp đồng HTTP](http.md). Mọi response của module, kể cả 401 và 403, có `Cache-Control: no-store`.

Category (`CategoryHandler.Register`):

| Method | Path | Xác thực | Thành công | Lỗi |
| --- | --- | --- | --- | --- |
| GET | `/api/v1/categories` | `Auth()`, `categories.list` | 200 `{"data":{"items":[...],"pagination":{...}}}` | 400, 401, 403 |
| GET | `/api/v1/categories/tree` | `Auth()`, `categories.list` | 200 `{"data":[<node>,...]}` | 401, 403 |
| GET | `/api/v1/categories/:id` | `Auth()`, `categories.read` | 200 `{"data":<category>}` | 400, 401, 403, 404 |
| POST | `/api/v1/categories` | `Auth()`, `CSRF()`, `categories.create` | 201 `{"data":<category>}` | 400, 401, 403, 409 |
| PATCH | `/api/v1/categories/:id` | `Auth()`, `CSRF()`, `categories.update` | 200 `{"data":<category>}` | 400, 401, 403, 404, 409 |
| POST | `/api/v1/categories/:id/move` | `Auth()`, `CSRF()`, `categories.reorder` | 200 `{"data":<category>}` | 400, 401, 403, 404 |
| DELETE | `/api/v1/categories/:id` | `Auth()`, `CSRF()`, `categories.delete` | 204, không có body | 400, 401, 403, 404, 409 |

Tag (`TagHandler.Register`):

| Method | Path | Xác thực | Thành công | Lỗi |
| --- | --- | --- | --- | --- |
| GET | `/api/v1/tags` | `Auth()`, `tags.list` | 200 `{"data":{"items":[...],"pagination":{...}}}` | 400, 401, 403 |
| GET | `/api/v1/tags/:id` | `Auth()`, `tags.read` | 200 `{"data":<tag>}` | 400, 401, 403, 404 |
| POST | `/api/v1/tags` | `Auth()`, `CSRF()`, `tags.create` | 201 `{"data":<tag>}` | 400, 401, 403, 409 |
| PATCH | `/api/v1/tags/:id` | `Auth()`, `CSRF()`, `tags.update` | 200 `{"data":<tag>}` | 400, 401, 403, 404, 409 |
| DELETE | `/api/v1/tags/:id` | `Auth()`, `CSRF()`, `tags.delete` | 204, không có body | 400, 401, 403, 404 |

Liên kết của một content (`ContentLinkHandler.Register`):

| Method | Path | Xác thực | Thành công | Lỗi |
| --- | --- | --- | --- | --- |
| GET | `/api/v1/contents/:id/categories` | `Auth()`, `content.read` | 200 `{"data":[<category>,...]}` | 400, 401, 403, 404 |
| PUT | `/api/v1/contents/:id/categories` | `Auth()`, `CSRF()`, `content.update` | 200 `{"data":[<category>,...]}` | 400, 401, 403, 404 |
| GET | `/api/v1/contents/:id/tags` | `Auth()`, `content.read` | 200 `{"data":[<tag>,...]}` | 400, 401, 403, 404 |
| PUT | `/api/v1/contents/:id/tags` | `Auth()`, `CSRF()`, `content.update` | 200 `{"data":[<tag>,...]}` | 400, 401, 403, 404 |

Không có route nào khác: không có GET `/tags/tree`, không có POST/DELETE từng liên kết lẻ, không có route "content của một category" (dùng bộ lọc `category_id` của GET `/contents`, xem [Content](content.md)).

Đối tượng trả về:

```json
{"id":"123e4567-e89b-42d3-a456-426614174000","name":"News","slug":"news","parent_id":null,"sort_order":0,"created_at":"2026-11-18T03:00:00Z","updated_at":"2026-11-18T03:00:00Z"}
```

Category có `sort_order` (số nguyên, thứ tự trong cùng cấp). Tag có `id`, `name`, `slug`, `created_at`, `updated_at` (không có `parent_id`). Node của tree là category cộng `children`, luôn là mảng (lá có `[]`, không bao giờ `null`). `parent_id` là `null` với category gốc.

Danh sách phân trang theo cùng quy tắc với Content: `page` từ 1 đến 10.000.000 (mặc định 1), `per_page` từ 1 đến 100 (mặc định 20). Số không hợp lệ trả 400 code `type`, ngoài khoảng trả `min` hoặc `max`; không tự kẹp. Tham số lạ bị bỏ qua. Response `{"data":{"items":[...],"pagination":{"page","per_page","total","total_pages"}}}`, `items` luôn là mảng. Sắp xếp luôn theo `name` rồi `id` tăng dần, với `name` theo collation `C` (so sánh theo byte, không theo locale của database). `total` và trang được đọc trong một transaction `REPEATABLE READ` chỉ đọc, nên nhất quán với nhau.

## Phân quyền

Mỗi route gắn `rbachttp.RequirePermission(authz, perm)` lúc `Register`; permission ngoài catalog `panic` khi dựng route. Code taxonomy không so tên role. Quyền là hợp của mọi role của user.

| Route | Permission | bundle `admin` | bundle `editor` | bundle `viewer` |
| --- | --- | --- | --- | --- |
| GET `/categories`, `/categories/tree` | `categories.list` | có | có | có |
| GET `/categories/:id` | `categories.read` | có | có | có |
| POST, PATCH, DELETE, POST `/move` `/categories` | `categories.create`, `.update`, `.delete`, `.reorder` (mỗi route một quyền) | có | có | không |
| GET `/tags` | `tags.list` | có | có | có |
| GET `/tags/:id` | `tags.read` | có | có | có |
| POST, PATCH, DELETE `/tags` | `tags.create`, `.update`, `.delete` (mỗi route một quyền) | có | có | không |
| GET `/contents/:id/categories`, GET `/contents/:id/tags` | `content.read` | có | có | có |
| PUT `/contents/:id/categories`, PUT `/contents/:id/tags` | `content.update` | có | có | không |

Ba cột là các bundle fixture của test (`internal/modules/rbac/rbactest`), không phải role của sản phẩm. Role built-in duy nhất là `developer`, có mọi permission theo tên role.

Hai điểm cần nhớ:

- **GET liên kết chỉ đòi `content.read`**, không đòi `categories.read` hay `tags.read`. Lý do: liên kết là metadata của Content, và ai đọc được content thì thấy được nhãn của nó. Một role chỉ có `content.read` đọc được `GET /contents/:id/categories` (200) nhưng nhận 403 ở `GET /categories`. Ngược lại role chỉ có `categories.read` đọc được category nhưng nhận 403 ở `GET /tags` và ở mọi route liên kết.
- **PUT liên kết đòi `content.update`**, không đòi quyền ghi của category hay tag. Gắn nhãn cho một content là sửa content đó; quản lý bản thân category hoặc tag là việc khác. Bundle editor có cả hai; bundle viewer không có `content.update` nên PUT trả 403.

Thứ tự middleware, ngay sau `noStore`:

- Đọc: `Auth()` → `RequirePermission` → handler.
- Ghi: `Auth()` → `CSRF()` → `RequirePermission` → handler.

Hệ quả giống Content: không session trả 401; token hoặc Origin sai trả 403 mà không hỏi quyền; quyền chạy trước handler, nên user thiếu quyền nhận 403 kể cả với `:id` sai dạng hoặc không tồn tại (không phải 400 hay 404); lỗi khi kiểm quyền trả 500 `INTERNAL_ERROR` (fail closed). User chưa có role nào nhận 403 trên cả mười sáu route.

## Body và code lỗi

Mọi body ghi tối đa 1 MiB (vượt quá trả 400 `VALIDATION_ERROR`). JSON hỏng, không phải object, hoặc `null` ở gốc cũng là 400. Lỗi field có `details[].field` và `details[].code`, không có giá trị bị từ chối.

| Field | Quy tắc | Code lỗi |
| --- | --- | --- |
| `name` (category, tag) | trim hai đầu; rỗng sau trim; tối đa 255 ký tự Unicode; không chứa NUL | `required`, `max`, `format` |
| `slug` (category, tag) | bắt buộc; `^[a-z0-9-]+$`; tối đa 255; không tự chuyển đổi | `required`, `max`, `format` |
| `parent_id` (category) | `null` hoặc vắng là category gốc (khi tạo); nếu có thì đúng dạng UUID `8-4-4-4-12` (hoa hay thường), được lưu dạng chữ thường | `uuid`; tham chiếu không tồn tại: `exists` |
| `categories` (PUT liên kết) | mảng UUID, có thể rỗng | `required`, `type`, `uuid`, `unique`, `exists` |
| `tags` (PUT liên kết) | mảng UUID, có thể rỗng | `required`, `type`, `uuid`, `unique`, `exists` |
| `:id` (mọi route có id) | đúng dạng UUID | field `id`, code `uuid` |

Sai kiểu JSON ở bất kỳ field nào là code `type`. Với POST, `name`/`slug` vắng hoặc `null` thành `""` và báo `required`.

Bảng lỗi theo status (code lỗi của envelope):

| HTTP | Code | Khi nào |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | JSON hỏng; field sai kiểu, thiếu, sai dạng; `:id` sai dạng; `parent_id` không tồn tại (`exists`); id không tồn tại trong danh sách liên kết (`exists`); `page`/`per_page` sai |
| 401 | `UNAUTHORIZED` | không có session hợp lệ |
| 403 | `FORBIDDEN` | thiếu quyền; thiếu hoặc sai CSRF token; Origin không khớp |
| 404 | `NOT_FOUND` | category, tag hoặc content không tồn tại (content đã xóa mềm cũng là 404) |
| 409 | `CONFLICT` | slug đã tồn tại (trong cùng bảng); reparent tạo cycle; xóa category còn con |
| 500 | `INTERNAL_ERROR` | lỗi không nhận diện; message chung, không lộ chi tiết |

409 có ba message cố định: `Slug already exists`, `Category cannot be moved under itself or its descendants`, `Category has children`. Slug của category và slug của tag là hai namespace riêng: một tag có thể dùng slug của một category.

## Thứ tự kiểm tra

Chung: `Auth()` (401) → `CSRF()` cho route ghi (403) → quyền (403) → handler.

**Route liên kết** (PUT), sau quyền:

1. `:id` sai dạng UUID: 400 field `id` code `uuid`, trước khi đọc body.
2. Body: JSON hỏng hoặc vượt 1 MiB (400); thiếu hoặc `null` list (`required`); không phải mảng hoặc phần tử không phải chuỗi (`type`); phần tử sai dạng UUID (`uuid`); phần tử trùng nhau sau khi chuyển chữ thường (`unique`). Một field chỉ nhận một code: `uuid` thắng `unique`.
3. Trong transaction: content không tồn tại hoặc đã xóa mềm: **404 `NOT_FOUND`**.
4. Có id category/tag không tồn tại: **400 `exists`** (field `categories` hoặc `tags`), không đổi gì.

Vì vậy **404 của content đứng trước 400 `exists`**: PUT vào content đã xóa mềm với body chứa một UUID không tồn tại vẫn trả 404, không phải 400. GET liên kết: `:id` (400) rồi content (404). GET liên kết của content đã xóa mềm trả 404.

PUT là thay toàn bộ: danh sách gửi lên trở thành đúng tập liên kết của content, `[]` xóa hết liên kết. Danh sách trả về (cả PUT và GET) sắp xếp theo `name`, `id`, không theo thứ tự gửi lên. Một PUT bị từ chối (400 hoặc 404) không đổi dòng nào, vì mọi thay đổi nằm trong một transaction. PUT không bao giờ ghi bảng `contents`: `updated_at` của content giữ nguyên.

**Route category và tag** có id: quyền → (với PATCH, ở handler) lỗi JSON, field sai kiểu và `name`/`slug` là `null` (code `required`) → `:id` sai dạng (400) → với PATCH, không có field nào để cập nhật (400, không có `details`) → luật của field (400, gom mọi field lỗi trong một response) → database: không tồn tại (404), `parent_id` không tồn tại (400 `exists`), cycle (409), slug trùng (409).

## PATCH category

Body là JSON object với bất kỳ field nào trong `name`, `slug`, `parent_id`.

| Tình huống | Kết quả |
| --- | --- |
| Field vắng | giữ nguyên giá trị đang lưu |
| `"parent_id": null` | 200, category trở thành gốc |
| `"parent_id": "<uuid>"` | 200, chuyển xuống dưới category đó |
| `"name": null` hoặc `"slug": null` | 400, field là tên field, code `required`. Không có nghĩa "xóa giá trị" |
| Không có field nào cập nhật được (`{}`, hoặc chỉ `id`, timestamp, field lạ) | 400 `VALIDATION_ERROR`, không có `details` |
| Field sai kiểu | 400, code `type` |
| `slug` trùng category khác | 409 `CONFLICT` |
| `slug` bằng slug hiện tại của chính category | 200, không phải xung đột |
| `parent_id` là chính nó hoặc một hậu duệ của nó | 409 `CONFLICT` |
| `parent_id` không có category nào | 400, field `parent_id`, code `exists` |
| Không có category | 404 `NOT_FOUND` |

PATCH hợp lệ luôn đặt `updated_at = now()`, kể cả khi giá trị gửi lên bằng giá trị cũ. PATCH bị từ chối không đổi dòng nào. PATCH tag theo cùng quy tắc, không có `parent_id`.

## Tree

`GET /categories/tree` trả toàn bộ category thành một rừng: mảng các gốc, mỗi node có `children`, ở mọi mức sắp xếp theo `sort_order`, rồi `name` (collation `C`), rồi `id`. Không có category thì `data` là `[]`.

- **Không phân trang và không có giới hạn cứng** về số category hay độ sâu. Service đọc mọi category bằng một câu truy vấn rồi dựng cây bằng ngăn xếp tường minh (không đệ quy), nên độ sâu không bị giới hạn bởi call stack.
- **Rủi ro response lớn:** kích thước response và bộ nhớ tăng tuyến tính theo số category. Với số lượng rất lớn, dùng `GET /categories` (phân trang, phẳng, có `parent_id`) để duyệt. Thêm trần hay phân trang cho tree là thay đổi hợp đồng, chưa làm.
- Không cần giới hạn độ sâu để chống vòng lặp: reparent từ chối cycle (mục Chiến lược đồng thời), và FK không cho `parent_id` trỏ tới dòng không tồn tại.

## Slug và Unicode

`slug` là ASCII `[a-z0-9-]` và được lưu đúng như gửi lên: không chuyển chữ hoa thành thường, không bỏ dấu, không tự sinh từ `name`. Chữ hoa, khoảng trắng hay ký tự Unicode trong slug bị từ chối với code `format`. `name` là văn bản Unicode tự do, chỉ bị trim hai đầu; không chuẩn hóa Unicode (NFC/NFKC) và không bắt buộc duy nhất, nên hai category cùng `name` được phép (khác slug) và được sắp xếp theo `id`. Độ dài `name` tính theo ký tự (rune), độ dài `slug` tính theo byte (bằng số ký tự vì chỉ có ASCII).

## Chiến lược đồng thời

Toàn bộ khóa do PostgreSQL giữ. Không có mutex hay trạng thái trong Go, nên chạy đúng khi có nhiều request song song hoặc nhiều instance. Mức cô lập mặc định là READ COMMITTED, trừ các transaction `REPEATABLE READ` chỉ đọc: phân trang `GET /categories` và `GET /tags` (nói ở trên), và `GET /contents/:id/categories` và `GET /contents/:id/tags`.

- **Reparent (PATCH có `parent_id` khác `null`).** Transaction mở đầu bằng `pg_advisory_xact_lock` với một khóa cố định của module, nên mọi reparent tuần tự hóa với nhau. Sau đó khóa dòng category bằng `FOR NO KEY UPDATE`, khóa category cha mới bằng `FOR KEY SHARE`, rồi một truy vấn đệ quy (`WITH RECURSIVE`) kiểm tra cha mới có phải chính nó hoặc hậu duệ của nó không. Hai PATCH song song đổi A dưới B và B dưới A: đúng một request thắng (200), request còn lại chạy sau, thấy thay đổi đã commit và nhận 409. PATCH không đổi cha (hoặc đặt `parent_id` là `null`) không thể tạo cycle nên không lấy advisory lock.
- **Tạo category có cha.** Khóa cha bằng `FOR KEY SHARE` trong cùng transaction với `INSERT`, nên cha không bị xóa cho tới khi commit. Cha đã bị xóa trước đó trả 400 `exists`; FK là chốt chặn cuối cho cùng tình huống.
- **Xóa category.** Dựa vào FK `categories_parent_id_fkey` (không có `ON DELETE`): kể cả con vừa được tạo song song cũng làm xóa thất bại, trả 409. Tag và liên kết không cần khóa riêng.
- **Thay liên kết (PUT).** Một transaction: khóa dòng content bằng `FOR NO KEY UPDATE` **trước khi** kiểm tra id (xóa mềm là `UPDATE` không đụng khóa, `FOR KEY SHARE` sẽ không chặn nó); khóa các category hoặc tag được gửi lên bằng `FOR KEY SHARE` theo thứ tự `id`; xóa liên kết thừa; thêm liên kết thiếu (`ON CONFLICT DO NOTHING`). Xóa song song một category được gửi lên hoặc kết thúc trước (PUT báo 400 `exists`) hoặc chờ PUT commit rồi cascade xóa liên kết vừa tạo. Xóa mềm content song song với PUT: hoặc PUT thắng và liên kết còn đó nhưng bị ẩn, hoặc xóa mềm thắng và PUT trả 404.

## Ngoại lệ kiến trúc X1

Quy tắc chung nói module không đọc hay ghi bảng của module khác ([Mở rộng core](extending.md)). X1 là một ngoại lệ đã được duyệt, có phạm vi hẹp:

- Hai bảng liên kết `content_categories` và `content_tags` do module Taxonomy sở hữu và có khóa ngoại sang `contents`.
- Repository của Taxonomy **ghi** hai bảng liên kết và **đọc** `contents`: kiểm tra content còn sống (`deleted_at IS NULL`) và khóa dòng đó bằng `FOR NO KEY UPDATE` khi thay liên kết. Nó không bao giờ `INSERT`, `UPDATE` hay `DELETE` trên `contents`.
- Module Content **chỉ đọc** hai bảng liên kết, bằng mệnh đề `EXISTS` trong bộ lọc danh sách (`category_id`, `tag_id`). Content không ghi chúng, không `JOIN`, và không đọc `categories` hay `tags`.
- Hai module không import nhau ở bất kỳ gói nào; sự phụ thuộc chỉ nằm ở schema và SQL nói trên.

Ngoài hai điểm này, mọi truy cập chéo bảng vẫn bị cấm.

## Bước vận hành sau deploy

Thứ tự bắt buộc khi nâng cấp một môi trường lên bản có Taxonomy:

1. `goose up`: áp migration `20261118000100_taxonomy.sql` (cùng bốn migration trước đó nếu chưa có).
2. `go run ./cmd/permission-sync` từ `backend/`: tạo các dòng permission của taxonomy (`categories.*`, `tags.*`). Lệnh không sửa mapping role nào.

Bước 2 là **bắt buộc**, không tùy chọn. Chưa chạy thì không role tùy chỉnh nào nhận được bốn quyền mới, nên mọi user trừ `developer` nhận 403 trên các route category và tag, và `PUT /roles/:id/permissions` với permission mới trả 500. Route liên kết chỉ dùng `content.read` và `content.update` nên không bị ảnh hưởng. API không tự chạy migration hay permission-sync.

Chạy hai lệnh trên **production cần được phê duyệt trước**. Đội làm card này không chạy chúng trên dev hay production; chỉ test chạy trong schema ngẫu nhiên của `golang_core_test`. Xem thêm [RBAC](rbac.md) và README gốc.

## Test

- `go test ./internal/modules/taxonomy/...` không cần database: service (repository giả, các luật và code lỗi), `taxonomyhttp` (`httptest`, `Auth()`/`CSRF()` và authorizer giả). Phủ body, code lỗi, thứ tự kiểm tra, `no-store`, PATCH từng phần và `null`.
- `internal/app/category_*_test.go`, `tag_*_test.go`, `content_link_authz_test.go`: router thật với `Auth()`/`CSRF()` thật, `AuthorizationService` thật trên checker giả theo bundle fixture `rbactest`. Phủ 401, CSRF/Origin, ma trận role, user không role, role tùy chỉnh. Không cần database.
- `taxonomy/postgres/*_integration_test.go`: chạy khi export `IDENTITY_TEST_DATABASE_URL` tới `golang_core_test` local, mỗi test một schema ngẫu nhiên rồi drop đúng schema đó. Phủ schema và constraint, CRUD, thứ tự, luật cây, liên kết, xóa category và tag đang gắn content, và các test đồng thời (reparent, tạo con song song xóa cha, thay liên kết song song xóa category/tag, thay liên kết song song xóa mềm content). `TestIntegrationMigrationDownUp` chạy Down rồi Up, chỉ trong schema ngẫu nhiên đó.
- `content/postgres/list_filter_integration_test.go`: bộ lọc `category_id`/`tag_id` của Content trên PostgreSQL thật.
- **E2E nghiệm thu** `internal/app/taxonomy_e2e_integration_test.go` (`TestIntegrationTaxonomyAcceptance`, `TestIntegrationTaxonomyConcurrentReparent`): dựng router như `cmd/api/main.go` với repository PostgreSQL thật, `Auth()`/`CSRF()` thật, `AuthorizationService` thật, và gọi bằng `httptest` sau khi đăng nhập thật qua `/api/v1/auth/login`. Test chỉ chạy Up của năm migration, không chạy Down. User tạo bằng identity service, catalog permission do `permission-sync` ghi và các bundle fixture `rbactest` (admin, editor, viewer) ghi bằng helper test, role còn lại qua API quản lý. Tám hành trình: (1) chưa đăng nhập, 401 trên mọi route; (2) admin: cây ba cấp, liên kết, bộ lọc AND chỉ liên kết trực tiếp, tham số lặp lại lấy giá trị đầu, 409 (slug, cycle, còn con), xóa category và tag đang gắn content, 400 `exists` không đổi gì, content xóa mềm trả 404 trước `exists` và rời bộ lọc; (3) CSRF/Origin sai trả 403 và dữ liệu không đổi; (4) editor; (5) viewer; (6) user không role, kể cả `:id` sai dạng hoặc không tồn tại; (7) hai role tùy chỉnh (`categories.read`, `content.read`); (8) hai PATCH reparent đồng thời qua HTTP, đúng một 200 và một 409, cây không có cycle.

Chạy từ `backend/` (không đặt biến thì các test PostgreSQL tự skip):

```sh
unset IDENTITY_TEST_DATABASE_URL && go test ./...
go test -race -count=1 -v ./internal/app -run Integration
go test -race -count=10 -v ./internal/app -run TestIntegrationTaxonomyConcurrentReparent
```

Hai lệnh sau cần `IDENTITY_TEST_DATABASE_URL` trỏ tới `golang_core_test` local, nhập bằng prompt ẩn như README gốc. `python3 scripts/smoke.py` có thêm một hành trình Taxonomy trên binary thật: `GET /permissions` trả 13 item, admin tạo category, tag và content, gắn liên kết, rồi `GET /contents?category_id=...&tag_id=...` trả đúng content đó; smoke cũng kiểm tra Goose áp đủ năm migration và lần `up` thứ hai không áp thêm gì.

## Sắp xếp category

Thứ tự là thủ công và chỉ có nghĩa trong một cấp (cùng `parent_id`, kể cả cấp gốc). `GET /categories/tree` sắp mỗi cấp theo `sort_order`, rồi `name`, rồi `id`; `GET /categories` (phân trang) vẫn theo `name`, `id`.

- Category mới nằm cuối cấp: `sort_order` bằng giá trị lớn nhất của cấp cộng 1 (0 nếu cấp rỗng).
- `PATCH` đổi `parent_id` sang cha khác đưa category xuống cuối cấp mới; đặt lại đúng cha cũ giữ nguyên vị trí. Con đi theo cha vì thứ tự chỉ nằm ở cấp của chính nó.
- `POST /categories/:id/move` với `{"direction":"up"|"down"}` đổi chỗ với category liền kề cùng cấp và trả category sau khi đổi. Ở đầu hoặc cuối cấp thì không đổi gì (200). `direction` thiếu hoặc khác `up`/`down` trả 400 field `direction`; `:id` không tồn tại trả 404. Mỗi lần gọi đánh lại số `0..n-1` cho cả cấp (dữ liệu cũ cùng 0 thành dãy riêng theo thứ tự tên) và không đổi `updated_at`.
- Xóa category không đánh lại số, thứ tự tương đối của các category còn lại giữ nguyên.
- Create, reparent và move dùng chung advisory lock của module nên hai thao tác song song không cấp trùng số.
- Admin: mỗi dòng ở màn Categories có nút Lên/Xuống (chỉ hiện với `categories.reorder`), vô hiệu ở đầu/cuối cấp, có thông báo thành công/lỗi cho trình đọc màn hình.
