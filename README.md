# golang-core

Backend Go + Gin tại `backend/`, module `golang-core/backend`.
Dùng Go theo `backend/go.mod`. API dùng pgx/v5 **v5.12.0** và pgxpool.
`admin/` là shell giao diện Vite + React, đăng nhập vào API này bằng cookie session qua proxy của Vite.

Fork repo làm starter: [docs/starter.md](docs/starter.md). Tài liệu theo chủ đề, gồm trạng thái trước khi xây module: [docs/](docs/README.md). Phân quyền RBAC (mô hình, API, permission-sync, giới hạn): [docs/rbac.md](docs/rbac.md).
File này là sổ tay lệnh của API: database, cấu hình, migration, chạy server và kiểm tra.

## Chạy dev

Từ gốc repo, sau khi có `DATABASE_URL` trong `backend/.env` hoặc `.env` (copy từ `.env.example`):

```sh
make dev
```

`make dev` đọc `backend/.env` rồi `.env`. Process API vẫn không tự mở những file này.

`TAILSCALE_IP` trống: API `http://127.0.0.1:8080`, admin `http://localhost:5173`. `make dev` đặt `APP_ORIGIN=http://localhost:5173`.

`TAILSCALE_IP` là IPv4 Tailscale của máy này, ví dụ `100.64.0.1`: API nghe `http://<ip>:8080`, admin nghe `http://<ip>:5173`, `APP_ORIGIN=http://<ip>:5173`, `APP_ENV=development`, `SESSION_COOKIE_SECURE=false`. Ctrl+C dừng cả hai.

Trình duyệt chỉ mở admin. Vite chuyển mọi request `/api/*` sang API với path giữ nguyên (`http://127.0.0.1:8080`, hoặc `http://<ip>:8080` khi có `TAILSCALE_IP`; `make dev` đặt `API_PROXY_TARGET` tương ứng). Vì vậy:

- `APP_ORIGIN` là origin của admin, đúng scheme, host và port mà trình duyệt mở. `make dev` ghi đè `APP_ORIGIN` trong `backend/.env` và `.env`. Mở admin bằng `http://127.0.0.1:5173` khi `APP_ORIGIN` là `http://localhost:5173` thì login trả 403.
- Mở API trực tiếp ở `:8080` rồi đăng nhập sẽ không được: origin đó khác `APP_ORIGIN`. Chỉ dùng `:8080` cho `curl` health/ready.
- Admin cần port 5173 đúng như trên. Nếu 5173 đang bận khi `TAILSCALE_IP` trống, Vite đổi sang port khác và origin lệch `APP_ORIGIN`; giải phóng port rồi chạy lại.

Chưa có user thì tạo bằng CLI. Lệnh hỏi password ẩn hai lần trong Terminal tương tác, không nhận password qua flag hay pipe (cần `DATABASE_URL` và đã chạy migration, xem các mục dưới):

```sh
cd backend
go run ./cmd/create-user -email you@example.com
```

Sau đó mở admin, chưa đăng nhập sẽ được chuyển tới `/auth/login`. Chi tiết phía admin ở [admin/README.md](admin/README.md).

### Lỗi thường gặp khi chạy local

- **Đúng tài khoản mà vẫn không đăng nhập được:**
  - `SEED_ADMIN_PASSWORD` trong `.env` không được bọc dấu nháy. API không đọc `.env`, còn `make` giữ nguyên dấu nháy, nên `'abc12345'` sẽ thành password có cả hai dấu `'`.
  - Seed không đổi password của user đã có. Muốn đặt lại thì xóa user rồi chạy lại `go run ./cmd/db-seed`.
