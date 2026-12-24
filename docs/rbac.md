# RBAC

Phân quyền động trên PostgreSQL. Quyền hiệu lực của một user là hợp của permission của mọi role user đó giữ. Permission do backend định nghĩa trong code. Role và phép gán role nằm trong database và đổi được qua API quản lý.

Không có: permission gán thẳng cho user, deny, phân cấp role, tenant, cache. `admin` không đặc cách: quyền chỉ đến từ mapping role → permission. Ngoại lệ duy nhất là role `developer` (không phân biệt hoa thường): user giữ role này được mọi permission trong catalog mà không cần dòng `role_permissions`. API không tạo hay đổi tên role thành `developer`.

Mọi câu trong tài liệu này đã đối chiếu với code: `backend/internal/modules/rbac/` (catalog, bootstrap, `HasPermission`), `rbac/management/` (quy tắc quản lý), `rbac/postgres/` (SQL), `rbac/rbachttp/` (middleware và route), `cmd/rbac-bootstrap/`, `migrations/20261117100100_rbac.sql`.

## Mô hình dữ liệu

Migration `20261117100100_rbac.sql` tạo bốn bảng và không seed dữ liệu.

| Bảng | Cột | Ràng buộc |
| --- | --- | --- |
| `roles` | `id uuid`, `name varchar(100)`, `description text` (null được), `is_system boolean` (mặc định false), `created_at`, `updated_at` (`timestamptz`) | PK `id` mặc định `gen_random_uuid()`. Unique index `roles_name_lower_key` trên `lower(name)`, là ràng buộc unique duy nhất của tên |
| `permissions` | `id uuid`, `name varchar(150)`, `description text`, `created_at` | PK `id` mặc định `gen_random_uuid()`. `permissions_name_key` unique trên `name` |
| `user_roles` | `user_id`, `role_id` | PK `(user_id, role_id)`. FK `users(id)` và `roles(id)`, cả hai `ON DELETE CASCADE`. Index trên `role_id` |
| `role_permissions` | `role_id`, `permission_id` | PK `(role_id, permission_id)`. FK `roles(id)` và `permissions(id)`, cả hai `ON DELETE CASCADE`. Index trên `permission_id` |

Xóa user, role hay permission xóa các dòng junction tương ứng. Xóa dòng junction không xóa user, role hay permission. Tên role duy nhất không phân biệt hoa thường, nên `Admin` và `admin` là cùng một tên.

`users.active` không nằm trong các bảng này. Identity `Auth()` đã từ chối session của user inactive trước khi kiểm tra quyền.

## Đặt tên permission

Dạng `resource.action`, chữ thường, phân tách bằng dấu chấm. Danh sách thuộc code: mỗi module khai báo permission của mình, `rbac.Catalog()` gom lại; không do API tạo. Đăng ký vào database bằng `go run ./cmd/permission-sync` (xem [Mở rộng core](extending.md)). Catalog v1 có đúng 23 permission:

| Permission | Mô tả | Dùng ở |
| --- | --- | --- |
| `content.read` | Read content | GET `/contents`, GET `/contents/:id` |
| `content.create` | Create content | POST `/contents` |
| `content.update` | Update content | PATCH `/contents/:id` |
| `content.delete` | Delete content | DELETE `/contents/:id`, POST `/contents/:id/undelete`, DELETE `/contents/:id/purge`, GET `/contents/deleted` |
| `content.publish` | Publish, schedule, unpublish, archive and restore content | POST `/contents/:id/publish`, `/schedule`, `/cancel-schedule`, `/unpublish`, `/archive`, `/restore` |
| `roles.read` | Read roles and their permissions | GET `/permissions`, GET `/roles` |
| `roles.manage` | Create, update and delete custom roles | POST, PATCH, DELETE `/roles`, PUT `/roles/:id/permissions` |
| `users.roles.read` | Read the roles assigned to users | GET `/users/:id/roles` |
| `users.roles.manage` | Assign and revoke user roles | PUT `/users/:id/roles` |
| `users.read` | Read users | GET `/users`, GET `/users/:id` |
| `users.manage` | Create users and manage account status | POST `/users`, PATCH active |
| `users.credentials.manage` | Manage credentials and revoke sessions | PATCH email, PUT password, DELETE sessions |
| `categories.read` | Read categories | GET `/categories`, GET `/categories/tree`, GET `/categories/:id` |
| `categories.manage` | Create, update and delete categories | POST `/categories`, PATCH và DELETE `/categories/:id` |
| `tags.read` | Read tags | GET `/tags`, GET `/tags/:id` |
| `tags.manage` | Create, update and delete tags | POST `/tags`, PATCH và DELETE `/tags/:id` |
| `media.read` | Read media | GET `/media`, GET `/media/:id`, GET `/media/:id/file`, GET `/media/:id/variants`, GET `/media/:id/variants/:variant` |
| `media.delete` | Delete media | DELETE `/media/:id` (xóa mềm), DELETE `/media/:id/purge` (xóa vĩnh viễn, bỏ qua thời hạn lưu) |
| `media.restore` | Restore media | POST `/media/:id/restore`, GET `/media/deleted` |

