# RBAC

Phân quyền động trên PostgreSQL. Quyền hiệu lực của một user là hợp của permission của mọi role user đó giữ. Permission do backend định nghĩa trong code. Role và phép gán role nằm trong database và đổi được qua API quản lý.

Không có: permission gán thẳng cho user, deny, phân cấp role, tenant, cache. `admin` không đặc cách: quyền chỉ đến từ mapping role → permission. Ngoại lệ duy nhất là role `developer` (không phân biệt hoa thường): user giữ role này được mọi permission trong catalog mà không cần dòng `role_permissions`. API không tạo hay đổi tên role thành `developer`.

Mọi câu trong tài liệu này đã đối chiếu với code: `backend/internal/modules/rbac/` (catalog, `HasPermission`), `rbac/management/` (quy tắc quản lý), `rbac/postgres/` (SQL), `rbac/rbachttp/` (middleware và route), `cmd/permission-sync/`, `migrations/20261117100100_rbac.sql`.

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

Dạng `resource.action`, chữ thường, phân tách bằng dấu chấm. Danh sách thuộc code: mỗi module khai báo permission của mình, `rbac.Catalog()` gom lại; không do API tạo. Đăng ký vào database bằng `go run ./cmd/permission-sync` (xem [Mở rộng core](extending.md)). Catalog có 38 permission (con số do `permissions_test.go` ghim). Resource có đủ tính năng dùng bộ chuẩn `list`, `read`, `create`, `update`, `delete` (xóa mềm hoặc xóa hẳn), `restore`, `purge`; resource nào không có tính năng nào thì không khai báo quyền đó:

| Permission | Mô tả | Dùng ở |
| --- | --- | --- |
| `content.list` | List content | GET `/contents` |
| `content.read` | Read content | GET `/contents/:id`, `/contents/:id/media`, `/contents/:id/categories`, `/contents/:id/tags` |
| `content.create` | Create content | POST `/contents` |
| `content.update` | Update content | PATCH `/contents/:id`, PUT `/contents/:id/media` |
| `content.delete` | Delete content | DELETE `/contents/:id` (xóa mềm) |
| `content.restore` | Restore content | POST `/contents/:id/undelete`, GET `/contents/deleted` |
| `content.purge` | Purge content | DELETE `/contents/:id/purge` |
| `content.publish` | Publish content | POST `/contents/:id/publish`, `/schedule`, `/cancel-schedule`, `/unpublish`, `/archive`, `/restore` (archived về draft, khác `content.restore`) |
| `roles.read` | Read roles and their permissions | GET `/permissions`, GET `/roles` |
| `roles.manage` | Create, update and delete custom roles | POST, PATCH, DELETE `/roles`, PUT `/roles/:id/permissions` |
| `users.roles.read` | Read the roles assigned to users | GET `/users/:id/roles` |
| `users.roles.manage` | Assign and revoke user roles | PUT `/users/:id/roles` |
| `users.read` | Read users | GET `/users`, GET `/users/:id` |
| `users.manage` | Create users and manage account status | POST `/users`, PATCH active |
| `users.credentials.manage` | Manage credentials and revoke sessions | PATCH email, PUT password, DELETE sessions |
| `categories.list` | List categories | GET `/categories`, GET `/categories/tree` |
| `categories.read` | Read categories | GET `/categories/:id` |
| `categories.create` | Create categories | POST `/categories` |
| `categories.update` | Update categories | PATCH `/categories/:id` |
| `categories.delete` | Delete categories | DELETE `/categories/:id` |
| `categories.reorder` | Reorder categories | POST `/categories/:id/move` |
| `tags.list` | List tags | GET `/tags` |
| `tags.read` | Read tags | GET `/tags/:id` |
| `tags.create` | Create tags | POST `/tags` |
| `tags.update` | Update tags | PATCH `/tags/:id` |
| `tags.delete` | Delete tags | DELETE `/tags/:id` |
| `media.list` | List media | GET `/media` |
| `media.read` | Read media | GET `/media/:id`, GET `/media/:id/file`, GET `/media/:id/variants`, GET `/media/:id/variants/:variant` |
| `media.create` | Create media | POST `/media` (upload) |
| `media.update` | Update media | PATCH `/media/:id` |
| `media.delete` | Delete media | DELETE `/media/:id` (xóa mềm) |
| `media.restore` | Restore media | POST `/media/:id/restore`, GET `/media/deleted` |
| `media.purge` | Purge media | DELETE `/media/:id/purge` (xóa vĩnh viễn, bỏ qua thời hạn lưu) |
| `media.publish` | Publish media | POST `/media/:id/publish`, `/unpublish` |
| `media_folders.list` | List media folders | GET `/media/folders` (chưa có route xem một thư mục và chưa xóa mềm, nên không có `read`, `restore`, `purge`) |
| `media_folders.create` | Create media folders | POST `/media/folders` |
| `media_folders.update` | Update media folders | PATCH `/media/folders/:id` |
| `media_folders.delete` | Delete media folders | DELETE `/media/folders/:id` |

