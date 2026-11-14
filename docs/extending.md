# Mở rộng core

Thêm một năng lực nghiệp vụ bằng một module backend. Làm từng module, backend trước, màn hình sau. Module thật để đối chiếu là identity và [content](content.md). Mốc hiện tại nằm ở [Trạng thái chuẩn](baseline.md); cây package thật nằm ở [Kiến trúc](architecture.md).

Giữ identity, envelope HTTP và schema `users`/`sessions` làm hợp đồng dùng chung: đổi chúng thì cập nhật README và tài liệu trong `docs/` cùng lúc. Shell `admin/` không được tính là module. Lời gọi từ trình duyệt đi qua `admin/src/lib/api/` và phải theo [Identity](identity.md).

## Quy ước ba lớp

Một module là `backend/internal/modules/<tên>/` theo hình dạng của identity:

| Lớp | Package | Nội dung | Không được import |
| --- | --- | --- | --- |
| Service và repository | `<tên>` | Service, kiểu dữ liệu, `Repository` (mọi method nhận `context.Context` đầu tiên), lỗi sentinel (`ErrNotFound`, lỗi trùng khóa). Lỗi trả ra là `*apperror.Error` | Gin, pgx, `net/http`, `internal/platform`, package con của module khác |
| SQL | `<tên>/postgres` | `New(pool *pgxpool.Pool) *Repository`. Map lỗi pgx sang sentinel của module | Gin, `net/http`, `<tên>http`, module khác |
| HTTP | `<tên>/<tên>http` | `New(...)` và `Register(api *gin.RouterGroup)`. Bind bằng `httpapi.BindJSON`, trả bằng `httpapi.Success` / `httpapi.Fail`, truyền `c.Request.Context()` xuống service | pgx, `postgres/`, `identityhttp` hay `<tên>http` của module khác |

Nối dây chỉ nằm ở `cmd/api/main.go` (tạo repository từ pool, tạo service, tạo handler) và `internal/app/routes.go` (nhận handler, gọi `Register`).

## Quy tắc phụ thuộc giữa module

1. **Chỉ qua gói gốc.** Module A chỉ import gói gốc của module B để dùng hợp đồng: kiểu, interface, sentinel, hàm như `identity.PrincipalFromContext`. Không import `B/postgres` hay `B/<B>http`. Không đọc hay ghi bảng của module khác; cần dữ liệu đó thì gọi service của module sở hữu qua interface do A khai báo.
2. **Dependency qua constructor.** Service nhận repository (và service khác, nếu cần) làm tham số. Không biến toàn cục, không `init()`, không registry. `cmd/api` là nơi duy nhất biết concrete type.
3. **Middleware xác thực là `gin.HandlerFunc`.** Adapter HTTP của module nghiệp vụ nhận `auth.Auth()` và `auth.CSRF()` từ `cmd/api` dưới dạng `gin.HandlerFunc`; nó không import `identityhttp`. Nhờ vậy module không dính vào kiểu `*identityhttp.Handler`, và test chỉ cần truyền hàm giả.

`internal/platform` không import module. `internal/shared` chỉ dùng thư viện chuẩn. Bảng đầy đủ nằm ở [Kiến trúc](architecture.md).

## Xác thực và CSRF cho route

Cả hai là method của `*identityhttp.Handler` và trả `gin.HandlerFunc`.

- **Route đọc** (GET): chỉ `Auth()`. Không phiên, hết hạn hay user inactive trả 401. Principal vào `c.Request.Context()`.
- **Route ghi** (POST, PUT, PATCH, DELETE): `Auth()` rồi `CSRF()`, đúng thứ tự, vì `CSRF()` đọc Principal do `Auth()` đặt. `CSRF()` kiểm tra đúng một header `X-CSRF-Token` khớp token của phiên (sai là 403 `CSRF validation failed`), rồi kiểm tra Origin theo `APP_ORIGIN` (sai là 403 `Origin not allowed`). Kiểm tra Origin đã nằm trong `CSRF()`; không gắn thêm `Origin()`.
- `CSRF()` bỏ qua GET, HEAD, OPTIONS. Không đặt thao tác đổi dữ liệu trên các method này.
- Lấy người gọi bằng `identity.PrincipalFromContext(c.Request.Context())`, trả `(identity.Principal, bool)`. Sau `Auth()` thì `ok` luôn true. Principal có `User.ID`, `User.Email`, `CSRFToken`, `ExpiresAt`, không có session token thô.
- `Cache-Control: no-store` chỉ được gắn cho path `/api/v1/auth/`. Module cần chặn cache phản hồi thì tự đặt header trong handler.
- `BindJSON` không giới hạn kích thước body. Handler ghi bọc `http.MaxBytesReader` trước khi bind, như login (16 KiB).