Route liên kết của Taxonomy dùng permission của Content, không có permission riêng: GET `/contents/:id/categories` và `/contents/:id/tags` đòi `content.read`; PUT hai route đó đòi `content.update`. Chi tiết ở [Taxonomy](taxonomy.md).

Permission ngoài catalog không bao giờ được cấp: `HasPermission` trả `false` mà không gọi database, kể cả khi tên đó có trong bảng `permissions`.

## System role và custom role

Ba system role (`is_system = true`) có mapping cố định trong code (`rbac.SystemRoles()`), do `rbac-bootstrap` ghi:

| Permission | `admin` | `editor` | `viewer` |
| --- | --- | --- | --- |
| `content.read` | có | có | có |
| `content.create` | có | có | không |
| `content.update` | có | có | không |
| `content.delete` | có | không | không |
| `content.publish` | có | có | không |
| `roles.read` | có | không | không |
| `roles.manage` | có | không | không |
| `users.roles.read` | có | không | không |
| `users.roles.manage` | có | không | không |
| `users.read` | có | không | không |
| `users.manage` | có | không | không |
| `users.credentials.manage` | có | không | không |
| `categories.read` | có | có | có |
| `categories.manage` | có | có | không |
| `tags.read` | có | có | có |
| `tags.manage` | có | có | không |
| `media.read` | có | có | có |
| `media.upload` | có | có | không |
| `media.update` | có | có | không |
| `media.delete` | có | không | không |
| `media.restore` | có | không | không |
| `media.publish` | có | không | không |
| `media.manage` | có | không | không |

System `admin` giữ bốn protected management permissions: `roles.manage`, `users.roles.manage`, `users.manage`, `users.credentials.manage`. Developer có toàn catalog nhưng không bypass business restrictions. Custom role có thể nhận `users.read`, không nhận bốn quyền ghi này.

`developer` không nằm trong ma trận trên và không do bootstrap tạo. `RoleSeeder` (`go run ./cmd/db-seed`) tạo role này với `is_system = true` và không gán permission; nó không gán role cho user nào và từ chối role cùng tên sai contract. `UserSeeder` gán role cho `admin@alvenix.vn` chỉ khi chính lượt đó tạo tài khoản. Kiểm tra quyền (`UserHasPermission`) trả true khi user có role tên `developer`, trước khi xét mapping. Seeder không chạy trong `goose up`.

System role bất biến qua API: PATCH (kể cả chỉ đổi `description`), DELETE và PUT permissions trả 403. Không tạo hay đổi tên role thành `admin`, `editor`, `viewer` (không phân biệt hoa thường, sau khi trim): 409. Mapping của system role chỉ do bootstrap sửa.

Custom role (`is_system = false`) do `roles.manage` tạo, đổi tên, đổi mô tả, xóa và gán permission. Quy tắc:

