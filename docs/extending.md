# Mở rộng core

Thêm một năng lực nghiệp vụ bằng một module backend. Làm từng module, backend trước, màn hình sau. Module tham chiếu cho module nghiệp vụ mới là `content` ([Content](content.md)): mọi quy ước dưới đây trỏ tới file và hàm thật của nó. Identity là module xác thực; nó có vài chỗ khác quy ước (xem mục UUID) nên không dùng làm mẫu cho module mới. Mốc hiện tại nằm ở [Trạng thái chuẩn](baseline.md); cây package thật nằm ở [Kiến trúc](architecture.md).

Giữ identity, envelope HTTP và schema `users`/`sessions` làm hợp đồng dùng chung: đổi chúng thì cập nhật README và tài liệu trong `docs/` cùng lúc. Shell `admin/` không được tính là module. Lời gọi từ trình duyệt đi qua `admin/src/lib/api/` và phải theo [Identity](identity.md).

## Quy ước ba lớp

Một module là `backend/internal/modules/<tên>/` theo hình dạng của identity:

| Lớp | Package | Nội dung | Không được import |
| --- | --- | --- | --- |
| Service và repository | `<tên>` | Service, kiểu dữ liệu, `Repository` (mọi method nhận `context.Context` đầu tiên), lỗi sentinel (`ErrNotFound`, lỗi trùng khóa như `ErrSlugExists`). Lỗi trả ra là `*apperror.Error` | Gin, pgx, `net/http`, `internal/platform`, package con của module khác |
| SQL | `<tên>/postgres` | `New(pool *pgxpool.Pool) *Repository`. Map lỗi pgx sang sentinel của module | Gin, `net/http`, `<tên>http`, module khác |
| HTTP | `<tên>/<tên>http` | `New(service, auth, csrf gin.HandlerFunc)` và `Register(api *gin.RouterGroup)`. Bind bằng `httpapi.BindJSON`, trả bằng `httpapi.Success` / `httpapi.Fail`, truyền `c.Request.Context()` xuống service | pgx, `postgres/`, `identityhttp` hay `<tên>http` của module khác |

Nối dây chỉ nằm ở `cmd/api/main.go` (tạo repository từ pool, tạo service, tạo handler) và `internal/app/routes.go` (`NewRouter` nhận handler, gọi `Register`). Ví dụ thật ở mục Module tham chiếu: content.

## Quy tắc phụ thuộc giữa module

1. **Chỉ qua gói gốc.** Module A chỉ import gói gốc của module B để dùng hợp đồng: kiểu, interface, sentinel, hàm như `identity.PrincipalFromContext`. Không import `B/postgres` hay `B/<B>http`. Không đọc hay ghi bảng của module khác; cần dữ liệu đó thì gọi service của module sở hữu qua interface do A khai báo. Ngoại lệ duy nhất đang có là **X1**, mô tả ở mục Ngoại lệ X1 bên dưới.
2. **Dependency qua constructor.** Service nhận repository (và service khác, nếu cần) làm tham số. Không biến toàn cục, không `init()`, không registry. `cmd/api` là nơi duy nhất biết concrete type.
3. **Middleware xác thực là `gin.HandlerFunc`.** Adapter HTTP của module nghiệp vụ nhận hai tham số `auth, csrf gin.HandlerFunc`; `cmd/api` truyền `auth.Auth()` và `auth.CSRF()`. Adapter không import `identityhttp`. Nhờ vậy module không dính vào kiểu `*identityhttp.Handler`, và test chỉ cần truyền hàm giả.

`internal/platform` không import module. `internal/shared` chỉ dùng thư viện chuẩn. Bảng đầy đủ nằm ở [Kiến trúc](architecture.md).

## Permission của module

Mỗi module tự khai báo permission trong `permissions.go` ở gói gốc của nó (xem `content/permissions.go`): hằng số chuỗi không kiểu (`PermRead = "orders.read"`) và hàm `Permissions() []permission.Def`. Gói gốc không import `rbac`; handler truyền thẳng hằng số vào `rbachttp.RequirePermission`.

Thêm module mới:

1. Tạo `modules/<tên>/permissions.go` theo mẫu trên. Module mới dùng bộ chuẩn bám Filament Shield: `permission.Resource("orders")` sinh `orders.list`, `read`, `create`, `update`, `delete` (xóa tạm), `restore`, `purge` (xóa vĩnh viễn). Thêm hành động tùy chọn hoặc riêng bằng tham số: `permission.Resource("orders", permission.Reorder, permission.Action{Name: "publish", Verb: "Publish"})`. Tùy chọn có sẵn: `Reorder`, `Replicate`, `DeleteAny`, `RestoreAny`, `PurgeAny` (chỉ thêm khi module có API hàng loạt). Hằng số cho handler (`PermList = "orders.list"`…) vẫn viết tay trong module. Resource nào thiếu tính năng (ví dụ không xóa mềm) khai báo bằng `permission.Actions("tags", permission.List, permission.Read, ...)` để không sinh quyền không có route. `content`, `media` và `taxonomy` đã theo bộ chuẩn; `identity` (`users.*`) và `roles.*` là quản trị, giữ tên riêng.
2. Thêm `<tên>.Permissions()` vào `catalog` trong `rbac/permissions.go` (một dòng; thứ tự ở đây là thứ tự hiển thị).
3. Từ `backend/`, chạy `go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts`. Lệnh ghi permission thiếu vào bảng `permissions`, in phần mồ côi (có trong database nhưng không module nào khai báo; không bị xóa) và sinh lại khối `permissionCatalog` của admin. Lệnh không đụng role, `role_permissions` hay `user_roles`.
4. Cấp quyền cho role nào là việc của người có quyền phân quyền, qua màn Roles. `developer` có mọi permission trong catalog ngay.

Test `TestAdminPermissionsFileMatchesCatalog` (`cmd/permission-sync`) báo lỗi nếu quên bước 3 phần admin. API không tự chạy lệnh này lúc khởi động.

## Xác thực và CSRF cho route

Cả hai là method của `*identityhttp.Handler` và trả `gin.HandlerFunc`.

- **Route đọc** (GET): chỉ `Auth()`. Trong `Register`, nhóm route đọc dùng `h.auth`. Không phiên, hết hạn hay user inactive trả 401. Principal vào `c.Request.Context()`.
- **Route ghi** (POST, PUT, PATCH, DELETE): `Auth()` rồi `CSRF()`, đúng thứ tự (trong `Register`: `api.Group("/contents", noStore, h.auth, h.csrf)`), vì `CSRF()` đọc Principal do `Auth()` đặt. `CSRF()` kiểm tra đúng một header `X-CSRF-Token` khớp token của phiên (sai là 403 `CSRF validation failed`), rồi kiểm tra Origin theo `APP_ORIGIN` (sai là 403 `Origin not allowed`). Kiểm tra Origin đã nằm trong `CSRF()`; không gắn thêm `Origin()`.
- `CSRF()` bỏ qua GET, HEAD, OPTIONS. Không đặt thao tác đổi dữ liệu trên các method này.
- Lấy người gọi bằng `identity.PrincipalFromContext(c.Request.Context())`, trả `(identity.Principal, bool)`. Sau `Auth()` thì `ok` luôn true. Principal có `User.ID`, `User.Email`, `CSRFToken`, `ExpiresAt`, không có session token thô.
- `Cache-Control: no-store`: identity gắn cho path `/api/v1/auth/`. Module Content gắn cho mọi route `/contents` bằng middleware `noStore` trong `contenthttp/handler.go`, đứng đầu mỗi nhóm route và chạy trước `auth`/`csrf`, nên cả phản hồi 401 và 403 cũng có header. Module mới cần chặn cache phản hồi thì theo mẫu này.
- `BindJSON` không giới hạn kích thước body. Handler ghi bọc `http.MaxBytesReader` trước khi bind: login dùng 16 KiB, content dùng `maxBodyBytes` (1 MiB). Body vượt giới hạn làm `BindJSON` trả 400.

## Migration theo module