Migration `20261128000100` chuẩn hóa tên theo bộ này mà không đổi khả năng của role hiện có: holder của `content.read`, `categories.read`, `tags.read`, `media.read` nhận thêm `*.list`; holder của `content.delete` nhận thêm `content.restore` và `content.purge`; holder của `media.delete` nhận thêm `media.purge`; `media.upload` đổi tên thành `media.create` và `media_folders.read` thành `media_folders.list` (phép gán giữ nguyên). Down gộp lại. Trước migration `20261127000100`/`20261127000200`, ba quyền gộp `categories.manage`, `tags.manage` và `media.manage` (chỉ dùng cho thư mục) cấp mọi thao tác ghi; migration đó tách chúng và xóa quyền gộp.

Route liên kết của Taxonomy dùng permission của Content, không có permission riêng: GET `/contents/:id/categories` và `/contents/:id/tags` đòi `content.read`; PUT hai route đó đòi `content.update`. Chi tiết ở [Taxonomy](taxonomy.md).

Permission ngoài catalog không bao giờ được cấp: `HasPermission` trả `false` mà không gọi database, kể cả khi tên đó có trong bảng `permissions`.

## System role và custom role

Role built-in duy nhất là `developer` (`is_system = true`), không có dòng `role_permissions` và giữ mọi permission trong catalog theo tên role. Không còn system role `admin`, `editor`, `viewer`; mọi role khác là custom role. `RoleSeeder` (`go run ./cmd/db-seed`) tạo `developer` và từ chối role cùng tên sai contract. `UserSeeder` gán role cho `admin@alvenix.vn` chỉ khi chính lượt đó tạo tài khoản. Trên production, `go run ./cmd/permission-sync -grant-developer <email>` tạo `developer` nếu chưa có và gán cho user active đó, xem mục Đăng ký permission. Kiểm tra quyền (`UserHasPermission`) trả true khi user có role tên `developer`, trước khi xét mapping. Seeder không chạy trong `goose up`.

Chỉ `developer` cấp được bốn protected management permissions (`roles.manage`, `users.roles.manage`, `users.manage`, `users.credentials.manage`) cho custom role; xem mục Phạm vi cấp quyền. Developer có toàn catalog nhưng không bypass business restrictions. Tài khoản và role developer không quản lý được qua API, nên hệ thống không tự khóa mình ra ngoài.

System role bất biến qua API: PATCH (kể cả chỉ đổi `description`), DELETE và PUT permissions trả 403. Không tạo hay đổi tên role thành `developer` (không phân biệt hoa thường, sau khi trim): 409.

Custom role (`is_system = false`) do `roles.manage` tạo, đổi tên, đổi mô tả, xóa và gán permission. Quy tắc:

- Chỉ developer đưa được `roles.manage`, `users.roles.manage`, `users.manage` hoặc `users.credentials.manage` vào custom role; người khác nhận 403. Tên ngoài catalog trả 400 `VALIDATION_ERROR` với `{"field":"permissions","code":"oneof"}`. POST và PATCH bỏ qua field `permissions`.
- Người không phải developer chỉ cấp hoặc gỡ permission mình đang giữ (mục Phạm vi cấp quyền).
- Actor không sửa được permission của role mình đang giữ: 403.
- Role còn user được gán không xóa được: 409.
- Gán role (không phải protected `developer`) đòi `users.roles.manage`; với người không phải developer, role thêm hoặc gỡ phải nằm trong phạm vi của họ.
- Actor không đổi role của chính mình (kể cả yêu cầu không đổi gì): 403.

## Phạm vi cấp quyền

Bốn protected management permissions: `roles.manage`, `users.roles.manage`, `users.manage`, `users.credentials.manage`. Chỉ `developer` cấp chúng cho custom role, nên chỉ developer tạo được người có đặc quyền phân quyền (ví dụ một role "Quản trị viên"). Người không phải developer chỉ thao tác trong phạm vi của mình, tức đúng các permission họ đang giữ, trừ bốn quyền trên (`scope` trong `rbac/management/service.go`):

| Thao tác | Luật với người không phải developer | Vi phạm |
| --- | --- | --- |
| PUT `/roles/:id/permissions` | Mọi permission thêm vào **và** bỏ ra phải nằm trong phạm vi. Permission mồ côi (ngoài catalog) bỏ ra tự do vì không cấp gì | 403 |
| PATCH, DELETE `/roles/:id` | Role phải không cấp gì ngoài phạm vi (không sửa hay xóa được role quản trị ngang hàng) | 403 |
| PUT `/users/:id/roles` | Mọi role thêm vào hoặc gỡ ra phải có tập permission nằm trong phạm vi | 403 |
| Mọi thao tác có user đích (quản lý user, gán role) | User đích không được giữ permission nào mà actor không có (`managementpg.Lock`), nên không chiếm được tài khoản mạnh hơn | 403 |

Developer không bị giới hạn phạm vi, nhưng vẫn không quản lý được tài khoản hay role developer và không đổi role của chính mình. `GET /auth/me` trả thêm `is_developer` để Admin khóa đúng ô; server vẫn là nơi quyết định.

## Đăng ký permission và cấp developer đầu tiên

Migration chỉ tạo schema. Permission của mọi module khai báo trong code (`rbac.Catalog()`) vào bảng `permissions` bằng CLI, chạy có chủ đích sau migration. API không tự chạy và không có endpoint tương ứng. Từ `backend/`, với `DATABASE_URL` như các CLI khác:

```sh
# Đăng ký permission còn thiếu; không đổi role hay phép gán nào.
go run ./cmd/permission-sync
# Lần deploy đầu: tạo user bằng create-user, rồi cấp developer cho user active đó.
go run ./cmd/permission-sync -grant-developer you@example.com
# Tạo lại khối catalog của admin.
go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts
```

- Chỉ thêm permission còn thiếu, không bao giờ xóa. Permission trong database nhưng ngoài catalog (orphan) được in ra. Không sửa `role_permissions` hay `user_roles` (trừ `-grant-developer`).
- `-ts <path>` ghi lại khối sinh sẵn trong `admin/src/features/identity/permissions.ts` từ cùng catalog.
- `-grant-developer <email>` đảm bảo system role `developer` tồn tại rồi gán cho user active đó, trong một transaction. Email không thuộc user nào, user inactive, hoặc đã có role không phải system tên `developer`: lỗi, không commit gì. Giá trị rỗng, đối số thừa hoặc flag lạ in usage và trả mã 1. Email được chuẩn hóa bằng `identity.NormalizeEmail` (trim, lowercase), cùng hàm với `create-user` và login.
- Đây là cách production có tài khoản đặc quyền đầu tiên: `db-seed` chỉ chạy với `APP_ENV` development/test trên loopback.