- Custom role không nhận được `roles.manage`, `users.roles.manage`, `users.manage` hoặc `users.credentials.manage`. PUT permissions chứa một trong bốn trả 400 `VALIDATION_ERROR` với `{"field":"permissions","code":"oneof"}`. POST và PATCH bỏ qua field `permissions`.
- Actor không sửa được permission của role mình đang giữ: 403.
- Role còn user được gán không xóa được: 409.
- Gán role `admin` cho user khác đòi actor có cả `roles.manage` lẫn `users.roles.manage`. Developer cũng có hai quyền này qua all-catalog semantics, nhưng không bypass developer target protection.
- Gán role khác (system hay custom, không phải `admin` hay protected `developer`) chỉ đòi `users.roles.manage`. Code không so quyền của role được gán với quyền của actor.
- Actor không đổi role của chính mình (kể cả yêu cầu không đổi gì): 403.
- Phải còn ít nhất một user **active** giữ system role `admin`: vi phạm trả 409.

## Bootstrap admin

Migration chỉ tạo schema. Catalog và ba system role vào database bằng CLI, chạy có chủ đích sau migration. API không tự bootstrap và không có endpoint bootstrap. Từ `backend/`, với `DATABASE_URL` như các CLI khác:

```sh
# Đồng bộ catalog và system role; không user nào được gán role.
go run ./cmd/rbac-bootstrap
# Đồng bộ rồi cấp admin cho đúng một user đã có và đang active.
go run ./cmd/rbac-bootstrap -admin-email you@example.com
```

`--admin-email` và `-admin-email=<email>` cũng được nhận. Giá trị rỗng, chỉ có khoảng trắng, đối số thừa hoặc flag lạ in usage và trả mã 1.

- Email được chuẩn hóa bằng `identity.NormalizeEmail` (trim, lowercase), cùng hàm với `create-user` và login.
- Đồng bộ và cấp admin chạy trong một transaction. Email không thuộc user nào hoặc user inactive: lỗi, mã 1, rollback cả phần đồng bộ.
- Idempotent: tạo permission và role thiếu, đưa mapping của ba system role về đúng ma trận (thêm thiếu, bỏ thừa, cả khi bị sửa tay). Cấp `admin` cho user đã có `admin` là no-op.
- Không đụng custom role, mapping của chúng, hay phép gán của chúng. Không xóa permission ngoài catalog.
- Đã có role không phải system mang tên `admin`, `editor` hoặc `viewer` (không phân biệt hoa thường): CLI báo lỗi, rollback, không sửa role đó.
- Không có `-admin-email` thì `user_roles` không bị đọc hay ghi.

Sau khi deploy, user chưa có role nhận 403 trên mọi route Content và quản lý. Không có gì tự cấp quyền. Chạy lệnh có `-admin-email` một lần để có admin đầu tiên. Từ đó admin gán role cho user khác qua API.

## Middleware phân quyền

`rbac.NewAuthorizationService(checker).HasPermission(ctx, userID, perm)` không import Gin. `*rbac/postgres.Repository` là checker: một query trên các bảng sống ở mỗi lần gọi. Query trả true khi user có role `developer`, hoặc khi có mapping `user_roles` → `role_permissions` → `permissions`. Không cache, nên đổi role hay mapping có hiệu lực ở lần gọi kế tiếp.

`rbachttp.RequirePermission(svc, perm)` lấy user id chỉ từ `identity.PrincipalFromContext`, không đọc body, query, param hay header. Bốn quyết định:

- Permission ngoài catalog hoặc `userID` rỗng: `HasPermission` trả `(false, nil)`, không gọi database.
- `RequirePermission` với permission ngoài catalog `panic` lúc dựng route, nên server không khởi động được với tên sai.
- Không có principal: 401 `UNAUTHORIZED`. Có principal nhưng thiếu quyền: 403 `FORBIDDEN`.
- Lỗi từ service hay database: fail closed, 500 `INTERNAL_ERROR` qua `httpapi.Fail`, không bao giờ 200 hay 403. Response không có chi tiết lỗi. Log của lỗi này chỉ thêm tối đa ba field chẩn đoán `cause_type`, `sqlstate`, `constraint` (xem [Hợp đồng HTTP](http.md)). Không có SQL, message của driver, token, cookie hay body request.

Thứ tự middleware:

- Đọc: `noStore` → `Auth()` → `RequirePermission` → handler.
- Ghi (POST, PATCH, PUT, DELETE): `noStore` → `Auth()` → `CSRF()` → `RequirePermission` → handler.