File ở `backend/migrations/`, tên `<timestamp>_<module>.sql` theo mẫu `20261109000100_identity.sql`. Thay đổi sau của cùng module thêm hậu tố mô tả: `<timestamp>_<module>_<thay đổi>.sql`. Một migration thuộc một module. Bảng của module không có khóa ngoại sang bảng module khác trừ khi card ghi rõ và chủ module kia đồng ý (X1 là trường hợp đã được duyệt, mục dưới).

Đặt tên constraint tường minh (ví dụ `contents_slug_key`) để adapter map lỗi theo `ConstraintName`, như `mapError` của content với `contents_slug_key` và identity với `users_email_key`. Migration tham chiếu: `backend/migrations/20261114000100_content.sql`.

API không tự migrate. Từ `backend/`, sau khi export `GOOSE_DRIVER`, `GOOSE_DBSTRING` và `GOOSE_MIGRATION_DIR=./migrations`:

```sh
goose -env=none create <tên> sql
```

Viết SQL cho `-- +goose Up` và `-- +goose Down` trước khi `goose -env=none up`. Goose giữ bảng version riêng. Không ghi credential trong file SQL. Không chạy Down trên dev hoặc database đang có dữ liệu. Chi tiết cài Goose v3.29.0 nằm ở README gốc.

## Validation

`binding` và `httpapi.BindJSON` chỉ kiểm hình dạng request: body là đúng một JSON value không null, đúng kiểu, và (nếu cần) field có mặt. Mọi luật nghiệp vụ nằm ở service: trim, required, max, min, format, oneof, giá trị mặc định. Service trả `apperror.Validation` kèm `Fields` (field và code).

- **Handler.** Struct request chỉ liệt kê field client được điều khiển, như `createRequest` trong `content/contenthttp/handler.go`; `id`, timestamp và field lạ bị bỏ qua khi decode. Content không đặt tag `binding` nào. Nếu cần tag thì chỉ dùng tag hình dạng như `required`, như `binding:"required"` của login ở `identityhttp/handler.go`. Không đặt `max`, `min`, `email`, `oneof`, `len` hay regex trong `binding`: chúng chạy trước khi service trim, và tạo hai nơi sinh code lỗi cho cùng một field.
- **Query và path param.** Handler chỉ parse kiểu và điền mặc định (`parseListQuery` dùng `strconv.Atoi`, sai kiểu trả `{Field: name, Code: "type"}`). Khoảng giá trị và tập giá trị cho phép (`page`, `per_page`, `sort`, `order`, `status`) do `Service.List` kiểm.
- **Service.** `content/service.go` (`Service.Create`, `Service.Get`, `Service.List`) trim đầu vào, gom lỗi mọi field vào một slice `[]apperror.FieldError`, rồi trả một lần bằng helper `invalid(fields)` (`apperror.New(apperror.Validation, "", nil)` gán `Fields`). Client nhận 400 `VALIDATION_ERROR` với `details` gồm `field` và `code`, không có giá trị bị từ chối.
- **Code lỗi** dùng tên validator tag: `required`, `max`, `min`, `format`, `oneof`, `uuid`, `type`. `BindJSON` sinh `type` (sai kiểu JSON) và tên tag của validator; service dùng cùng bộ tên.
- **Database** giữ thêm `CHECK` khớp luật của service làm lớp phòng thủ cuối (`contents_title_check`, `contents_slug_check`, `contents_status_check`, `contents_lifecycle_check`). Service vẫn kiểm trước để trả 400 thay vì 500.

Trích từ `Service.Create` (`content/service.go`):

```go
title := strings.TrimSpace(in.Title)
switch {
case title == "":
	fields = append(fields, apperror.FieldError{Field: "title", Code: "required"})
case utf8.RuneCountInString(title) > maxTitleRunes:
	fields = append(fields, apperror.FieldError{Field: "title", Code: "max"})
case strings.ContainsRune(title, 0):
	fields = append(fields, apperror.FieldError{Field: "title", Code: "format"})
}
// ... các field khác ...
// POST creates drafts only; the other statuses come from the lifecycle routes.
if in.Status != "" && Status(in.Status) != StatusDraft {
	fields = append(fields, apperror.FieldError{Field: "status", Code: "oneof"})
}
if len(fields) > 0 {
	return Content{}, invalid(fields)
}
```