## Migration theo module

File ở `backend/migrations/`, tên `<timestamp>_<module>.sql` theo mẫu `20261109000100_identity.sql`. Thay đổi sau của cùng module thêm hậu tố mô tả: `<timestamp>_<module>_<thay đổi>.sql`. Một migration thuộc một module. Bảng của module không có khóa ngoại sang bảng module khác trừ khi card ghi rõ và chủ module kia đồng ý.

Đặt tên constraint tường minh (ví dụ `customers_email_key`) để adapter map lỗi theo `ConstraintName`, như identity làm với `users_email_key`.

API không tự migrate. Từ `backend/`, sau khi export `GOOSE_DRIVER`, `GOOSE_DBSTRING` và `GOOSE_MIGRATION_DIR=./migrations`:

```sh
goose -env=none create customers sql
```

Viết SQL cho `-- +goose Up` và `-- +goose Down` trước khi `goose -env=none up`. Goose giữ bảng version riêng. Không ghi credential trong file SQL. Không chạy Down trên database đang có dữ liệu. Chi tiết cài Goose v3.29.0 nằm ở README gốc.

## Ví dụ: module customers

Chỉ là tài liệu. Repo không có `internal/modules/customers`, và card nào làm module này mới tạo file. Mọi tên `httpapi`, `apperror`, `identity` trong ví dụ là API thật hiện tại. Ví dụ có năm route: danh sách, chi tiết, tạo, sửa, xóa.

### Bước 1. Service và repository

`backend/internal/modules/customers/customer.go`: không import Gin, pgx hay `net/http`.

```go
package customers

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("customer not found")
var ErrEmailExists = errors.New("customer email already exists")

type Customer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Repository interface {
	// Create trả về Customer có ID do database sinh.
	Create(context.Context, Customer) (Customer, error)
	ByID(context.Context, string) (Customer, error)
	List(context.Context) ([]Customer, error)
	Update(context.Context, Customer) error
	Delete(context.Context, string) error
}
```

`backend/internal/modules/customers/service.go`:

```go
package customers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang-core/backend/internal/shared/apperror"
)

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) Create(ctx context.Context, name, email string) (Customer, error) {
	name, email, err := clean(name, email)
	if err != nil {
		return Customer{}, err
	}
	created, err := s.repo.Create(ctx, Customer{Name: name, Email: email})
	if err != nil {
		return Customer{}, translate("create customer", err)
	}
	return created, nil
}

func (s *Service) Get(ctx context.Context, id string) (Customer, error) {
	customer, err := s.repo.ByID(ctx, id)
	if err != nil {
		return Customer{}, translate("get customer", err)
	}
	return customer, nil
}

func (s *Service) List(ctx context.Context) ([]Customer, error) {
	list, err := s.repo.List(ctx)
	if err != nil {
		return nil, translate("list customers", err)
	}
	return list, nil
}

func (s *Service) Update(ctx context.Context, id, name, email string) (Customer, error) {
	name, email, err := clean(name, email)
	if err != nil {
		return Customer{}, err
	}
	customer := Customer{ID: id, Name: name, Email: email}
	if err := s.repo.Update(ctx, customer); err != nil {
		return Customer{}, translate("update customer", err)
	}
	return customer, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return translate("delete customer", err)
	}
	return nil
}

// clean trim và lowercase đầu vào. Tên chỉ có khoảng trắng bị từ chối.
func clean(name, email string) (string, string, error) {
	name, email = strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(email))
	if name == "" {
		invalid := apperror.New(apperror.Validation, "", nil)
		invalid.Fields = []apperror.FieldError{{Field: "name", Code: "required"}}
		return "", "", invalid
	}
	return name, email, nil
}

// translate đổi sentinel của module thành lỗi ứng dụng. Message công khai là
// chuỗi cố định; cause giữ lại cho errors.Is/As và không đi vào response.
func translate(operation string, err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return apperror.New(apperror.NotFound, "Customer not found", err)
	case errors.Is(err, ErrEmailExists):
		return apperror.New(apperror.Conflict, "Email already exists", err)
	default:
		return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", operation, err))
	}
}
```