Hệ quả: không có session thì 401 dù CSRF hay Origin ra sao. CSRF hoặc Origin sai trả 403 mà không hỏi quyền. Quyền được kiểm tra trước khi validate `:id` và body, nên user thiếu quyền nhận 403 cả với id sai dạng hoặc không tồn tại.

## API quản lý

Tám route dưới `/api/v1`, đăng ký bởi `rbachttp.NewManagementHandler` trong `cmd/api/main.go`. Mọi response của tám route (kể cả 401, 403 và lỗi) có `Cache-Control: no-store`. Riêng 404 và 405 của path không có route là envelope lỗi thường, không gắn header này.

| Route | Permission | Thành công |
| --- | --- | --- |
| GET `/permissions` | `roles.read` | 200, mảng permission |
| GET `/roles` | `roles.read` | 200, mảng role |
| POST `/roles` | `roles.manage` | 201, role |
| PATCH `/roles/:id` | `roles.manage` | 200, role |
| DELETE `/roles/:id` | `roles.manage` | 204, không body |
| PUT `/roles/:id/permissions` | `roles.manage` | 200, role |
| GET `/users/:id/roles` | `users.roles.read` | 200, mảng role |
| PUT `/users/:id/roles` | `users.roles.manage` | 200, mảng role |

Không có GET `/roles/:id`, GET `/roles/:id/permissions`, route liệt kê hay tạo user, và route tạo, sửa, xóa permission. Các đường đó trả 404 `NOT_FOUND` (path không có route nào) hoặc 405 `METHOD_NOT_ALLOWED` (path có route cho method khác).

### Response

Thành công bọc trong `{"data": ...}`.

**Role** luôn có đúng bảy field: `id`, `name`, `description` (chuỗi, NULL trong database thành `""`), `is_system`, `permissions` (`string[]`), `created_at`, `updated_at` (RFC 3339, UTC, đuôi `Z`). `permissions` sắp xếp theo thứ tự byte (collation `C`), là `[]` khi rỗng và không bao giờ `null`.

**Permission item**: đúng hai field `name` và `description`. `GET /permissions` trả đúng 23 permission của catalog, sắp xếp `name` tăng dần, đọc từ code chứ không từ database.

**Sắp xếp.** `GET /roles` sắp `name` rồi `id` tăng dần, collation `C` (thứ tự byte: `Billing` < `admin` < `alpha`). `GET /users/:id/roles` và `PUT /users/:id/roles` trả cùng một dạng, mảng role object sắp `name`, `id`. User không có role thì `[]`.

Id trong path và trong body nhận UUID hoa hay thường, response luôn viết thường.

### Body

POST và PATCH `/roles` chỉ đọc `name` và `description`. `id`, `is_system`, `permissions`, `created_at`, `updated_at` và key lạ bị bỏ qua, không gây lỗi.

| Route | Body | Quy tắc |
| --- | --- | --- |
| POST `/roles` | `{"name": "...", "description": "..."}` | `name` bắt buộc. `description` tùy chọn |
| PATCH `/roles/:id` | `{"name"?, "description"?}` | Cần ít nhất một field. Thành công thì `updated_at` đổi và `created_at` giữ nguyên |
| PUT `/roles/:id/permissions` | `{"permissions": ["content.read", ...]}` | Thay toàn bộ mapping. `[]` hợp lệ và xóa hết |
| PUT `/users/:id/roles` | `{"roles": ["<role uuid>", ...]}` | Thay toàn bộ role của user. `[]` hợp lệ và gỡ hết |

- `name` được trim, tối đa 100 ký tự (rune) sau trim, không chứa NUL. `description` không chứa NUL.
- Body tối đa 1 MiB.
- PUT: thiếu field hoặc `null` là `required`, không phải mảng hoặc phần tử không phải chuỗi là `type`.
- Permission phải duy nhất (`unique`), nằm trong catalog và không phải `roles.manage`, `users.roles.manage`, `users.manage` hay `users.credentials.manage` (`oneof` cho cả hai trường hợp).
- Role id phải đúng định dạng UUID (`uuid`), duy nhất không phân biệt hoa thường (`unique`) và tồn tại (`exists`).
- Field lỗi luôn là `name`, `description`, `permissions`, `roles` hoặc `id`. Response không lặp lại giá trị client gửi.