Sau khi deploy, user chưa có role nhận 403 trên mọi route Content và quản lý. Không có gì tự cấp quyền. Từ tài khoản developer, tạo custom role và gán cho user khác qua API.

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

**Permission item**: đúng hai field `name` và `description`. `GET /permissions` trả đủ permission của catalog, sắp xếp `name` tăng dần, đọc từ code chứ không từ database.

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
| 403 | `FORBIDDEN` | Thiếu permission; CSRF hoặc Origin sai; ghi lên system role; tự đổi role của mình; sửa permission của role mình giữ |
| 404 | `NOT_FOUND` | Role hoặc user hợp lệ về dạng nhưng không tồn tại |
| 409 | `CONFLICT` | Tên role trùng hoặc là `developer`; xóa role còn user |
| 500 | `INTERNAL_ERROR` | Lỗi database hay lỗi không nhận diện. Thông báo chung, không chi tiết |

### Thứ tự kiểm tra

`RequirePermission` (401, 403) → `:id` sai UUID (400, trước khi đọc body) → đọc body và validate không cần database (400) → trong một transaction: không tìm thấy (404) → quy tắc 403 → lỗi phụ thuộc dữ liệu (400 `exists`) hoặc 409. User thiếu quyền luôn nhận 403, kể cả với id sai. Lỗi body 400 đứng trước 403 và 404 theo dữ liệu.

Mọi management writer (User và RBAC) dùng chung protocol (`managementpg.Lock`): `pg_advisory_xact_lock` với key cố định trước; actor/target user rows `FOR UPDATE` theo UUID; các role còn lại theo UUID; sessions sau cùng. Không cần dòng seed nào. Revalidate active actor, exact principal session/expiry với thời gian hiện hành sau khi chờ, quyền live và developer protection trong transaction. Self-role change bị từ chối kể cả no-op. Chi tiết và concurrency test hand-off ở [User administration](user-administration.md).

`PUT /roles/:id/permissions` mà database thiếu dòng `permissions` cho một permission trong catalog (chưa chạy permission-sync) làm transaction thất bại với 500. Management không tạo permission.

## Migration

Từ `backend/`, theo [README](../README.md) (mục Goose CLI và SQL migrations):

```sh
goose -env=none status
goose -env=none up
goose -env=none status
go run ./cmd/permission-sync -grant-developer you@example.com
```

Thứ tự khi nâng cấp một môi trường: `up`, rồi `permission-sync`. API không tự chạy migration hay permission-sync.

**`permission-sync` là bước bắt buộc** sau mỗi deploy làm đổi catalog, theo đúng thứ tự migration Up rồi explicit `go run ./cmd/permission-sync`. API code catalog trả tên mới trước khi sync nhưng `PUT /roles/:id/permissions` với permission đó trả 500 cho tới khi sync xong. Lệnh không sửa mapping role: role tùy chỉnh muốn dùng permission mới phải được gán qua API. Không chạy trên dev/prod nếu chưa có authorization.

Down của `20261117100100_rbac.sql` xóa bốn bảng và mọi role, permission và phép gán. Không chạy Down trên database dev hay database có dữ liệu. Down chỉ chạy trong test integration, và chỉ trong schema ngẫu nhiên do chính test tạo bên trong `golang_core_test`, rồi test drop schema đó. Các package làm việc này: Content (`content/postgres`), RBAC (`rbac/postgres`) và Taxonomy (`taxonomy/postgres`). Test identity, test E2E ở `internal/app` và smoke chỉ chạy Up.

## Thêm permission cho module mới