Test không cần database: viết `memoryRepo` trong `service_test.go` như `identity/service_test.go`.

### Bước 2. Adapter PostgreSQL

`backend/internal/modules/customers/postgres/repository.go`. Pool được truyền vào; adapter không đọc config. Lỗi pgx đổi sang sentinel ở một chỗ (`mapError`). Một id không phải UUID làm PostgreSQL trả `22P02`; map thành `ErrNotFound` để route trả 404 thay vì 500.

```go
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/customers"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) Create(ctx context.Context, c customers.Customer) (customers.Customer, error) {
	err := r.pool.QueryRow(ctx, `INSERT INTO customers (name,email) VALUES ($1,$2) RETURNING id::text`, c.Name, c.Email).Scan(&c.ID)
	return c, mapError(err)
}

func (r *Repository) ByID(ctx context.Context, id string) (customers.Customer, error) {
	var c customers.Customer
	err := r.pool.QueryRow(ctx, `SELECT id::text,name,email FROM customers WHERE id=$1`, id).Scan(&c.ID, &c.Name, &c.Email)
	return c, mapError(err)
}

func (r *Repository) List(ctx context.Context) ([]customers.Customer, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text,name,email FROM customers ORDER BY created_at, id LIMIT 100`)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	list := []customers.Customer{}
	for rows.Next() {
		var c customers.Customer
		if err := rows.Scan(&c.ID, &c.Name, &c.Email); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (r *Repository) Update(ctx context.Context, c customers.Customer) error {
	tag, err := r.pool.Exec(ctx, `UPDATE customers SET name=$2,email=$3,updated_at=now() WHERE id=$1`, c.ID, c.Name, c.Email)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM customers WHERE id=$1`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return nil
}

func mapError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) {
		switch {
		case pgerr.Code == "23505" && pgerr.ConstraintName == "customers_email_key":
			return customers.ErrEmailExists
		case pgerr.Code == "22P02":
			return customers.ErrNotFound
		}
	}
	return err
}
```

Test với database thật chỉ thêm theo mẫu `identity/postgres/repository_integration_test.go` (xem mục Test).

### Bước 3. Adapter HTTP

`backend/internal/modules/customers/customershttp/handler.go`. Handler nhận middleware dưới dạng `gin.HandlerFunc` nên không import `identityhttp`. `Register` gắn `authRead` cho route đọc và `authWrite...` cho route ghi. `cmd/api` truyền `Auth()` cho đọc, `Auth()` rồi `CSRF()` cho ghi.

```go
package customershttp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/customers"
	"golang-core/backend/internal/platform/httpapi"
)

type Handler struct {
	service   *customers.Service
	authRead  gin.HandlerFunc
	authWrite []gin.HandlerFunc
}

func New(service *customers.Service, authRead gin.HandlerFunc, authWrite ...gin.HandlerFunc) *Handler {
	return &Handler{service: service, authRead: authRead, authWrite: authWrite}
}

func (h *Handler) Register(api *gin.RouterGroup) {
	read := api.Group("/customers", h.authRead)
	read.GET("", h.list)
	read.GET("/:id", h.get)
	write := api.Group("/customers", h.authWrite...)
	write.POST("", h.create)
	write.PUT("/:id", h.update)
	write.DELETE("/:id", h.remove)
}

type customerInput struct {
	Name  string `json:"name" binding:"required,max=200"`
	Email string `json:"email" binding:"required,email,max=254"`
}

func (h *Handler) list(c *gin.Context) {
	list, err := h.service.List(c.Request.Context())
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, gin.H{"customers": list})
}

func (h *Handler) get(c *gin.Context) {
	customer, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, customer)
}

func (h *Handler) create(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
	var input customerInput
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	customer, err := h.service.Create(c.Request.Context(), input.Name, input.Email)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusCreated, customer)
}

func (h *Handler) update(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
	var input customerInput
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	customer, err := h.service.Update(c.Request.Context(), c.Param("id"), input.Name, input.Email)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, customer)
}

func (h *Handler) remove(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusNoContent, nil)
}
```

Sau `httpapi.Fail` luôn `return`. Không tự ghi JSON lỗi và không log lại cùng lỗi: middleware làm việc đó.

Nếu module cần biết ai gọi, dùng `identity.PrincipalFromContext(c.Request.Context())` trong handler rồi truyền `p.User.ID` xuống service như một tham số; service không đọc context của Gin.

### Bước 4. Nối dây trong `cmd/api` và `internal/app`

Đây là thay đổi mà card module thực hiện. `NewRouter` hiện đã có tham số `contents` (xem [Content](content.md)); module mới thêm tham số sau nó, ví dụ `customers`.

`backend/cmd/api/main.go`, ngay sau dòng `contentAPI := contenthttp.New(...)`:

```go
// import thêm:
//   "golang-core/backend/internal/modules/customers"
//   "golang-core/backend/internal/modules/customers/customershttp"
//   customerspg "golang-core/backend/internal/modules/customers/postgres"
customerService := customers.NewService(customerspg.New(pool))
customersAPI := customershttp.New(customerService, auth.Auth(), auth.Auth(), auth.CSRF())
```

và truyền vào router:

```go
Handler: app.NewRouter(logger, pool, cfg.DBHealthTimeout, auth, contentAPI, customersAPI),
```

`backend/internal/app/routes.go`: thêm tham số cuối và gọi `Register` sau `auth.Register(api)`.

```go
func NewRouter(logger *slog.Logger, db Pinger, healthTimeout time.Duration, auth *identityhttp.Handler, contents *contenthttp.Handler, customers *customershttp.Handler) *gin.Engine {
	// ... không đổi ...
	if auth != nil {
		auth.Register(api)
	}
	if customers != nil {
		customers.Register(api)
	}
	return router
}
```

Test hiện có gọi `NewRouter` ở `internal/app/routes_test.go` và `internal/app/contract_test.go` (bốn chỗ, đều truyền `nil` cho `auth` và `contents`). Card thêm `, nil` vào cuối các lời gọi đó; không sửa assertion nào. Guard `!= nil` giữ nguyên cách các test dựng router không cần module.

### Bước 5. Migration

`backend/migrations/20261113000100_customers.sql` (tạo bằng `goose -env=none create customers sql`, timestamp là của thời điểm tạo):

```sql
-- +goose Up
CREATE TABLE customers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    email text NOT NULL CONSTRAINT customers_email_key UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE customers;
```

### Bước 6. Lệnh kiểm tra

Từ `backend/`, không cần database:

```sh
gofmt -l .
go vet ./...
unset IDENTITY_TEST_DATABASE_URL && go test ./...
out_dir=$(mktemp -d)
go build -o "$out_dir/api" ./cmd/api
go build -o "$out_dir/create-user" ./cmd/create-user
go build -o "$out_dir/cleanup-sessions" ./cmd/cleanup-sessions
rm -rf "$out_dir"
```

`gofmt -l .` phải không in gì. Test integration PostgreSQL và smoke chạy riêng trên database local `golang_core_test` theo README gốc, mục Kiểm tra và CI.

### Hợp đồng route của ví dụ

| Method | Path | Xác thực | CSRF + Origin | Body | Thành công | Lỗi |
| --- | --- | --- | --- | --- | --- | --- |
| GET | `/api/v1/customers` | `Auth()` | không | không | 200 `{"data":{"customers":[...]}}` | 401, 500 |
| GET | `/api/v1/customers/:id` | `Auth()` | không | không | 200 `{"data":{"id","name","email"}}` | 401, 404, 500 |
| POST | `/api/v1/customers` | `Auth()` rồi `CSRF()` | có | `{"name","email"}` | 201 customer | 400, 401, 403, 409, 500 |
| PUT | `/api/v1/customers/:id` | `Auth()` rồi `CSRF()` | có | `{"name","email"}` | 200 customer | 400, 401, 403, 404, 409, 500 |
| DELETE | `/api/v1/customers/:id` | `Auth()` rồi `CSRF()` | có | không | 204 không body | 401, 403, 404, 500 |

Lỗi theo envelope trong [Hợp đồng HTTP](http.md). Id không phải UUID trả 404, không phải 500.

## Điểm vào cho module nghiệp vụ tiếp theo

| Việc | File và hàm hiện tại |
| --- | --- |
| Tạo ba package của module | `backend/internal/modules/<tên>/`, `<tên>/postgres/`, `<tên>/<tên>http/` |
| Tạo repository, service, handler | `cmd/api/main.go`, trong `run()`, sau dòng `contentAPI := contenthttp.New(...)` (module đầu tiên là [content](content.md)) |
| Lấy `Auth()` và `CSRF()` để truyền cho handler | biến `auth` (`*identityhttp.Handler`) trong `run()` |
| Nhận handler và đăng ký route | `internal/app/routes.go`, `NewRouter(logger, db, healthTimeout, auth, contents)`: thêm tham số và `Register(api)` cạnh `contents.Register(api)` |
| Cập nhật lời gọi `NewRouter` | `cmd/api/main.go`, `internal/app/routes_test.go`, `internal/app/contract_test.go` |
| Schema | `backend/migrations/<timestamp>_<tên>.sql` |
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
   - Mapping lỗi nghiệp vụ -> apperror kind.

3. Migration
   - <timestamp>_<tên>.sql, Up và Down, constraint đặt tên tường minh. Hoặc "không có".

4. File dùng chung sẽ chạm
   - backend/cmd/api/main.go: tạo repository/service/handler, truyền vào NewRouter
   - backend/internal/app/routes.go: thêm tham số handler, Register, guard nil
   - backend/internal/app/routes_test.go, contract_test.go: chỉ thêm đối số nil, không sửa assertion
   - backend/internal/config (config.Config, config.Load) + backend/.env.example: chỉ khi có biến mới
   - Không chạm: admin/, go.mod, go.sum (trừ khi card ghi rõ), migration đã có, hợp đồng identity

5. Tiêu chí nghiệm thu
   - Mỗi dòng route ở mục 2 có test (HTTP với middleware giả, service với repository giả) chạy không cần database
   - Route ghi từ chối thiếu CSRF/Origin; route đọc trả 401 khi chưa đăng nhập
   - Package gốc không import Gin, pgx, net/http; không import postgres/ hay <tên>http của module khác
   - Không log body, token, cookie, URL database, lỗi driver thô
   - Từ backend/: gofmt -l . rỗng; go vet ./... ; go test ./... (đã unset IDENTITY_TEST_DATABASE_URL); build ./cmd/api, ./cmd/create-user, ./cmd/cleanup-sessions ra thư mục mktemp
   - Login/me/logout, session/CSRF, health/readiness và schema users/sessions không đổi
   - Docs trong docs/ cập nhật nếu hợp đồng chung đổi
```

## Cấu hình mới

Thêm field vào `config.Config` và kiểm tra trong `config.Load`. Biến đã đặt nhưng rỗng là cấu hình sai. Process thoát mã 1 trước khi mở pool hoặc listener. Ghi mặc định vào `backend/.env.example` không kèm credential; file này chỉ để tham khảo.

## Test

`go test ./...` từ `backend/` phải chạy được không cần database. Dùng test double cho config, HTTP và repository. Mẫu: `identity/service_test.go` (`memoryRepo`), `identityhttp/handler_test.go` (`httptest`), `internal/app/contract_test.go`.

Integration PostgreSQL chỉ chạy khi biến môi trường trỏ tới database local riêng (identity đang dùng `IDENTITY_TEST_DATABASE_URL` và database `golang_core_test`). Test tạo schema ngẫu nhiên, chạy Up, rồi drop đúng schema đó. Không reset `public` và không chạy Down. Không tự tạo database.

Lệnh format, vet, build và smoke nằm ở README gốc, mục Kiểm tra và CI.

## Việc không làm trong core này

- Không load `.env` trong process.
- Không migrate lúc startup.
- Không log secret, body, cookie, token, URL database hay lỗi driver thô.
- Không tin `X-Forwarded-For` khi chưa có danh sách proxy được khai báo.
- Không mở CORS cross-origin. Client cùng origin với `APP_ORIGIN`.
- Không thêm ORM, JWT, Redis, container DI hay registry module cho đến khi hợp đồng core đổi có chủ đích.