### Lỗi

Envelope lỗi chung (`error.code`, `error.message`, `error.details?`, `request_id`) như [Hợp đồng HTTP](http.md).

| HTTP | `code` | Khi nào |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | JSON sai, field thiếu hoặc `null`, sai kiểu, rỗng sau trim (`min`), quá dài (`max`), NUL (`format`), phần tử trùng (`unique`), permission ngoài catalog hoặc bị cấm (`oneof`), role id không tồn tại (`exists`), `:id` sai UUID (`id`/`uuid`), body quá 1 MiB |
| 401 | `UNAUTHORIZED` | Không có session hợp lệ |
| 403 | `FORBIDDEN` | Thiếu permission; CSRF hoặc Origin sai; ghi lên system role; tự đổi role của mình; sửa permission của role mình giữ; gán `admin` khi thiếu một trong hai quyền quản trị |
| 404 | `NOT_FOUND` | Role hoặc user hợp lệ về dạng nhưng không tồn tại |
| 409 | `CONFLICT` | Tên role trùng hoặc trùng tên system role; xóa role còn user; vi phạm last-admin |
| 500 | `INTERNAL_ERROR` | Lỗi database hay lỗi không nhận diện. Thông báo chung, không chi tiết |

### Thứ tự kiểm tra

`RequirePermission` (401, 403) → `:id` sai UUID (400, trước khi đọc body) → đọc body và validate không cần database (400) → trong một transaction: không tìm thấy (404) → quy tắc 403 → lỗi phụ thuộc dữ liệu (400 `exists`) hoặc 409. User thiếu quyền luôn nhận 403, kể cả với id sai. Lỗi body 400 đứng trước 403 và 404 theo dữ liệu.

Mọi management writer (User và RBAC) dùng chung protocol: system `admin` role `FOR UPDATE` trước; actor/target user rows `FOR UPDATE` theo UUID; các role còn lại theo UUID; sessions sau cùng. Revalidate active actor, exact principal session/expiry với thời gian hiện hành sau khi chờ, quyền live và developer protection trong transaction. Status và assignment cùng kiểm tra post-write active system admin count; mất admin cuối trả 409 và rollback. Developer role không thay thế admin. Thiếu serialization row trả 409, không bootstrap ngầm. Self-role change bị từ chối kể cả no-op. Chi tiết và concurrency test hand-off ở [User administration](user-administration.md).

`PUT /roles/:id/permissions` mà database thiếu dòng `permissions` cho một permission trong catalog (chưa chạy bootstrap) làm transaction thất bại với 500. Management không tạo permission.

## Migration

Từ `backend/`, theo [README](../README.md) (mục Goose CLI và SQL migrations):

```sh
goose -env=none status
goose -env=none up
goose -env=none status
go run ./cmd/rbac-bootstrap -admin-email you@example.com
```

Thứ tự khi nâng cấp một môi trường: `up`, rồi bootstrap. API không tự chạy migration hay bootstrap.

**Bootstrap là bước bắt buộc**, theo đúng thứ tự migration Up rồi explicit `go run ./cmd/rbac-bootstrap`, sau deploy thay catalog hoặc ma trận. A03.1 thêm `users.read`, `users.manage`, `users.credentials.manage` (catalog tổng 23); admin nhận cả ba, editor/viewer không. API code catalog trả tên mới trước bootstrap nhưng mapping chưa đổi; existing admin session nhận quyền mới ở `/auth/me` kế tiếp **sau** bootstrap. Bootstrap/seed là coordinated maintenance với management writers quiesced, giữ thứ tự admin-first. API không tự migrate/bootstrap. Không chạy bootstrap dev/prod nếu chưa có authorization; feature developer chỉ viết test schema fixtures, chưa thực thi database tests.