Lỗi nghiệp vụ từ repository đi qua `translate(operation, err)`: sentinel thành `NotFound` hoặc `Conflict` với message cố định, còn lại thành `Internal` bọc cause bằng `fmt.Errorf("%s: %w", operation, err)`.

## UUID

- **Cột.** `id uuid PRIMARY KEY DEFAULT gen_random_uuid()` (xem `contents` trong `20261114000100_content.sql`). Database sinh ID; `INSERT` không truyền `id`, client không gửi `id` khi tạo.
- **Đọc ra.** Repository chọn `id::text` (hằng `columns` trong `content/postgres/repository.go`, cả `SELECT` lẫn `RETURNING`), nên `ID` trong kiểu của module là `string`. Tham số `id` truyền vào SQL là chuỗi, so sánh `WHERE id = $1`.
- **Kiểm dạng ở service.** Service kiểm dạng UUID trước khi gọi repository. `content/service.go` có `uuidPattern`; `Service.Get` trả `apperror.Validation` với `Fields: {Field: "id", Code: "uuid"}` (400) khi không khớp, rồi `strings.ToLower(id)` trước `ByID`. Không để id sai dạng chạm tới PostgreSQL: nó trả lỗi `22P02` và route thành 500. Repository không map `22P02`.
- **Phân biệt.** Id sai dạng là 400 `id`/`uuid`. Id đúng dạng nhưng không có dòng là `ErrNotFound`, tức 404.
- **Ngoại lệ: identity.** `identity.Service.CreateUser` (`identity/service.go`) tự sinh UUID v4 bằng `crypto/rand` trong Go, và `users.id` là `uuid PRIMARY KEY` không có `DEFAULT` (`20261109000100_identity.sql`). Đó là code có sẵn, không phải mẫu cho module mới và không cần sửa.

## Transaction (quy ước tạm thời)

Transaction được dùng ở `Repository.ReplaceSession` trong `identity/postgres/repository.go`, ở các method quản lý của `rbac/postgres` và ở các method của `taxonomy/postgres` (reparent, tạo category có cha, thay liên kết). Quy ước dưới đây rút từ `ReplaceSession`; ví dụ có khóa nằm ngay sau nó.

- **Nằm trong một method của repository.** Method đó là đơn vị nguyên tử, và interface ở gói gốc nói rõ như vậy (`ReplaceSession` ghi "inserts and revokes the previous token atomically" ở `identity/repository.go`). Service không mở transaction, không giữ `pgx.Tx`, không import pgx.
- **Dạng cố định:** `pool.Begin(ctx)`, rồi ngay sau đó `defer tx.Rollback(ctx)`, các câu SQL tham số hóa (`$1`, `$2`, ...) qua `tx`, cuối cùng `return tx.Commit(ctx)`. Lỗi ở bất kỳ bước nào thì return, `Rollback` chạy qua `defer`; sau `Commit` thành công thì `Rollback` không có tác dụng.

```go
func (r *Repository) ReplaceSession(ctx context.Context, s identity.Session, previous *[32]byte) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// ... SELECT ... FOR SHARE, INSERT INTO sessions ... bằng tx.QueryRow / tx.Exec ...
	if previous != nil {
		if _, err = tx.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, previous[:]); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
```

Ví dụ có khóa dòng: `ReplaceContentCategories` trong `taxonomy/postgres/repository.go` thay toàn bộ category của một content. Cả method là một transaction; khóa dòng content trước, rồi khóa các dòng được tham chiếu, rồi mới ghi. Rollback chạy với `context.WithoutCancel(ctx)` để request bị hủy vẫn rollback được:

```go
func (r *Repository) ReplaceContentCategories(ctx context.Context, contentID string, ids []string) ([]taxonomy.Category, error) {
	tx, err := r.begin(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	// replaceLinks: khóa dòng content FOR NO KEY UPDATE (404 nếu không còn sống),
	// khóa category được gửi lên FOR KEY SHARE theo thứ tự id (thiếu thì ErrCategoryRefNotFound),
	// xóa liên kết thừa, thêm liên kết thiếu ON CONFLICT DO NOTHING.
	if err := replaceLinks(ctx, tx, categoryLinks, contentID, ids); err != nil {
		return nil, err
	}
	items, err := queryCategories(ctx, tx, categoriesOfContentSQL, contentID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}
	return items, nil
}
```

Quy tắc rút ra: khóa theo thứ tự cố định (content trước, id tăng dần) để hai transaction không chờ nhau vòng tròn; việc cần tuần tự hóa toàn module (reparent) dùng một `pg_advisory_xact_lock` ở câu đầu tiên; mọi khóa do PostgreSQL giữ, không có mutex trong Go.

- **Không giữ transaction qua I/O mạng không phải database** (gọi HTTP ngoài, gửi email, đọc file lớn) và không làm việc tốn CPU bên trong. Chuẩn bị mọi giá trị ở service trước khi gọi repository: identity hash password trước `CreateUser` và sinh token trước `ReplaceSession`.
- **Không có abstraction dùng chung.** Không `WithTx`, unit-of-work, transaction trong `context.Context`, và không để `Repository` nhận `pgx.Tx`. Mỗi method tự mở và tự đóng transaction của nó.
- **Việc nguyên tử trải qua nhiều repository hoặc nhiều module** (ví dụ ghi bảng của hai module trong một transaction) chưa có cơ chế, và quy tắc phụ thuộc cấm module ghi bảng của module khác. Card phải nêu quyết định thiết kế trước khi code; không tự thêm abstraction hay đưa transaction vào service.

## Ngoại lệ X1: liên kết Taxonomy và Content

Quy tắc phụ thuộc cấm module ghi bảng của module khác. X1 là ngoại lệ duy nhất đã được duyệt, và phạm vi của nó hẹp:

- `content_categories` và `content_tags` thuộc Taxonomy và có khóa ngoại sang `contents`.
- Repository Taxonomy **ghi** hai bảng liên kết và **đọc** `contents` (kiểm tra content còn sống, khóa dòng bằng `FOR NO KEY UPDATE` khi thay liên kết). Nó không bao giờ ghi `contents`.
- Content **chỉ đọc** hai bảng liên kết, bằng `EXISTS` trong bộ lọc `category_id`/`tag_id` của danh sách. Không ghi, không `JOIN`, không đọc `categories` hay `tags`.
- Hai module không import nhau. Sự phụ thuộc chỉ nằm ở schema và SQL.

Muốn thêm ngoại lệ khác, card phải nêu rõ phạm vi như trên và được chủ module kia đồng ý; không suy rộng X1 sang module khác. Chi tiết và lý do ở [Taxonomy](taxonomy.md).

## Module tham chiếu: content

`backend/internal/modules/content/` là mẫu đầy đủ cho ba lớp. Có tạo, xem chi tiết, danh sách, cập nhật một phần (PATCH) và xóa mềm (DELETE); hợp đồng route nằm ở [Content](content.md) và [Hợp đồng HTTP](http.md). Mọi tên `httpapi`, `apperror`, `identity` trong tài liệu này là API thật hiện tại.

| Lớp | File | Có gì đáng đối chiếu |
| --- | --- | --- |
| Service và repository | `content/content.go` | Kiểu `Content`, `Repository` (mọi method nhận `context.Context` đầu tiên), sentinel `ErrNotFound` và `ErrSlugExists`, hằng giới hạn danh sách |
| | `content/service.go` | `NewService(repo)`, validation ở `Create`/`Get`/`List`, `uuidPattern`, `invalid`, `translate` |
| SQL | `content/postgres/repository.go` | `New(pool *pgxpool.Pool) *Repository`, `columns` với `id::text`, `orderBy` là nguồn duy nhất của `ORDER BY`, `mapError` đổi `pgx.ErrNoRows` và `contents_slug_key` sang sentinel |
| HTTP | `content/contenthttp/handler.go` | `New(service, auth, csrf, authz)`, `Register`, `createRequest`, `present`, `parseListQuery` |
| Migration | `backend/migrations/20261114000100_content.sql` | `gen_random_uuid()`, constraint đặt tên, `CHECK`, chỉ mục |