- **Login trả 429:** login giới hạn 5 lần mỗi email và 20 lần mỗi IP trong 15 phút, tính cả lần thành công. Bộ đếm nằm trong memory nên restart API là reset.
- **`bind: address already in use`:** một API hoặc Vite cũ vẫn giữ port 8080 hoặc 5173. Xem process bằng `lsof -iTCP:8080 -sTCP:LISTEN` (đổi port nếu cần), dừng đúng process của project này rồi chạy lại.
- **Playwright báo `Executable doesn't exist`:** chưa có trình duyệt cho phiên bản Playwright của `admin/`. Chạy `cd admin && npx playwright install chromium` một lần (xem [admin/README.md](admin/README.md#a01-test-gates-and-prerequisites)).

## PostgreSQL local

Dùng PostgreSQL đã cài trên máy. Tự tạo role/database riêng cho project bằng
account quản trị local (thay `postgres` nếu account quản trị của bạn khác):

```sh
createuser -h 127.0.0.1 -U postgres --pwprompt --no-superuser --no-createdb --no-createrole golang_core_app
createdb -h 127.0.0.1 -U postgres --owner=golang_core_app golang_core_dev
```

`--pwprompt` hỏi password cho role mới, không đưa password vào command/history.
Ứng dụng dùng role `golang_core_app`, không dùng account quản trị.

Từ project root, trong shell Bash/Zsh (không bật `set -x`):

```sh
cd backend
export APP_ENV=development
export HTTP_ADDR=127.0.0.1:8080
export LOG_LEVEL=info
printf 'DATABASE_URL (hidden): '
IFS= read -r -s DATABASE_URL
printf '\n'
export DATABASE_URL
```

Nhập URL `postgres://` hoặc `postgresql://` có host và database của bạn;
percent-encode ký tự đặc biệt trong user/password. Chỉ cho localhost, có thể dùng
URL `postgres://golang_core_app@127.0.0.1:5432/golang_core_dev?sslmode=disable`
và nhập password riêng bằng `IFS= read -r -s PGPASSWORD; export PGPASSWORD`.
Ngoài localhost, dùng TLS theo server, thường `sslmode=verify-full` với CA phù hợp.
Ứng dụng không mặc định `sslmode=disable`.

## Cấu hình

Ứng dụng chỉ đọc environment của process, **không tự load `.env`**.
`backend/.env.example` là tham khảo; có thể chạy
`set -a; . ./.env.example; set +a` từ `backend/` rồi export `DATABASE_URL` thật.
File mẫu cố ý để URL trống, không có credential mặc định.

- `APP_ENV`: mặc định `development`; chấp nhận `development`, `test`, `production`.
- `HTTP_ADDR`: mặc định `127.0.0.1:8080`; dạng `host:port`, port 1–65535.
  IPv6 dùng `[::1]:8080`; `:8080` lắng nghe mọi interface.
- `LOG_LEVEL`: mặc định `info`; chấp nhận `debug`, `info`, `warn`, `error`.
- `DATABASE_URL`: bắt buộc, URL PostgreSQL có host; không có mặc định.
- `DB_MAX_CONNS`: mặc định `10`, số nguyên 1–2147483647.
- `DB_MIN_CONNS`: mặc định `0`, không âm và không lớn hơn max.
- `DB_CONNECT_TIMEOUT`: mặc định `5s`, timeout kết nối và toàn bộ startup Ping.
- `DB_HEALTH_TIMEOUT`: mặc định `2s`, timeout mỗi readiness Ping.
- `DB_MAX_CONN_LIFETIME`: mặc định `1h`.
- `DB_MAX_CONN_IDLE_TIME`: mặc định `30m`.
- `TRUSTED_PROXIES`: mặc định rỗng. Danh sách IP/CIDR phân tách dấu phẩy của
  reverse proxy được tin `X-Forwarded-For` (ví dụ `10.0.0.0/8,192.0.2.1`). Rỗng thì
  bỏ qua `X-Forwarded-For`. Giá trị sai làm startup thất bại (fail closed).
- `PUBLIC_RATE_LIMIT`: mặc định `120`. Số request GET/HEAD mỗi phút mỗi IP trên
  `/api/v1/public/contents*` và `/api/v1/public/media/*`; `0` tắt. Vượt ngưỡng: 429
  `RATE_LIMITED` kèm `Retry-After`. In-memory một process.
- `SESSION_CLEANUP_INTERVAL`: mặc định `1h`, `0` tắt, tối thiểu `1m`. Chu kỳ worker
  xóa session hết hạn trong `cmd/api`.

Duration phải dương, theo cú pháp Go như `500ms`, `5s`, `30m`, `1h`.
Các biến `DB_*` ưu tiên hơn pool options tương ứng trong URL.
Biến đã đặt nhưng rỗng là cấu hình không hợp lệ. Cấu hình sai trả exit code 1.
Development/test ghi text, production ghi JSON qua `log/slog` ra stderr.
Access log chỉ chứa method, route mẫu, status, thời gian xử lý; không ghi body,
query, token, cookie hay giá trị panic. Không log URL/password hay lỗi driver thô.

## Goose CLI và SQL migrations

Pin Goose **v3.29.0**, công cụ CLI riêng, không phải dependency runtime của API.
Từ `backend/`, cài vào `bin/` (đã gitignore):

```sh
mkdir -p bin
GOBIN="$PWD/bin" go install github.com/pressly/goose/v3/cmd/goose@v3.29.0
export PATH="$PWD/bin:$PATH"
goose -version
export GOOSE_DRIVER=postgres
export GOOSE_DBSTRING="$DATABASE_URL"
export GOOSE_MIGRATION_DIR=./migrations
```

Không truyền connection string trong đối số CLI. Dùng `-env=none` để Goose
không tự đọc `.env`; tránh `goose env` hoặc chia sẻ output chứa secrets.
API không chạy migration lúc startup.

```sh
# Chỉ tạo khi có thay đổi schema thật; viết SQL Up/Down trước khi chạy:
goose -env=none create meaningful_schema_change sql
goose -env=none up
goose -env=none status
```

SQL đặt trong `backend/migrations/`. Migration `20261109000100_identity.sql`
tạo users/sessions. Migration `20261117100100_rbac.sql` tạo bốn bảng RBAC
`roles`, `permissions`, `user_roles`, `role_permissions` (chỉ schema, không seed
dữ liệu). Migration `20261118000100_taxonomy.sql` tạo bốn bảng `categories`, `tags`,
`content_categories`, `content_tags` cho module Taxonomy (mục Taxonomy bên dưới,
chi tiết ở [docs/taxonomy.md](docs/taxonomy.md)). Migration
`20261119000100_content_lifecycle.sql` đưa `contents` lên vòng đời bốn trạng thái
`draft`, `scheduled`, `published`, `archived` với hai cột `scheduled_at`,
`published_at` và CHECK nhất quán `contents_lifecycle_check`; luật chuyển trạng thái
nằm ở gói `internal/modules/content` và repository PostgreSQL (mỗi transition là một
`UPDATE` có điều kiện). Sáu route chuyển trạng thái của Admin API (`POST /api/v1/contents/:id/publish`,
`/schedule`, `/cancel-schedule`, `/unpublish`, `/archive`, `/restore`, quyền `content.publish`,
chi tiết ở [docs/content.md](docs/content.md)) dùng các phép đó; worker trong `cmd/api` tự đăng bản ghi `scheduled` đến hạn (chu kỳ 30 giây, lô 50 dòng, độ trễ dự kiến cỡ một chu kỳ và không có cam kết cứng, không có biến môi trường, nhiều instance an toàn nhờ `FOR UPDATE SKIP LOCKED`, dừng trong giới hạn 10 giây chung của shutdown; xem [docs/content.md](docs/content.md)). POST chỉ tạo
`draft`, PATCH không đổi `status`, `scheduled_at`, `published_at` (gửi `status` khác trạng thái hiện
tại trả 400), và mọi response Content có đúng chín field. **Down của migration này làm mất
thông tin vòng đời** (lịch hẹn, trạng thái lưu trữ, `published_at`). Mọi migration trong `backend/migrations/` áp
theo thứ tự tên file. Goose quản lý bảng version riêng. Không chạy Down trên database dev
hoặc database có dữ liệu; API không tự chạy migration.

Down chỉ chạy trong test integration, và chỉ trong schema ngẫu nhiên do chính test
tạo bên trong `golang_core_test` đã được cấp phép; test drop schema đó khi xong và
không tạo hay drop database. Các package làm việc này: Content
(`internal/modules/content/postgres`: Down của `20261114000100_content.sql`,
`20261117000100_content_soft_delete.sql` và `20261119000100_content_lifecycle.sql`), RBAC (`internal/modules/rbac/postgres`:
`20261117100100_rbac.sql`) và Taxonomy (`internal/modules/taxonomy/postgres`:
`20261118000100_taxonomy.sql`), mỗi test rồi Up lại. Test identity, test E2E ở
`internal/app` và smoke chỉ chạy Up.

## Checklist deploy

Thứ tự bắt buộc, từ `backend/` với cùng `DATABASE_URL` và env ở mọi bước. Chạy
`goose up` và `permission-sync` trên production cần được phê duyệt trước.
Quy trình trên VPS evn.alvenix.vn: [docs/deploy.md](docs/deploy.md).

1. **Môi trường production:** `APP_ENV=production`, `APP_ORIGIN` là origin HTTPS
   trình duyệt thấy, `SESSION_COOKIE_SECURE=true` (production từ chối cấu hình khác),
   `DATABASE_URL`, cấu hình media (`MEDIA_*`, xem [backend/MEDIA.md](backend/MEDIA.md)).
   Sau reverse proxy: `TRUSTED_PROXIES` (IP/CIDR của proxy). Tùy chọn:
   `PUBLIC_RATE_LIMIT` (mặc định 120/phút/IP, `0` tắt), `SESSION_CLEANUP_INTERVAL`
   (mặc định `1h`, `0` tắt). Mẫu đầy đủ: `backend/.env.example`.
2. **Migration:** `goose -env=none up` (xem mục Goose; API không tự migrate).
3. **Permission:** `go run ./cmd/permission-sync` (lần đầu thêm `-grant-developer you@example.com`
   cho user đã tạo bằng `create-user`; các lần sau bỏ flag). Idempotent.
4. **Khởi động API:** `go build -o api ./cmd/api && ./api`. Worker đăng lịch, worker ảnh
   và worker dọn session chạy trong process này.
5. **Kiểm tra:** `GET /api/v1/health` (liveness) và `GET /api/v1/ready` (database).
6. **Định kỳ:** `go run ./cmd/recover-media -limit 100` (dọn object đến hạn, đối soát
   media). Cron mẫu, mỗi giờ: `15 * * * * cd /srv/golang-core/backend && ./recover-media -limit 100`.
   Chỉ khi tắt worker session: `0 * * * * cd /srv/golang-core/backend && ./cleanup-sessions`.
   Build các binary bằng `go build -o <tên> ./cmd/<tên>`; `backend/cmd/` có bảy lệnh:
   `api`, `cleanup-sessions`, `create-user`, `db-seed`, `permission-sync`, `recover-media`.

Rollback: không chạy migration Down trên dữ liệu thật. Khi cần quay lại, triển khai lại
binary API cũ; P2 không thêm migration nên schema không đổi. Rate
limit public và login nằm trong memory một process: không chia sẻ giữa instance và reset
khi restart.

## Chạy API, health và shutdown

Media retention P09.7: sau `goose -env=none up`, chạy
`go run ./cmd/permission-sync` trước khi khởi động API; API không tự migrate hoặc
đăng ký permission. Media không còn Content sống tham chiếu có thể xóa mềm; `POST
/api/v1/media/:id/restore` khôi phục trong 30 ngày nếu bytes còn, luôn trở về
`private`. Chạy định kỳ `go run ./cmd/recover-media -limit 100` để dọn object
đến hạn và đối soát; xem [backend/MEDIA.md](backend/MEDIA.md) về giới hạn upload,
storage Local/S3, audit và xử lý lỗi.

Sau khi export environment và chạy migration nếu có, từ `backend/`:

```sh
go run ./cmd/api
```

Startup Ping phải thành công trước khi HTTP listener được mở. Thất bại thì
cleanup pool và trả code 1. Terminal khác:

```sh
curl -i http://127.0.0.1:8080/api/v1/health
curl -i http://127.0.0.1:8080/api/v1/ready
```

Liveness luôn HTTP 200 `{"status":"ok"}`, không gọi database.
Readiness Ping với request context và `DB_HEALTH_TIMEOUT`: HTTP 200
`{"status":"ready"}` hoặc HTTP 503 `{"status":"not ready"}`; không trả chi tiết lỗi.
Readiness chỉ xác nhận kết nối, không kiểm tra schema/migration.

SIGINT/SIGTERM dừng nhận kết nối mới và ngừng lượt worker mới, chờ request và lô worker đang chạy trong cùng một giới hạn tối đa 10 giây, sau đó đóng pool.
Shutdown thành công trả code 0; lỗi startup/server/shutdown trả code 1.
Để thử signal trực tiếp, build và chạy binary thay vì gửi signal cho `go run`:

```sh
out_dir=$(mktemp -d)
go build -o "$out_dir/api" ./cmd/api
"$out_dir/api" &
api_pid=$!
# Chờ log HTTP server started trước khi chạy:
curl -f http://127.0.0.1:8080/api/v1/health
kill -TERM "$api_pid"
wait "$api_pid"
rm -rf "$out_dir"
```

## Kiểm tra

Từ `backend/`:

```sh
go fmt ./...
go vet ./...
go test ./...
out_dir=$(mktemp -d)
go build -o "$out_dir/api" ./cmd/api
go build -o "$out_dir/create-user" ./cmd/create-user
go build -o "$out_dir/cleanup-sessions" ./cmd/cleanup-sessions
go build -o "$out_dir/permission-sync" ./cmd/permission-sync
go build -o "$out_dir/db-seed" ./cmd/db-seed
rm -rf "$out_dir"
```

Tests config/readiness dùng test double, không cần database.
Integration với database thật chỉ chạy trên database local riêng của project.

Tài liệu chính thức: [pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5@v5.12.0),
[pgxpool](https://pkg.go.dev/github.com/jackc/pgx/v5@v5.12.0/pgxpool),
[Goose CLI](https://github.com/pressly/goose/tree/v3.29.0),
[Goose environment](https://pressly.github.io/goose/documentation/environment-variables/).

## API response và application errors

Handler nghiệp vụ dùng `httpapi.Success(c, status, data)` để trả
`{"data": ...}`. Status 204 không có body. Health/readiness giữ nguyên JSON/status
ở trên, kể cả readiness 503; cả hai vẫn nhận header `X-Request-ID`.

Mọi request được server sinh ID bằng `crypto/rand`; bỏ qua `X-Request-ID` từ
client. ID xuất hiện trong response header, access/error log và có thể lấy tại
service bằng `requestid.FromContext(ctx)` từ `internal/shared/requestid`.
Success body không thêm ID; error body luôn có `request_id`:

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Request validation failed",
    "details": [{"field": "email", "code": "required"}]
  },
  "request_id": "server-generated-id"
}
```

`details` chỉ có khi có lỗi field và chỉ gồm `field`/`code`, không có rejected value.

| Application kind / tình huống | HTTP | Error code | Message mặc định |
| --- | --- | --- | --- |
| validation, malformed JSON, sai kiểu JSON | 400 | VALIDATION_ERROR | Request validation failed; JSON không hợp lệ dùng Invalid JSON request |
| unauthorized | 401 | UNAUTHORIZED | Unauthorized |
| forbidden | 403 | FORBIDDEN | Forbidden |
| not_found / route không tồn tại | 404 | NOT_FOUND | Resource not found |
| method không hỗ trợ trên route tồn tại | 405 | METHOD_NOT_ALLOWED | Method not allowed |
| conflict | 409 | CONFLICT | Resource conflict |
| rate_limited | 429 | RATE_LIMITED | Too many requests; có Retry-After. Login ghi đè thành Too many login attempts |
| internal, lỗi không nhận diện, panic | 500 | INTERNAL_ERROR | Internal server error |

Readiness 503 là ngoại lệ tương thích, không dùng error envelope này.

`internal/shared/apperror` độc lập Gin/HTTP. Tạo lỗi bằng
`apperror.New(kind, publicMessage, cause)`; chỉ truyền message an toàn cho client.
Message rỗng dùng mặc định. Internal/unknown luôn bỏ qua message riêng, trả thông
báo chung. `Cause` được giữ cho `Unwrap`, `errors.Is` và `errors.As`, kể cả khi
service bọc tiếp bằng `fmt.Errorf("operation: %w", err)`; không được đưa cause vào
response hoặc log nguyên văn. Lỗi theo field dùng `Fields: []apperror.FieldError`.

Ví dụ handler (minh họa cách gọi, không đăng ký thêm route trong production):

```go
var input struct {
    Email string `json:"email" binding:"required,email"`
}
if err := httpapi.BindJSON(c, &input); err != nil {
    httpapi.Fail(c, err)
    return
}
// Truyền c.Request.Context() vào service; service không cần import Gin.
httpapi.Success(c, http.StatusOK, input)
// Với thao tác không trả nội dung: httpapi.Success(c, http.StatusNoContent, nil)
```

Khi service trả lỗi, gọi `httpapi.Fail(c, err)` rồi `return`. Middleware xử lý
mapping, ghi một error event và một access event, không log cause/panic value,
request body, token, cookie, SQL hoặc credential. Không tự log cùng lỗi ở handler.
Riêng error event của lỗi 500 không phải panic có thêm tối đa ba field chẩn đoán:
`cause_type` (tên Go type của cause trong cùng chuỗi, vắng khi không có cause),
`sqlstate` và `constraint` (chỉ khi chuỗi lỗi có `*pgconn.PgError`). `sqlstate`
chỉ được ghi khi khớp `^[0-9A-Z]{5}$`, `constraint` khi khớp
`^[a-z_][a-z0-9_]{0,62}$`; giá trị không khớp bị bỏ. Message, detail, hint, where,
tên bảng/cột, SQL và `Error()` của cause không bao giờ được đọc hay log. Lỗi 4xx
và panic không có ba field này.
`Fail` dừng chuỗi handler; không cần gọi `c.Error` hoặc ghi JSON thêm lần nữa.

`BindJSON` yêu cầu đúng một JSON value không null, xử lý syntax/type errors và
validator hiện có của Gin; không thay đổi global validator. Validation dùng
`binding` tags; field path theo `json` tags (ví dụ `address.city_name`). Với slice/map,
path bỏ index/key để không lộ dữ liệu do client cung cấp. Field code là validator
tag như `required`, `email`, `min`; sai kiểu JSON dùng `type`. Không trả raw decoder/
validator errors, value hoặc validation parameters.

Recovery và error responder không ghi thêm JSON nếu response đã bắt đầu ghi,
flush hoặc hijack. Trong trường hợp này status/body đã gửi được giữ nguyên và
lỗi được ghi log với request ID. Với streaming/hijack, handler chịu trách nhiệm
đóng tài nguyên/connection của mình.

## Identity: opaque session cookie

Module `internal/modules/identity/`: service/repository độc lập Gin, PostgreSQL
implementation trong `postgres/`, HTTP adapter và middleware trong `identityhttp/`.
Composition root tạo service/repository/handler từ pool hiện có. Chỉ có login,
me, logout; không có public registration. Quyền do module RBAC quyết định (mục RBAC bên dưới, [docs/rbac.md](docs/rbac.md)). Admin (`admin/`) gọi các route này
qua proxy Vite, xem mục Chạy dev.

Cấu hình bổ sung:

- `APP_ORIGIN`: origin trình duyệt nhìn thấy, mặc định `http://127.0.0.1:8080`.
  Không có trailing slash/path/query/credential. Với proxy, đặt origin ngoài proxy,
  không phải địa chỉ backend nội bộ. Production phải dùng HTTPS.
- `SESSION_TTL`: thời hạn tuyệt đối, mặc định `24h`; số giây nguyên từ `1s` đến `720h`.
  Không sliding expiration.
- `SESSION_COOKIE_SECURE`: mặc định true trong production, false ở môi trường khác.
  Production từ chối false. Khi export `.env.example` rồi chuyển production,
  phải đổi biến này thành true và cấu hình `APP_ORIGIN` HTTPS.

Cookie tên `golang_core_session`, HttpOnly, Path=/, không Domain, SameSite=Lax;
Secure theo config. MaxAge là số giây còn lại (làm tròn lên), Expires khớp expiry
server. Logout thu hồi session trên server và expire cookie cùng thuộc tính.
Login thành công sinh token mới và thu hồi token cũ trong cùng transaction.
Session token và CSRF token đều sinh từ 32 byte crypto/rand; PostgreSQL chỉ giữ
SHA-256 hash của session token. Synchronizer CSRF token được giữ server-side
cùng session để `/me` trả lại được; không dùng CSRF token như credential độc lập.

Email được trim/lowercase; chỉ nhận địa chỉ email ASCII tối đa 254 byte. Database
enforce lowercase, không whitespace và unique email. User mới active, không có
role. Password không normalize/truncate: tối thiểu 15 Unicode
characters, tối đa 128 UTF-8 byte. Argon2id dùng 19 MiB, t=2, p=1, salt ngẫu nhiên
16 byte, key 32 byte; PHC string lưu version và tham số cho verify/nâng cấp sau.
Login thành công với hash tham số cũ thì tự rehash sang tham số hiện hành (ghi có điều kiện
trên hash cũ, lỗi chỉ log warn). Email không tồn tại, password sai và inactive đều trả cùng
401; nhánh không tồn tại chạy dummy hash verify để giảm chênh lệch timing.
Mỗi service giới hạn tối đa 4 lượt Argon2 đồng thời, chờ theo request context.
Không cam kết toàn bộ request có thời gian cố định. Lỗi database là 500, không
bị đổi thành 401. Mọi response auth có `Cache-Control: no-store`.

### Migration và CLI

Từ `backend/`, export cấu hình theo hướng dẫn phía trên. Chỉ dùng database local
riêng `golang_core_dev` đã xác minh, không dùng database chung hay production:

```sh
export APP_ORIGIN=http://127.0.0.1:8080
export SESSION_TTL=24h
export SESSION_COOKIE_SECURE=false
export GOOSE_DRIVER=postgres
export GOOSE_DBSTRING="$DATABASE_URL"
export GOOSE_MIGRATION_DIR=./migrations
./bin/goose -env=none status
./bin/goose -env=none up
./bin/goose -env=none status
go run ./cmd/db-seed
```

`goose up` chỉ đổi schema, tương đương `php artisan migrate`. `go run ./cmd/db-seed` đổ dữ liệu, tương đương `php artisan db:seed`, và không ghi vào bảng version của Goose. `DatabaseSeeder` kiểm tra password, chạy `RoleSeeder` (chỉ role `developer` toàn quyền không cần permission) rồi `UserSeeder` (user `admin@alvenix.vn`). Chỉ tài khoản do chính lượt đó tạo mới nhận role `developer`; tài khoản đã tồn tại không đổi password, trạng thái hay role, và `RoleSeeder` chạy riêng không gán role cho ai. Role cùng tên nhưng sai contract (`developer` không phải system hoặc có permission) làm lệnh thất bại và rollback, không bị sửa. `UserSeeder` đọc password từ biến môi trường `SEED_ADMIN_PASSWORD` (bắt buộc, không có mặc định, không nằm trong source). Giá trị phải đạt policy của Identity (15 đến 128 byte, cùng hash Argon2id với `create-user`); thiếu hoặc không đạt thì lệnh thất bại trước khi ghi database. Nhập bằng prompt ẩn như `DATABASE_URL`, ví dụ `IFS= read -r -s SEED_ADMIN_PASSWORD; export SEED_ADMIN_PASSWORD`. `db-seed` chỉ chạy khi `APP_ENV` được đặt rõ là `development` hoặc `test` (thiếu hay giá trị khác bị từ chối, không dùng mặc định) và host trong `DATABASE_URL` là loopback hoặc unix socket. Chạy lại không đổi password, role hay dữ liệu của tài khoản đã tồn tại. Chạy một class: `go run ./cmd/db-seed -class UserSeeder` hoặc `-class RoleSeeder`.

### Khởi tạo lại database local từ đầu

`make fresh` (từ gốc repo), tương đương `php artisan migrate:fresh --seed`:

1. `go run ./cmd/db-seed -wipe`: xóa rồi tạo lại schema `public`, mất toàn bộ dữ liệu và bảng version của Goose. Cờ này dùng chung hàng rào với `db-seed`: chỉ chạy với `APP_ENV=development` hoặc `test`, host loopback và đúng tên database dev/test.
2. `goose -env=none up`: chạy mọi migration.
3. `go run ./cmd/db-seed`: tạo role `developer` và `admin@alvenix.vn`.
4. `go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts`: đăng ký permission.

Cần `DATABASE_URL` và `SEED_ADMIN_PASSWORD` trong `backend/.env` hoặc `.env`, và `goose` trong `PATH`. Lệnh hỏi xác nhận; `make fresh FORCE=1` bỏ qua câu hỏi. File media trong thư mục lưu trữ local không bị xóa. Khởi động lại API sau khi chạy.

User khác vẫn tạo bằng CLI. Lệnh hỏi password ẩn hai lần trong Terminal tương tác:

```sh
go run ./cmd/create-user -email you@example.com
```

`create-user` yêu cầu Terminal tương tác, hỏi password ẩn hai lần; không hỗ trợ
password flag/stdin redirect, không có credential mặc định và không mở HTTP.
Trùng email báo lỗi rõ ràng. Không log password/hash. Không chạy migration Down
trên database dev hoặc database có dữ liệu (ngoại lệ test cô lập ở mục Goose).
Lệnh dọn session hết hạn thủ công:

```sh
go run ./cmd/cleanup-sessions
go run ./cmd/api
```

CLI dùng config/database lifecycle như API và đóng pool trước khi exit.
`cmd/api` đã có worker dọn session định kỳ (`SESSION_CLEANUP_INTERVAL`, mặc định 1 giờ). CLI này dành cho chạy tay hoặc cron khi tắt worker; xóa là idempotent nên chạy chồng nhau an toàn. Cron mẫu: `0 * * * * cd /srv/golang-core/backend && ./cleanup-sessions`. Session hết hạn luôn bị từ chối dù chưa cleanup.

### Luồng trình duyệt và CSRF

Frontend và API cùng origin qua proxy; không bật CORS cross-origin.
`APP_ORIGIN` là allowlist duy nhất, không lấy từ Host/X-Forwarded-*.
Login và mọi mutation đã xác thực phải có Origin đúng; chỉ khi Origin hoàn toàn
vắng mới dùng Referer cùng origin, thiếu cả hai thì 403. Không chấp nhận Origin
`null`, origin khác, hoặc giả mạo bằng forwarded headers.

1. POST `/api/v1/auth/login` với JSON email/password, browser gửi Origin tự động.
   Response `{"data":{"user":{"id":"...","email":"..."},"csrf_token":"..."}}`;
   session token chỉ qua Set-Cookie, JavaScript không đọc được cookie HttpOnly.
2. Sau reload, GET `/api/v1/auth/me` lấy cùng user/CSRF token. Thiếu session,
   hết hạn hay user inactive trả 401; client chuyển về trạng thái chưa đăng nhập.
3. Giữ CSRF token trong memory và gửi `X-CSRF-Token` khi mutation. POST
   `/api/v1/auth/logout` gửi token này và Origin, thành công 204 không body.
   Xóa user/CSRF khỏi state frontend sau logout.

Ví dụ frontend (không log request/response hoặc lưu token vào localStorage):

```js
const response = await fetch('/api/v1/auth/login', {
  method: 'POST', credentials: 'same-origin',
  headers: {'Content-Type': 'application/json'},
  body: JSON.stringify({email, password}),
});
if (!response.ok) throw new Error('Login failed');
const {data} = await response.json();
let csrfToken = data.csrf_token;
// Hoặc lấy lại bằng fetch('/api/v1/auth/me', {credentials: 'same-origin'}).
const logout = await fetch('/api/v1/auth/logout', {
  method: 'POST', credentials: 'same-origin',
  headers: {'X-CSRF-Token': csrfToken},
});
if (logout.ok) csrfToken = null;
```

Handler module sau dùng `auth.Auth()` trước `auth.CSRF()` trên mutation routes.
Principal lấy bằng `identity.PrincipalFromContext(ctx)` trong handler/service;
không chứa raw session token. CSRF middleware bỏ qua GET/HEAD/OPTIONS, vì vậy
không đặt thao tác thay đổi dữ liệu trên các method này.

Để thử từ Terminal mà không đưa password/token vào shell history, dùng Python
stdlib với `getpass`, cookie jar và Origin cấu hình (API đang chạy ở Terminal khác):

```sh
python3 - <<'PY'
import getpass, http.cookiejar, json, urllib.request
origin = 'http://127.0.0.1:8080'
with open('/dev/tty', 'r+') as tty:
    print('Email: ', end='', file=tty, flush=True)
    email = tty.readline().strip()
    password = getpass.getpass('Password: ', stream=tty)
jar = http.cookiejar.CookieJar()
client = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
body = json.dumps({'email': email, 'password': password}).encode()
request = urllib.request.Request(origin + '/api/v1/auth/login', data=body,
    headers={'Content-Type': 'application/json', 'Origin': origin})
with client.open(request) as response:
    data = json.load(response)['data']
    print('login:', response.status)
password = body = None
with client.open(origin + '/api/v1/auth/me') as response:
    data = json.load(response)['data']
    print('me:', response.status)
request = urllib.request.Request(origin + '/api/v1/auth/logout', data=b'',
    headers={'Origin': origin, 'X-CSRF-Token': data['csrf_token']}, method='POST')
with client.open(request) as response:
    print('logout:', response.status)
PY
```

Rate limit login cố định mỗi 15 phút: 20 lần/IP và 5 lần/normalized email,
bao gồm lần thành công. Email key được hash trong memory. Tối đa 10.000 entry;
entry hết hạn được dọn khi có request (sweep tối đa mỗi 30 giây, không goroutine
nền). Khi đầy bộ nhớ thì từ chối key mới. Vượt giới hạn trả 429 `RATE_LIMITED`
với Retry-After, không thay đổi response theo sự tồn tại account. Chỉ bảo vệ
single-instance, reset khi restart; nhiều instance cần cơ chế chia sẻ sau.
IP là `ClientIP()`: mặc định lấy từ kết nối trực tiếp, không tin X-Forwarded-For.
Sau reverse proxy đặt `TRUSTED_PROXIES`, nếu không mọi client chung quota IP của proxy.

### Tests identity

`go test ./...` chạy unit/HTTP tests không cần database; PostgreSQL integration
chỉ chạy khi export `IDENTITY_TEST_DATABASE_URL` tới database local riêng tên
`golang_core_test` (không trỏ tới dev). Dùng prompt ẩn như DATABASE_URL; test URL
không đưa vào command argument. Role test cần quyền CREATE schema trong database
này. Test tạo schema ngẫu nhiên, chạy Up, rồi drop đúng schema test của nó;
không reset public schema. Migration Down chỉ chạy trong test của Content, RBAC và Taxonomy,
và chỉ trong schema ngẫu nhiên đó (mục Goose CLI). Không tự tạo database test.

```sh
go test -v ./internal/modules/identity/postgres -run TestPostgresIntegration
go test -count=1 -v ./internal/modules/rbac/postgres -run Integration
go test -count=1 -v ./internal/modules/taxonomy/postgres -run Integration
# E2E nghiệm thu Taxonomy và vòng đời Content qua HTTP (router thật, PostgreSQL thật, chỉ chạy Up):
go test -race -count=1 -v ./internal/app -run Integration
go test -race -count=10 -v ./internal/app -run TestIntegrationTaxonomyConcurrentReparent
out_dir=$(mktemp -d)
go build -o "$out_dir/api" ./cmd/api
go build -o "$out_dir/create-user" ./cmd/create-user
go build -o "$out_dir/cleanup-sessions" ./cmd/cleanup-sessions
go build -o "$out_dir/permission-sync" ./cmd/permission-sync
go build -o "$out_dir/db-seed" ./cmd/db-seed
rm -rf "$out_dir"
```

Dependency cho identity: `golang.org/x/crypto v0.48.0` (Argon2id, đã có trong graph),
`golang.org/x/term v0.40.0` (prompt ẩn). Không thêm ORM/JWT/Redis.
Nguồn chính thức: [OWASP password storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html),
[OWASP CSRF](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html),
[Argon2id API](https://pkg.go.dev/golang.org/x/crypto/argon2),
[Go cookie](https://pkg.go.dev/net/http#Cookie),
[terminal password](https://pkg.go.dev/golang.org/x/term#ReadPassword).

## Đăng ký permission (`cmd/permission-sync`)

Migration RBAC chỉ tạo schema. Permission catalog (danh sách ở [docs/rbac.md](docs/rbac.md)) nằm trong code
(`internal/modules/rbac/permissions.go`, mỗi module khai báo permission của mình); CLI này ghi chúng vào
database. Role built-in duy nhất là `developer`, giữ mọi permission theo tên role. Chạy có chủ đích sau khi
đã chạy migration. API không tự chạy và không có HTTP endpoint tương ứng. Kiểm tra quyền xem
mục "RBAC authorization" bên dưới. Từ `backend/`, với `DATABASE_URL` như các CLI khác:

```sh
# Đăng ký permission còn thiếu; không đổi role hay phép gán nào:
go run ./cmd/permission-sync
# Lần deploy đầu: sau create-user, cấp developer cho đúng một user active:
go run ./cmd/permission-sync -grant-developer you@example.com
# Tạo lại khối catalog của admin:
go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts
```

- Chỉ thêm permission còn thiếu, không bao giờ xóa; permission ngoài catalog (orphan) được in ra. Không
  sửa mapping của role nào.
- `-grant-developer <email>` đảm bảo system role `developer` tồn tại rồi gán cho user đó trong một
  transaction. Email được trim và lowercase giống `create-user`. User không tồn tại, inactive, hoặc đã có role
  không phải system tên `developer`: báo lỗi, trả mã 1 và không commit gì. Không tạo user, không in
  password, session hay secret.
- Đây là cách production có tài khoản đặc quyền đầu tiên: `db-seed` chỉ chạy với `APP_ENV`
  development/test trên loopback.

## RBAC authorization (`HasPermission`, `RequirePermission`)

**Route dùng đầu tiên là Content**: `contenthttp.New(service, auth.Auth(), auth.CSRF(), authz)`
nhận `authz = rbac.NewAuthorizationService(rbacpg.New(pool))` từ `cmd/api/main.go` và gắn
`RequirePermission` cho cả mười bốn route `/api/v1/contents` (năm route CRUD, sáu route chuyển trạng thái và ba route thùng rác: `undelete` và `deleted` dùng `content.restore`, `purge` dùng `content.purge`), xem mục "Content authorization" bên dưới.
Management API (tám route role/permission/user-role) dùng cùng `authz`, xem mục "RBAC management API".

- `rbac.NewAuthorizationService(checker).HasPermission(ctx, userID, perm)` (không import
  Gin). `*postgres.Repository` là checker: một query `EXISTS` qua `user_roles`,
  `role_permissions`, `permissions`, đọc bảng thật ở mỗi lần gọi. Quyền hiệu lực là hợp của
  mọi role của user; thay đổi gán role/quyền có hiệu lực ở lần gọi kế tiếp, không cache.
- Không có quyền mặc định và không có đặc cách theo tên role: role tên `admin` (mọi kiểu
  hoa thường) không có mapping thì bị từ chối; chỉ `developer` được mọi quyền trong catalog. Không join `users.active`,
  việc đó đã thuộc Identity `Auth()`.
- `rbachttp.RequirePermission(svc, perm)` là middleware Gin, lấy user id chỉ từ
  `identity.PrincipalFromContext`, không đọc body/query/param/header.
- Thứ tự middleware trên route thay đổi dữ liệu:
  `auth.Auth()` → `auth.CSRF()` → `rbachttp.RequirePermission(...)` → handler.
  GET/HEAD/OPTIONS bỏ qua CSRF nhưng vẫn qua `Auth()` và `RequirePermission`.

Bốn quyết định (D1-D4):

- **D1**: permission ngoài catalog trong code, hoặc `userID` rỗng, trả `(false, nil)` mà không
  gọi database. `userID` sai định dạng uuid là lỗi database (SQLSTATE `22P02`), trả về có
  bọc cause và thành 500 ở middleware.
- **D2**: `RequirePermission` với permission ngoài catalog `panic` ngay lúc dựng route, nên
  server không khởi động được với tên sai.
- **D3**: không có principal trong context trả 401 `UNAUTHORIZED`, handler không chạy.
  Có principal nhưng thiếu quyền trả 403 `FORBIDDEN`.
- **D4**: lỗi từ service/database là fail closed: 500 `INTERNAL_ERROR` qua `httpapi.Fail`,
  không bao giờ 403 hay 200. Response không có chi tiết lỗi; log chỉ có `cause_type`,
  `sqlstate`, `constraint` như mô tả ở mục API response.

### Content authorization

Mỗi route Content đòi đúng một permission, gắn bằng `rbachttp.RequirePermission` lúc
`Register` (permission ngoài catalog `panic` khi dựng route, D2):

| Route | Permission |
| --- | --- |
| GET `/api/v1/contents` | `content.list` |
| GET `/api/v1/contents/:id` | `content.read` |
| POST `/api/v1/contents` | `content.create` |
| PATCH `/api/v1/contents/:id` | `content.update` |
| DELETE `/api/v1/contents/:id` | `content.delete` |
| POST `/api/v1/contents/:id/undelete`, GET `/api/v1/contents/deleted` | `content.restore` |
| DELETE `/api/v1/contents/:id/purge` | `content.purge` |
| POST `/api/v1/contents/:id/publish`, `/schedule`, `/cancel-schedule`, `/unpublish`, `/archive`, `/restore` | `content.publish` |

Thứ tự middleware: đọc `noStore` → `Auth()` → `RequirePermission` → handler; ghi
`noStore` → `Auth()` → `CSRF()` → `RequirePermission` → handler. Vì vậy CSRF/Origin sai trả
403 trước khi hỏi quyền, và quyền được kiểm tra trước khi handler validate `id`: user không có
quyền nhận 403 kể cả với id sai dạng hoặc id không tồn tại (không phải 400/404). Không có session
trả 401, có session nhưng thiếu quyền trả 403 `FORBIDDEN`, lỗi service/database trả 500.
Mọi response đều `Cache-Control: no-store`.

Quyền là hợp của mọi role của user; code Content không kiểm tra tên role. Role `developer` có cả
năm quyền Content, role tùy chỉnh có đúng permission được gán qua API.

**Sau khi deploy**: user chưa có role nào nhận 403 trên mọi route Content, kể cả user đã tồn tại
trước đây. Không có gì tự cấp quyền. Operator chạy có chủ đích, sau
migration:

```sh
cd backend
go run ./cmd/permission-sync -grant-developer <email>
```

Lệnh đăng ký permission và cấp `developer` cho đúng user đó (mục "Đăng ký permission"). Sau đó
developer tạo role tùy chỉnh và gán cho user khác qua management API (mục "RBAC management API").

**`permission-sync` là bước bắt buộc sau mỗi lần deploy làm đổi catalog**, theo đúng thứ
tự `goose up` rồi `go run ./cmd/permission-sync`. Catalog đầy đủ ở [docs/rbac.md](docs/rbac.md).
API không tự đăng ký permission. Chưa chạy bước này thì `PUT /roles/:id/permissions` với permission
mới trả 500. Role tùy chỉnh muốn dùng permission mới phải được gán qua API; lệnh không sửa mapping. Chạy
lệnh trên production cần được phê duyệt trước.

Test: unit và HTTP test chạy trong `go test ./...` không cần database. Test PostgreSQL
(`internal/modules/rbac/postgres`, tên `TestIntegrationHasPermission*` và
`TestIntegrationPermissionChangesApplyToNextCall`) tự skip khi thiếu
`IDENTITY_TEST_DATABASE_URL`, cùng điều kiện như các test RBAC ở trên.

### RBAC management API

Quản lý role và gán role cho user qua tám route dưới `/api/v1`, chỉ Go backend (không có giao diện,
không migration mới, không phân trang). Code ở `internal/modules/rbac/management` (rule, không import
Gin), `rbac/postgres/management.go` (pgx, lệnh `InManagementTx` khác `InTx` của service đăng ký permission) và
`rbac/rbachttp/management.go` (`NewManagementHandler(service, auth.Auth(), auth.CSRF(), authz)`),
nối trong `cmd/api/main.go` qua tham số `registrars` của `app.NewRouter`.

| Route | Permission | Thành công |
| --- | --- | --- |
| GET `/permissions` | `roles.read` | 200 |
| GET `/roles` | `roles.read` | 200 |
| POST `/roles` | `roles.manage` | 201 |
| PATCH `/roles/:id` | `roles.manage` | 200 |
| DELETE `/roles/:id` | `roles.manage` | 204, không body |
| PUT `/roles/:id/permissions` | `roles.manage` | 200 |
| GET `/users/:id/roles` | `users.roles.read` | 200 |
| PUT `/users/:id/roles` | `users.roles.manage` | 200 |

Không có GET `/roles/:id`, GET `/roles/:id/permissions` hay route liệt kê/tạo user. Response qua
envelope `{"data": ...}`, lỗi qua envelope lỗi ở trên, mọi response `Cache-Control: no-store`.
Thứ tự middleware giống Content: đọc `Auth()` → `RequirePermission`; ghi `Auth()` → `CSRF()` →
`RequirePermission`. Actor chỉ lấy từ `identity.PrincipalFromContext`.

Role object luôn có đúng bảy field: `id`, `name`, `description` (chuỗi, NULL thành `""`), `is_system`,
`permissions` (`string[]` sắp xếp theo byte, `[]` khi rỗng, không bao giờ `null`), `created_at`,
`updated_at` (UTC). `GET /roles` sắp xếp `name` rồi `id` theo collation `C`, một query gom permission
cho mọi role. `GET /permissions` trả đủ permission của catalog, mỗi item `name` và `description`,
sắp xếp `name` tăng dần, không đọc database. `GET /users/:id/roles` và `PUT /users/:id/roles` trả cùng
một dạng: mảng role object sắp xếp `name`, `id`; user không có role thì `[]`.

**Body.** POST/PATCH `/roles` chỉ đọc `name` và `description`; `id`, `is_system`, `permissions`,
`created_at`, `updated_at` và key lạ bị bỏ qua, không gây lỗi. `name` được trim, tối đa 100 ký tự
(rune) sau trim; POST bắt buộc có `name`, PATCH cần ít nhất một trong `name`/`description`. `null`
cho field chuỗi là `required`, kiểu khác chuỗi là `type`, rỗng sau trim là `min`, quá dài là `max`,
ký tự NUL là `format`. Body tối đa 1 MiB. `PUT /roles/:id/permissions` đọc `permissions` và
`PUT /users/:id/roles` đọc `roles`: thiếu field hoặc `null` là `required`, không phải mảng hoặc
phần tử không phải chuỗi là `type`; mảng rỗng hợp lệ. Permission phải duy nhất (`unique`), nằm trong
catalog (`oneof`). Bốn quyền quản trị chỉ developer cấp được; người khác nhận 403 (phạm vi cấp
quyền). Role id phải đúng định dạng UUID (`uuid`), duy nhất không phân
biệt hoa thường (`unique`) và tồn tại (`exists`). Field lỗi luôn là `permissions` hoặc `roles`; response
không lặp lại giá trị client gửi.

**Thứ tự kiểm tra.** `RequirePermission` (401/403) → `:id` sai UUID (400, field `id`, code `uuid`,
trước khi đọc body) → đọc body và validate không cần database (400) → trong một transaction: không
tìm thấy (404) → quy tắc 403 → lỗi phụ thuộc dữ liệu (400 `exists`) hoặc 409. Vì vậy user thiếu
quyền luôn nhận 403 kể cả với id sai, và 400 từ body đứng trước 403/404 theo dữ liệu.

**System role bất biến.** `developer` (`is_system`): PATCH (kể cả chỉ đổi
`description`), DELETE và PUT permissions trả 403 `FORBIDDEN`, dữ liệu không đổi. Management không bao
giờ sửa mapping của system role; không tạo hay đổi tên role thành `developer` (không phân biệt hoa
thường, sau trim): 409.

**Role tùy chỉnh.** Tên trùng (không phân biệt hoa thường, sau trim; unique index `roles_name_lower_key`)
hoặc là `developer` trả 409 `CONFLICT`. PATCH/DELETE/PUT permissions lấy `SELECT … FROM roles
WHERE id = $1 FOR UPDATE` trước; PATCH chỉ đổi `updated_at` khi giá trị được áp dụng. DELETE role còn
user được gán trả 409, kiểm tra ngay trong transaction xóa; `role_permissions` của role bị xóa
cascade. PUT permissions thay thế atomic (thêm thiếu, bỏ thừa trong một transaction) và trả role object
đầy đủ; actor đang được gán chính role đó nhận 403, nên không tự nâng quyền. Người không phải developer chỉ
cấp hoặc gỡ permission mình đang giữ và không bao giờ cấp bốn quyền quản trị
([docs/rbac.md](docs/rbac.md#phạm-vi-cấp-quyền)). Permission trong catalog
mà database chưa có dòng (chưa chạy permission-sync) làm transaction thất bại với 500, management không tạo
permission.

**Gán role cho user.** `PUT /users/:id/roles` thay toàn bộ role trong một transaction, khóa theo thứ tự
cố định (`managementpg.Lock`): (1) `pg_advisory_xact_lock` với key cố định, tuần tự hóa mọi management writer
và không cần dòng seed nào; (2) hàng user actor và user đích `FOR UPDATE` theo thứ tự UUID, rồi kiểm lại
session và quyền của actor (user đích không có thì 404); (3) các role được yêu cầu khóa `FOR UPDATE` theo UUID
(thiếu thì 400 `exists`, đồng thời chặn DELETE role đó chạy song song). Sau đó thay `user_roles` (xóa phần
thừa, thêm phần thiếu). Không còn quy tắc "admin cuối cùng" hay quy tắc riêng khi gán `admin`: chỉ `developer`
cấp được quyền quản lý và tài khoản developer không đổi được qua API, nên hệ thống không tự khóa mình. Người không
phải developer chỉ gán hoặc gỡ role nằm trong phạm vi permission của mình, và không quản lý được user giữ permission
mà họ không có. Không có
mutex hay trạng thái trong Go: chỉ khóa PostgreSQL, nên chạy đúng khi hai request song song hoặc nhiều instance.
`:id` trùng actor trả 403 trước khi truy cập database, kể cả khi danh sách không đổi gì; thay vào đó nhờ
người khác thực hiện. Khi cả 403 và `exists` cùng áp dụng thì 403 đứng trước.

**409 `CONFLICT`:** tên role trùng hoặc là `developer`, xóa role còn user. **403 `FORBIDDEN`:** thiếu
quyền, system role, tự đổi role, role actor đang giữ, vượt phạm vi cấp quyền. **404:** role/user
không tồn tại (id hợp lệ).

Test: unit và HTTP test (`internal/modules/rbac/management`, `internal/app/management_*_test.go`) chạy
trong `go test ./...` không cần database. Test PostgreSQL `TestIntegrationManagement*` ở
`internal/modules/rbac/postgres/management_integration_test.go` (gồm test đồng thời gán so với
xóa cùng một role tùy chỉnh) tự skip khi thiếu
`IDENTITY_TEST_DATABASE_URL`:

```sh
go test -count=1 -race -v ./internal/modules/rbac/postgres -run TestIntegrationManagement
```

## Content lifecycle

Content có bốn trạng thái `draft`, `scheduled`, `published`, `archived` (bảng chuyển, code lỗi và thứ tự kiểm tra ở [docs/content.md](docs/content.md)).

- Sáu route `POST /api/v1/contents/:id/{publish,schedule,cancel-schedule,unpublish,archive,restore}` đòi `content.publish`. POST chỉ tạo `draft`, PATCH không đổi `status` (gửi `status` khác trạng thái hiện tại trả 400 `oneof`), và content object luôn có đúng chín field. Chuyển từ trạng thái nguồn không hợp lệ trả 409, content đã xóa mềm trả 404.
- **Migration:** `20261119000100_content_lifecycle.sql` là migration duy nhất của vòng đời (không có migration nào khác trong P08). Down làm mất lịch hẹn, trạng thái lưu trữ và `published_at`; không chạy Down trên database dev hoặc có dữ liệu.
- **Worker trong process API:** `go run ./cmd/api` tự chạy worker đăng `scheduled` đến hạn, không có binary, route hay biến môi trường riêng. Chu kỳ 30 giây, lô tối đa 50 dòng, `FOR UPDATE SKIP LOCKED` nên nhiều instance API an toàn, và shutdown chờ worker trong cùng giới hạn 10 giây với HTTP. Độ trễ đăng là kỳ vọng cỡ một chu kỳ khi worker và database hoạt động bình thường, không phải cam kết tối đa.
- **Public API:** `GET /api/v1/public/contents` và `/api/v1/public/contents/:slug` không cần session, chỉ trả `published` chưa xóa mềm, năm field, `Cache-Control: no-store`, có rate limit theo IP `PUBLIC_RATE_LIMIT` (mục Public Content Read API bên dưới).
- **Thứ tự deploy bắt buộc: `goose up` rồi `go run ./cmd/permission-sync`** (từ `backend/`; lần đầu thêm `-grant-developer <email>`). Catalog ở [docs/rbac.md](docs/rbac.md); chưa chạy permission-sync thì `content.publish` chưa có trong database và không role tùy chỉnh nào nhận được quyền này. API không tự chạy migration hay permission-sync. **Chạy `goose up` và permission-sync trên production cần được phê duyệt trước.**
- **Test và smoke** (cần `IDENTITY_TEST_DATABASE_URL` tới `golang_core_test` local, mục Tests identity):

```sh
go test -race -count=1 -v ./internal/app -run TestIntegrationContentLifecycle
go test -race -count=10 -v ./internal/app -run TestIntegrationContentLifecycleCancelScheduleRacesWorker
python3 scripts/smoke.py
```

## Public Content Read API

Hai route đọc không cần session hay CSRF, tách khỏi Admin API: `GET /api/v1/public/contents` (phân trang `page`/`per_page`, thứ tự cố định `published_at DESC, id DESC`) và `GET /api/v1/public/contents/:slug`. Chỉ trả content `published` chưa xóa mềm, mỗi item đúng năm field `id`, `title`, `slug`, `body`, `published_at`. Hiển thị chỉ theo `status`, không theo `scheduled_at`: content `scheduled` chỉ xuất hiện sau khi worker đăng. Slug của content không công khai, sai dạng hoặc không tồn tại đều trả cùng một 404. Mọi response (kể cả 400/404/405) có `Cache-Control: no-store`; không thêm migration. Chi tiết ở [docs/content.md](docs/content.md).

## Taxonomy

Module `internal/modules/taxonomy` quản lý category (cây cha-con), tag và liên kết giữa chúng
với content: mười sáu route dưới `/api/v1` (`/categories` và `/categories/tree`, `/tags`,
`/contents/:id/categories` và `/contents/:id/tags`), bốn bảng ở migration
`20261118000100_taxonomy.sql`, và bộ lọc `category_id`/`tag_id` của `GET /contents`. Mỗi route đòi một
permission (`categories.list|read|create|update|delete|reorder`, `tags.list|read|create|update|delete`, và `content.read|update` cho liên kết).
Route, body, code lỗi, thứ tự kiểm tra, chiến lược đồng thời và ngoại lệ kiến trúc X1 nằm ở
[docs/taxonomy.md](docs/taxonomy.md).

**Sau khi deploy bản có Taxonomy, thứ tự bắt buộc là `goose up` rồi `go run ./cmd/permission-sync`**
(từ `backend/`, như mục Đăng ký permission). Lệnh tạo bốn permission mới; chưa chạy thì không role tùy chỉnh nào
nhận được chúng (`developer` vẫn dùng được route category và tag theo tên role). Muốn user khác dùng
được, gán permission cho role tùy chỉnh qua API. API không tự chạy cả hai bước. Chạy chúng trên production cần được phê
duyệt trước; test và smoke chỉ chạy trong schema ngẫu nhiên của `golang_core_test`.

Test: `go test ./...` chạy unit và HTTP test của Taxonomy không cần database. Test PostgreSQL ở
`internal/modules/taxonomy/postgres` và E2E nghiệm thu ở `internal/app`
(`TestIntegrationTaxonomyAcceptance`, `TestIntegrationTaxonomyConcurrentReparent`) tự skip khi thiếu
`IDENTITY_TEST_DATABASE_URL`; lệnh chạy ở mục Tests identity phía trên. E2E đăng nhập thật qua
`/api/v1/auth/login`, chỉ chạy Up của mọi migration trong `backend/migrations/` và drop đúng schema của nó.

## CI và smoke test PostgreSQL

Workflow `.github/workflows/backend.yml` chạy khi push, pull request và chạy tay.
Go lấy đúng version từ `backend/go.mod`; job dùng PostgreSQL 18 tạm riêng với
database `golang_core_test`, không cần secrets hoặc database bên ngoài.
Workflow kiểm tra format (không sửa file), `go vet`, `go test -race -count=1 -v ./...`
với integration test được bật, rồi build sáu binary (`api`, `create-user`, `cleanup-sessions`,
`permission-sync`, `db-seed`, `recover-media`) và chạy smoke test (`smoke.py` chưa chạy `recover-media`).
Cấu hình dựa trên [setup-go](https://github.com/actions/setup-go) và
[PostgreSQL service containers](https://docs.github.com/en/actions/tutorials/use-containerized-services/create-postgresql-service-containers).

Chạy smoke test local từ `backend/`, sau khi đã cài Go, Python 3, `psql`, Goose
v3.29.0 và export `IDENTITY_TEST_DATABASE_URL` bằng prompt ẩn như trên:

```sh
export PATH="$PWD/bin:$PATH"
python3 scripts/smoke.py
```

Script chỉ chấp nhận database `golang_core_test` trên `localhost`, `127.0.0.1`
hoặc `::1`; URL chỉ cho phép query `sslmode` và `connect_timeout`. Có thể dùng
`PGPASSWORD` để truyền password riêng. Role test cần quyền CREATE schema.
Không dùng URL dev/production hoặc database test chung có dữ liệu quan trọng.

Mỗi lượt chạy tạo schema ngẫu nhiên, dùng Goose thật để chạy Up hai lần nhằm
kiểm tra migration tracking (lần đầu áp đủ mọi migration trong `backend/migrations/`, lần hai không áp thêm gì), rồi build binary vào thư mục tạm. Script tạo password
ngẫu nhiên trong memory và nhập qua pseudo-terminal vào CLI `create-user`;
không đưa password vào command argument, history hoặc log.
Sau đó khởi động API trên port loopback tạm và kiểm tra:

- Health/readiness, chưa đăng nhập trả 401, login và `/me` qua cookie jar.
- Logout thiếu CSRF trả 403 và giữ session; logout hợp lệ trả 204 và thu hồi session.
- Session hết hạn bị từ chối; CLI cleanup xóa session hết hạn và giữ session còn hạn.
- Hành trình RBAC: GET `/api/v1/roles` khi chưa đăng nhập trả 401. Sau khi chạy binary
  `permission-sync -grant-developer` cho user smoke, GET `/api/v1/roles` của user đó trả 200 với
  `data` là mảng chỉ chứa role `developer`.
- Hành trình Taxonomy với session admin đó: GET `/api/v1/permissions` trả đúng tên các permission của catalog (23); POST một
  category, một tag và một content; PUT liên kết category và tag; rồi
  GET `/api/v1/contents?category_id=...&tag_id=...` trả đúng content đó.
- Hành trình vòng đời Content với cùng session admin: POST một content (`draft`, chín field), publish với CSRF và Origin, `GET /api/v1/public/contents/<slug>` không cookie trả 200 với đúng năm field, unpublish, rồi cùng request trả 404.
- SIGTERM shutdown thành công với exit code 0.

Script tự dừng API và drop đúng schema của lượt chạy trong bước cleanup, kể cả
khi kiểm tra thất bại; smoke không chạy migration Down và không reset public schema.
Nếu process bị SIGKILL hoặc máy tắt đột ngột, cleanup không thể chạy; kiểm tra
schema có prefix `core_smoke_` trong database test trước khi dọn thủ công.
Thông báo lỗi không in raw driver/HTTP/process output để tránh lộ credential/token.

### A02.3 Admin acceptance

Admin permission authority comes from live `/api/v1/auth/me`, held only in memory.
Run feature gates from the root: `cd admin && npm run format:check`, `cd admin && npm run lint`,
`cd admin && npm run typecheck`, `cd admin && npm run test:unit`, `cd admin && npm run build`.
Final QA runs `cd admin && npm run test:smoke` (isolated API fixtures) and separately
`cd admin && npm run test:integration` (real Chromium + same-origin Admin/Go/PostgreSQL,
no API mocks). Neither fixture success nor database skips prove real integration.

See [Admin acceptance prerequisites and cleanup](admin/README.md#a023-live-permission-authority)
and [kiểm thử](docs/testing.md). Real integration needs an
operator-provisioned `golang_core_test`, numeric loopback URL in `IDENTITY_TEST_DATABASE_URL`,
explicit matching `ADMIN_INTEGRATION_DB_USER`, schema CREATE privilege, existing Node/Chromium,
Python/Go/psql/Goose/lsof, and unused API/web ports (defaults 4181/4180). It sanitizes configuration,
checks actual database identity/address, uses a run-owned schema/custom role/account and stops
owned processes before verified schema cleanup. Missing/unsafe prerequisites are Blocked nonzero.
Run only one heavy suite per host; serialize Backend configured database regressions, fixture
and real browser runs. CI provisions a disposable PostgreSQL service and tools, then runs those
steps in order. Record exit statuses, pass/fail/skip counts, per-C1-C8 evidence and cleanup outcome;
never record database credentials, session cookies or CSRF tokens.