Down của `20261117100100_rbac.sql` xóa bốn bảng và mọi role, permission và phép gán. Không chạy Down trên database dev hay database có dữ liệu. Down chỉ chạy trong test integration, và chỉ trong schema ngẫu nhiên do chính test tạo bên trong `golang_core_test`, rồi test drop schema đó. Các package làm việc này: Content (`content/postgres`), RBAC (`rbac/postgres`) và Taxonomy (`taxonomy/postgres`). Test identity, test E2E ở `internal/app` và smoke chỉ chạy Up.

## Thêm permission cho module mới

1. Thêm hằng `Permission` và dòng mô tả vào `catalog` trong `internal/modules/rbac/permissions.go`. Tên dạng `resource.action`, tối đa 150 ký tự.
2. Quyết định system role nào nhận permission đó và sửa `systemRoles`. Đừng đưa permission quản trị vào `editor` hay `viewer`.
3. Cập nhật test ghim catalog và ma trận (`permissions_test.go` ghim đúng 23 permission và từng ô của ma trận) và `TestManagementListPermissions`.
4. Gắn `rbachttp.RequirePermission(authz, rbac.<Quyền>)` cho từng route lúc `Register`. Thứ tự: đọc `Auth()` → `RequirePermission`; ghi `Auth()` → `CSRF()` → `RequirePermission`. Module nhận `authz` qua constructor như `contenthttp.New`.
5. Sau khi deploy, chạy `go run ./cmd/rbac-bootstrap` để tạo dòng permission và đưa mapping system role về ma trận mới. Trước bước này `GET /permissions` đã liệt kê permission mới (đọc từ code) nhưng `PUT /roles/:id/permissions` có permission đó trả 500, và system role chưa có nó.
6. Thêm test: route đòi đúng permission, user thiếu quyền nhận 403 và dữ liệu không đổi, không session 401, CSRF/Origin sai 403 trước khi hỏi quyền (mẫu: `internal/app/content_authz_test.go`).

## Test

Không cần database (`unset IDENTITY_TEST_DATABASE_URL && go test ./...` từ `backend/`), dùng repository và checker viết tay cùng `httptest`:

- `internal/modules/rbac`: catalog, ma trận, `HasPermission`, service bootstrap trên repository giả (chuẩn hóa email, rollback, idempotent, role tên trùng, không đụng custom role).
- `internal/modules/rbac/management`: quy tắc quản lý trên repository giả.
- `internal/modules/rbac/rbachttp`: `RequirePermission` (401, 403, fail closed không lộ chi tiết, panic khi dựng route, thứ tự middleware).
- `internal/app/management_authz_test.go` và `management_security_test.go`: router thật (`NewRouter`) với `Auth()`/`CSRF()` thật của Identity, `AuthorizationService` thật, service quản lý thật, repository trong memory. Phủ contract (body, role object bảy field, sắp xếp, status), leo thang quyền, thứ tự Auth/CSRF/Origin/quyền, route không tồn tại, fail closed và không rò rỉ trong response lẫn log.
- `internal/app/content_authz_test.go`, `content_auth_csrf_test.go`, `content_publish_authz_test.go`: Content với quyền, gồm sáu route chuyển trạng thái đòi `content.publish` (admin và editor được; viewer, user không role và custom role chỉ có `content.update` nhận 403; lỗi authorizer trả 500).
- `cmd/rbac-bootstrap`: parse flag.
- `cmd/db-seed`: parse `-class` (`DatabaseSeeder`, `UserSeeder`, `RoleSeeder`).

Cần database: test tự skip khi thiếu `IDENTITY_TEST_DATABASE_URL`. Biến này trỏ tới database local riêng tên `golang_core_test`, nhập bằng prompt ẩn như README. Role test cần quyền CREATE schema. Mỗi test tạo schema ngẫu nhiên, chạy Up và drop đúng schema đó. Không tự tạo database.

```sh
cd backend
go test -count=1 -race -v ./internal/modules/rbac/postgres
```