Constructor và `Register` của adapter HTTP:

```go
type Handler struct {
	service *content.Service
	auth    gin.HandlerFunc
	csrf    gin.HandlerFunc
}

// New takes the session middleware from cmd/api: auth is Auth(), csrf is CSRF().
func New(service *content.Service, auth, csrf gin.HandlerFunc) *Handler {
	return &Handler{service: service, auth: auth, csrf: csrf}
}

// noStore marks every Content response as uncacheable. It runs before auth and
// csrf so their 401 and 403 responses carry the header too.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

// Register mounts /contents: reads use auth only, POST, PATCH and DELETE use
// auth then csrf. Every route starts with noStore.
func (h *Handler) Register(api *gin.RouterGroup) {
	read := api.Group("/contents", noStore, h.auth)
	read.GET("", h.list)
	read.GET("/:id", h.get)
	write := api.Group("/contents", noStore, h.auth, h.csrf)
	write.POST("", h.create)
	write.PATCH("/:id", h.update)
	write.DELETE("/:id", h.delete)
}
```

Handler ghi (`create`): bọc `http.MaxBytesReader`, `httpapi.BindJSON`, gọi service với `c.Request.Context()`, rồi `httpapi.Success(c, http.StatusCreated, ...)`. Mọi nhánh lỗi gọi `httpapi.Fail(c, err)` rồi `return`. Không tự ghi JSON lỗi và không log lại cùng lỗi: middleware làm việc đó.

Nếu module cần biết ai gọi, dùng `identity.PrincipalFromContext(c.Request.Context())` trong handler rồi truyền `p.User.ID` xuống service như một tham số; service không đọc context của Gin.

### Nối dây trong `cmd/api` và `internal/app`

`backend/cmd/api/main.go`, trong `run()`:

```go
identityService := identity.NewService(identitypg.New(pool), cfg.SessionTTL)
auth := identityhttp.New(identityService, cfg.AppOrigin, cfg.SessionCookieSecure)
contentService := content.NewService(contentpg.New(pool))
rbacRepo := rbacpg.New(pool)
authz := rbac.NewAuthorizationService(rbacRepo)
contentAPI := contenthttp.New(contentService, auth.Auth(), auth.CSRF(), authz)
rbacAPI := rbachttp.NewManagementHandler(management.NewService(rbacRepo), auth.Auth(), auth.CSRF(), authz)
// ...
Handler: app.NewRouter(logger, pool, cfg.DBHealthTimeout, auth, contentAPI, rbacAPI),
```

`backend/internal/app/routes.go`:

```go
func NewRouter(logger *slog.Logger, db Pinger, healthTimeout time.Duration, auth *identityhttp.Handler, contents *contenthttp.Handler, registrars ...Registrar) *gin.Engine
```

`NewRouter` gọi `auth.Register(api)` rồi `contents.Register(api)`, mỗi lời gọi nằm sau guard `!= nil` để test dựng router không cần module. Module mới làm tương tự: thêm tham số cuối cho `NewRouter` (kiểu `*<tên>http.Handler`), thêm khối `if <tên> != nil { <tên>.Register(api) }` sau `contents.Register(api)`, và trong `main.go` tạo `<tên>Service` rồi `<tên>http.New(<tên>Service, auth.Auth(), auth.CSRF())`. Module cũng có thể vào qua tham số `registrars ...Registrar` (cách handler quản lý RBAC được nối) khi không muốn đổi chữ ký ở các test hiện có. Handler nhận `Auth()` và `CSRF()` một lần mỗi thứ; adapter tự chọn route nào dùng `auth`, route nào dùng `auth` rồi `csrf`.

Các lời gọi `NewRouter` hiện có ngoài `main.go`: `internal/app/routes_test.go` (ba chỗ), `internal/app/contract_test.go` (một chỗ), đều truyền `nil, nil` cho `auth` và `contents`; và `internal/app/content_auth_csrf_test.go` (`newAuthTestFixture`) truyền module thật. Card thêm đối số mới (`nil` cho ba file test này nếu không cần module trong test); không sửa assertion nào.