1. Thêm hằng `Permission` và dòng mô tả vào `catalog` trong `internal/modules/rbac/permissions.go`. Tên dạng `resource.action`, tối đa 150 ký tự.
2. `developer` tự có permission mới theo tên role; không có ma trận system role để sửa. Gán cho custom role qua API.
3. Cập nhật test ghim catalog (`permissions_test.go` ghim danh sách catalog) và `TestManagementListPermissions`.
4. Gắn `rbachttp.RequirePermission(authz, rbac.<Quyền>)` cho từng route lúc `Register`. Thứ tự: đọc `Auth()` → `RequirePermission`; ghi `Auth()` → `CSRF()` → `RequirePermission`. Module nhận `authz` qua constructor như `contenthttp.New`.
5. Sau khi deploy, chạy `go run ./cmd/permission-sync` để tạo dòng permission. Trước bước này `GET /permissions` đã liệt kê permission mới (đọc từ code) nhưng `PUT /roles/:id/permissions` có permission đó trả 500.
6. Thêm test: route đòi đúng permission, user thiếu quyền nhận 403 và dữ liệu không đổi, không session 401, CSRF/Origin sai 403 trước khi hỏi quyền (mẫu: `internal/app/content_authz_test.go`).

## Test

Không cần database (`unset IDENTITY_TEST_DATABASE_URL && go test ./...` từ `backend/`), dùng repository và checker viết tay cùng `httptest`:

- `internal/modules/rbac`: catalog, `HasPermission`, service đăng ký permission và cấp developer trên repository giả (chuẩn hóa email, rollback, idempotent, role tên trùng, không đụng custom role). Fixture role admin/editor/viewer cho test nằm ở `internal/modules/rbac/rbactest`, không phải role của sản phẩm.
- `internal/modules/rbac/management`: quy tắc quản lý trên repository giả.
- `internal/modules/rbac/rbachttp`: `RequirePermission` (401, 403, fail closed không lộ chi tiết, panic khi dựng route, thứ tự middleware).
- `internal/app/management_authz_test.go` và `management_security_test.go`: router thật (`NewRouter`) với `Auth()`/`CSRF()` thật của Identity, `AuthorizationService` thật, service quản lý thật, repository trong memory. Phủ contract (body, role object bảy field, sắp xếp, status), leo thang quyền, thứ tự Auth/CSRF/Origin/quyền, route không tồn tại, fail closed và không rò rỉ trong response lẫn log.
- `internal/app/content_authz_test.go`, `content_auth_csrf_test.go`, `content_publish_authz_test.go`: Content với quyền, gồm sáu route chuyển trạng thái đòi `content.publish` (bundle `admin` và `editor` của `rbactest` được; `viewer`, user không role và custom role chỉ có `content.update` nhận 403; lỗi authorizer trả 500).
- `cmd/permission-sync`: parse flag, render khối `permissions.ts`.
- `cmd/db-seed`: parse `-class` (`DatabaseSeeder`, `UserSeeder`, `RoleSeeder`).

Cần database: test tự skip khi thiếu `IDENTITY_TEST_DATABASE_URL`. Biến này trỏ tới database local riêng tên `golang_core_test`, nhập bằng prompt ẩn như README. Role test cần quyền CREATE schema. Mỗi test tạo schema ngẫu nhiên, chạy Up và drop đúng schema đó. Không tự tạo database.

```sh
cd backend
go test -count=1 -race -v ./internal/modules/rbac/postgres
```

- `repository_integration_test.go`: cấu trúc schema, `gen_random_uuid()`, unique `lower(name)`, FK cascade, Down rồi Up, đăng ký permission (idempotent, không xóa, không đụng mapping) và `-grant-developer` (email không tồn tại hay inactive, role tên `developer` không phải system).
- `authorization_integration_test.go`: hợp qua nhiều role, không đặc cách tên `admin`, role `developer` được mọi permission trong catalog dù không có mapping, permission ngoài catalog, đổi quyền có hiệu lực ngay, lỗi database là lỗi chứ không phải `false`.
- `management_integration_test.go`: tạo, sửa, xóa role, system role bất biến, thay permission atomic, ghi đồng thời (gán so với xóa cùng một role), role mình giữ.
- `python3 scripts/smoke.py` (cần `goose`, `psql`, cùng biến trên): build các binary, chạy `permission-sync -grant-developer` cho user smoke, kiểm tra GET `/roles` trả 200 với đúng một role `developer` và 401 khi chưa đăng nhập, rồi chạy hành trình Taxonomy ([Taxonomy](taxonomy.md)).