- `repository_integration_test.go`: cấu trúc schema, `gen_random_uuid()`, unique `lower(name)`, FK cascade, Down rồi Up, bootstrap (đồng bộ, idempotent, tự chữa drift, custom role, tên reserved, cấp admin, email không tồn tại hay inactive).
- `authorization_integration_test.go`: hợp qua nhiều role, không đặc cách tên `admin`, role `developer` được mọi permission trong catalog dù không có mapping, permission ngoài catalog, đổi quyền có hiệu lực ngay, lỗi database là lỗi chứ không phải `false`.
- `management_integration_test.go`: tạo, sửa, xóa role, system role bất biến, thay permission atomic, last-admin tuần tự và đồng thời (hai admin gỡ role của nhau, gán so với xóa cùng một role), role mình giữ, gán `admin`.
- `python3 scripts/smoke.py` (cần `goose`, `psql`, cùng biến trên): build cả năm binary, chạy `rbac-bootstrap -admin-email`, kiểm tra GET `/roles` trả 200 với user đó và 401 khi chưa đăng nhập, rồi chạy hành trình Taxonomy ([Taxonomy](taxonomy.md)).

Mô tả CI và smoke nằm ở [README](../README.md), mục CI và smoke test PostgreSQL.

## Giới hạn bảo mật

- Các ràng buộc RBAC chỉ được thực thi qua API quản lý và CLI bootstrap. Database không có trigger hay constraint cho: system role bất biến, custom role không giữ bốn protected management permissions, last-admin, không tự đổi role. Ghi trực tiếp vào database bằng SQL (hoặc công cụ khác ngoài API và CLI) có thể vượt qua tất cả.
- Không cache. Mỗi request đọc bảng thật, nên quyền thu hồi có hiệu lực ngay, nhưng mỗi route có một query kiểm quyền.
- Không có permission gán thẳng cho user, không deny, không phân cấp role, không tenant. Quyền là hợp của mọi role.
- Gán role không phải `admin` chỉ đòi `users.roles.manage`; không so quyền của role đó với quyền của actor. Giữ `users.roles.manage` đồng nghĩa với cấp được custom role đã tồn tại, ngoại trừ protected `developer`.
- Rate limit login nằm trong memory của một instance, reset khi restart, và qua proxy hiện tại mọi client chung quota IP của proxy ([Identity](identity.md)). Không phải cơ chế chống brute force cho nhiều instance.
- Last-admin đếm user **active** giữ system `admin` sau status/assignment writes trong cùng shared lock transaction. Raw SQL ngoài protocol và bootstrap/seed không quiesce có thể phá invariant; đây là maintenance/operator responsibility.
- HTTP test dùng repository giả, còn test database của RBAC gọi service quản lý trực tiếp, không qua HTTP. Đi qua HTTP trên database thật có hai chỗ: smoke (`scripts/smoke.py`: GET `/roles`, GET `/permissions` và hành trình Taxonomy) và E2E nghiệm thu `internal/app/taxonomy_e2e_integration_test.go`, nơi admin gán role cho editor, viewer và hai role tùy chỉnh qua `PUT /users/:id/roles` và `/roles` thật rồi kiểm tra quyền trên các route Taxonomy.

## Effective permissions trên `/me`

`GET /api/v1/auth/me` trả `{"data":{"user":{"id":"...","email":"..."},"csrf_token":"...","permissions":["content.read"]}}`.
`permissions` là mảng string không trùng, theo thứ tự khai báo của `rbac.Catalog()` (không sắp xếp alphabet); không có quyền trả `[]`, không phải `null`.
Mỗi lần gọi đọc quyền hiện hành bằng `AuthorizationService.HasPermission` cho toàn catalog, không cache theo session hay thời điểm login. Thay đổi user-role hoặc role-permission có hiệu lực ở lần `/me` và request authorization kế tiếp.
Role có tên `developer` không phân biệt hoa/thường được mọi quyền trong catalog kể cả khi không có mapping; không có role-name bypass khác và không trả quyền ngoài catalog.
Session thiếu, sai hoặc hết hạn trả 401; lỗi đọc identity/quyền trả 500 `INTERNAL_ERROR` với thông báo `Internal server error`, không trả snapshot một phần.
Login vẫn chỉ trả user và CSRF token; logout, cookie và middleware giữ nguyên contract.

## A03.1 user administration

See [User administration API, lifecycle and deployment](user-administration.md) for the dedicated six-field DTO, routes, permissions, generation migration, shared writer locking and final-QA hand-off. Auth/me user fields remain unchanged.