### Lệnh kiểm tra

Từ `backend/`, không cần database:

```sh
gofmt -l .
go vet ./...
unset IDENTITY_TEST_DATABASE_URL && go test ./...
out_dir=$(mktemp -d)
go build -o "$out_dir/api" ./cmd/api
go build -o "$out_dir/create-user" ./cmd/create-user
go build -o "$out_dir/cleanup-sessions" ./cmd/cleanup-sessions
go build -o "$out_dir/permission-sync" ./cmd/permission-sync
go build -o "$out_dir/db-seed" ./cmd/db-seed
rm -rf "$out_dir"
```

`gofmt -l .` phải không in gì. Test integration PostgreSQL và smoke chạy riêng trên database local `golang_core_test` theo README gốc, mục Kiểm tra và CI.

## Điểm vào cho module nghiệp vụ tiếp theo

| Việc | File và hàm hiện tại |
| --- | --- |
| Tạo ba package của module | `backend/internal/modules/<tên>/`, `<tên>/postgres/`, `<tên>/<tên>http/` |
| Tạo repository, service, handler | `cmd/api/main.go`, trong `run()`, sau dòng `contentAPI := contenthttp.New(contentService, auth.Auth(), auth.CSRF(), authz)` (mẫu: [content](content.md)) |
| Lấy `Auth()` và `CSRF()` để truyền cho handler | biến `auth` (`*identityhttp.Handler`) trong `run()` |
| Nhận handler và đăng ký route | `internal/app/routes.go`, `NewRouter(logger, db, healthTimeout, auth, contents)`: thêm tham số cuối và `Register(api)` sau `contents.Register(api)`, có guard `!= nil` |
| Cập nhật lời gọi `NewRouter` | `cmd/api/main.go`, `internal/app/routes_test.go`, `internal/app/contract_test.go`, `internal/app/content_auth_csrf_test.go` |
| Schema | `backend/migrations/<timestamp>_<tên>.sql`, `id uuid PRIMARY KEY DEFAULT gen_random_uuid()` |
| Validation, UUID, transaction | `<tên>/service.go` (luật và `Fields`, kiểm dạng UUID), `<tên>/postgres/repository.go` (`id::text`, transaction nếu cần) |
| Biến môi trường mới (nếu có) | `config.Config` và `config.Load` trong `internal/config/config.go`, mặc định ở `backend/.env.example` |
| Tài liệu hợp đồng | `docs/` của module, README gốc nếu đổi lệnh hay cấu hình |

## Checklist giao card module cho agent

Dán vào card. Thiếu mục nào thì card chưa đủ để giao.