Mô tả CI và smoke nằm ở [README](../README.md), mục CI và smoke test PostgreSQL.

## Giới hạn bảo mật

- Các ràng buộc RBAC chỉ được thực thi qua API quản lý và CLI. Database không có trigger hay constraint cho: system role bất biến, custom role không giữ bốn protected management permissions, không tự đổi role. Ghi trực tiếp vào database bằng SQL (hoặc công cụ khác ngoài API và CLI) có thể vượt qua tất cả.
- Không cache. Mỗi request đọc bảng thật, nên quyền thu hồi có hiệu lực ngay, nhưng mỗi route có một query kiểm quyền.
- Không có permission gán thẳng cho user, không deny, không phân cấp role, không tenant. Quyền là hợp của mọi role.
- Phạm vi so theo permission, không theo role: người giữ đủ mọi permission của một role (trừ quyền bảo vệ) thì gán được role đó.
- Rate limit login nằm trong memory của một instance, reset khi restart, và qua proxy hiện tại mọi client chung quota IP của proxy ([Identity](identity.md)). Không phải cơ chế chống brute force cho nhiều instance.
- Không còn quy tắc "admin cuối cùng": chỉ developer cấp được quyền quản lý, tài khoản developer không đổi được qua API, và không ai quản lý được user mạnh hơn mình. Raw SQL ngoài protocol và seed/permission-sync không quiesce có thể phá invariant; đây là maintenance/operator responsibility.
- HTTP test dùng repository giả, còn test database của RBAC gọi service quản lý trực tiếp, không qua HTTP. Đi qua HTTP trên database thật có hai chỗ: smoke (`scripts/smoke.py`: GET `/roles`, GET `/permissions` và hành trình Taxonomy) và E2E nghiệm thu `internal/app/taxonomy_e2e_integration_test.go`, nơi test gán role fixture editor, viewer và hai role tùy chỉnh qua `PUT /users/:id/roles` và `/roles` thật rồi kiểm tra quyền trên các route Taxonomy.

## Effective permissions trên `/me`

`GET /api/v1/auth/me` trả `{"data":{"user":{"id":"...","email":"..."},"csrf_token":"...","permissions":["content.read"],"is_developer":false}}`.
`permissions` là mảng string không trùng, theo thứ tự khai báo của `rbac.Catalog()` (không sắp xếp alphabet); không có quyền trả `[]`, không phải `null`.
Mỗi lần gọi đọc quyền hiện hành bằng `AuthorizationService.HasPermission` cho toàn catalog, không cache theo session hay thời điểm login. Thay đổi user-role hoặc role-permission có hiệu lực ở lần `/me` và request authorization kế tiếp.
Role có tên `developer` không phân biệt hoa/thường được mọi quyền trong catalog kể cả khi không có mapping; không có role-name bypass khác và không trả quyền ngoài catalog.
Session thiếu, sai hoặc hết hạn trả 401; lỗi đọc identity/quyền trả 500 `INTERNAL_ERROR` với thông báo `Internal server error`, không trả snapshot một phần.
Login vẫn chỉ trả user và CSRF token; logout, cookie và middleware giữ nguyên contract.

## A03.1 user administration

See [User administration API, lifecycle and deployment](user-administration.md) for the dedicated six-field DTO, routes, permissions, generation migration, shared writer locking and final-QA hand-off. Auth/me user fields remain unchanged.