```text
Module: <tên>

1. Module sở hữu
   - Package: backend/internal/modules/<tên>/ (gói gốc, postgres/, <tên>http/)
   - Bảng sở hữu: <danh sách>. Không đọc/ghi bảng module khác.
   - Phụ thuộc module khác (chỉ gói gốc, qua constructor): <không | liệt kê>

2. Route / API contract
   | Method | Path | Auth (Auth / Auth+CSRF / công khai) | Body (field, kiểu, ràng buộc) | Thành công | Lỗi (HTTP + code) |
   - Đọc: Auth(). Ghi: Auth() rồi CSRF() (đã gồm Origin). Công khai: nêu lý do.
   - Adapter dùng New(service, auth, csrf gin.HandlerFunc); main.go truyền auth.Auth(), auth.CSRF().
   - Validation: binding chỉ kiểm hình dạng; luật (required/max/min/format/oneof) và Fields ở service.
   - Id: uuid DEFAULT gen_random_uuid(), đọc bằng id::text, service kiểm dạng UUID -> 400 field id code uuid.
   - Transaction: không cần | cần (method repository, Begin + defer Rollback + Commit). Nhiều repository/module: nêu quyết định trước.
   - Mapping lỗi nghiệp vụ -> apperror kind.

3. Migration
   - <timestamp>_<tên>.sql, Up và Down, constraint đặt tên tường minh, id uuid PRIMARY KEY DEFAULT gen_random_uuid(). Hoặc "không có".

4. File dùng chung sẽ chạm
   - backend/cmd/api/main.go: tạo repository/service, <tên>http.New(service, auth.Auth(), auth.CSRF()), truyền vào NewRouter
   - backend/internal/app/routes.go: thêm tham số handler, Register, guard nil
   - backend/internal/app/routes_test.go, contract_test.go, content_auth_csrf_test.go: chỉ thêm đối số cho NewRouter, không sửa assertion
   - backend/internal/config (config.Config, config.Load) + backend/.env.example: chỉ khi có biến mới
   - Không chạm: admin/, go.mod, go.sum (trừ khi card ghi rõ), migration đã có, hợp đồng identity

5. Tiêu chí nghiệm thu
   - Mỗi dòng route ở mục 2 có test (HTTP với middleware giả, service với repository giả) chạy không cần database
   - Mỗi code validation của service có test; id sai dạng UUID trả 400 field id code uuid
   - Route ghi từ chối thiếu CSRF/Origin; route đọc trả 401 khi chưa đăng nhập
   - Package gốc không import Gin, pgx, net/http; không import postgres/ hay <tên>http của module khác
   - Không log body, token, cookie, URL database, lỗi driver thô
   - Từ backend/: gofmt -l . rỗng; go vet ./... ; go test ./... (đã unset IDENTITY_TEST_DATABASE_URL); build ./cmd/api, ./cmd/create-user, ./cmd/cleanup-sessions, ./cmd/permission-sync, ./cmd/db-seed ra thư mục mktemp
   - Login/me/logout, session/CSRF, health/readiness và schema users/sessions không đổi
   - Docs trong docs/ cập nhật nếu hợp đồng chung đổi
```

## Cấu hình mới

Thêm field vào `config.Config` và kiểm tra trong `config.Load`. Biến đã đặt nhưng rỗng là cấu hình sai. Process thoát mã 1 trước khi mở pool hoặc listener. Ghi mặc định vào `backend/.env.example` không kèm credential; file này chỉ để tham khảo.

## Test

`go test ./...` từ `backend/` phải chạy được không cần database. Dùng test double cho config, HTTP và repository. Mẫu: `content/service_test.go` (`memoryRepo`), `content/contenthttp/handler_test.go` (`httptest` với `fakeAuth` và `fakeCSRF`), `internal/app/content_auth_csrf_test.go` (router thật với identity), `internal/app/contract_test.go`.

Integration PostgreSQL chỉ chạy khi biến môi trường trỏ tới database local riêng (identity và content đang dùng `IDENTITY_TEST_DATABASE_URL` và database `golang_core_test`; mẫu: `content/postgres/repository_integration_test.go`). Test tạo schema ngẫu nhiên, chạy Up, rồi drop đúng schema đó. Không reset `public`. Down chỉ chạy trong schema ngẫu nhiên do chính test tạo bên trong `golang_core_test`, không bao giờ trên database dev hay database có dữ liệu. Các package làm việc này: Content (`content/postgres`), RBAC (`rbac/postgres`) và Taxonomy (`taxonomy/postgres`); test identity, E2E ở `internal/app` và smoke chỉ chạy Up. Không tự tạo database. Mẫu test E2E qua HTTP trên PostgreSQL thật: `internal/app/taxonomy_e2e_integration_test.go` (xem [Taxonomy](taxonomy.md), mục Test).

Lệnh format, vet, build và smoke nằm ở README gốc, mục Kiểm tra và CI.

## Việc không làm trong core này

- Không load `.env` trong process.
- Không migrate lúc startup.
- Không log secret, body, cookie, token, URL database hay lỗi driver thô.
- Không tin `X-Forwarded-For` khi chưa có danh sách proxy được khai báo.
- Không mở CORS cross-origin. Client cùng origin với `APP_ORIGIN`.
- Không thêm ORM, JWT, Redis, container DI hay registry module cho đến khi hợp đồng core đổi có chủ đích.
