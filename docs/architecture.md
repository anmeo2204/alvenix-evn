# Kiến trúc

Repo có hai cây: `backend/` là API, `admin/` là shell UI gọi API qua proxy của Vite, cùng origin với trình duyệt. Trạng thái đó nằm ở [Trạng thái chuẩn](baseline.md). Phần dưới mô tả API.

API là một process. `backend/cmd/api` đọc cấu hình, mở pool, lắp identity, content, taxonomy và rbac rồi mới lắng nghe HTTP. Worker đăng nội dung theo lịch chạy trong cùng process (mục Worker nền). Startup Ping thất bại thì đóng pool và thoát mã 1; listener không mở. SIGINT/SIGTERM ngừng nhận kết nối mới và ngừng lượt worker mới, chờ request và lô worker đang chạy trong một giới hạn chung 10 giây, rồi đóng pool. Shutdown sạch trả mã 0; HTTP hoặc worker không dừng đúng hạn trả mã 1.

Ứng dụng chỉ đọc biến môi trường của process. Không tự load `.env` và không chạy migration lúc khởi động.

## Cây package

Cây dưới đây là các thư mục thật dưới `backend/` (không tính `bin/`, thư mục gitignore chứa Goose). Mỗi gói Go trong `internal/` hoặc `cmd/` có đúng vai trò ghi bên phải.

```text
admin/                        shell Vite + React, đăng nhập vào API này qua proxy /api
backend/
  cmd/
    api/                      composition root: config, pool, nối module, HTTP server, shutdown
    create-user/              CLI tạo user qua terminal tương tác
    cleanup-sessions/         CLI xóa session hết hạn, chạy tay
    rbac-bootstrap/           CLI đồng bộ permission catalog và system roles, tùy chọn cấp admin; chạy tay, API không gọi
    db-seed/                  CLI đổ dữ liệu local (UserSeeder, RoleSeeder); không chạy trong goose up
  internal/
    app/                      NewRouter: middleware chung, health/ready, gọi Register của từng module
    config/                   Load: đọc và kiểm tra biến môi trường
    modules/
      content/                gói gốc của module content: Service, PublicService, Repository, kiểu Content, ScheduledPublisher (worker đăng theo lịch, publisher.go). Không import Gin/pgx/identity
        contenthttp/          adapter HTTP: mười một route /contents (kể cả sáu route chuyển trạng thái) nhận Auth() và CSRF() dưới dạng gin.HandlerFunc, và hai route đọc công khai /public/contents không qua Auth/CSRF/quyền
        postgres/             adapter PostgreSQL: Repository cho bảng contents (kể cả sáu phép chuyển trạng thái, PublishDue cho worker và hai truy vấn public)
      taxonomy/               gói gốc của module: kiểu Category/Tag, Repository, sentinel, CategoryService, TagService, ContentLinkService. Không import Gin/pgx/net/http, không import module content
        postgres/             adapter PostgreSQL: Repository cho bốn bảng taxonomy (cây category, liên kết với content), một advisory lock cho reparent và các khóa dòng
        taxonomyhttp/         adapter HTTP: mười lăm route (/categories, /categories/tree, /tags, /contents/:id/categories, /contents/:id/tags), nhận Auth() và CSRF() dưới dạng gin.HandlerFunc
      identity/               gói gốc của module: Service, Repository, Principal, mật khẩu. Không import Gin/pgx
        administrationhttp/  adapter HTTP: administration DTO and user lifecycle routes
        managementpg/        shared PostgreSQL management writer lock/live-authority protocol, reused by RBAC persistence
        identityhttp/         adapter HTTP: route auth, cookie, Auth(), CSRF(), rate limit
        postgres/             adapter PostgreSQL: Repository nhận pgxpool.Pool
      rbac/                   catalog 23 permission, ma trận system role, service bootstrap, AuthorizationService (HasPermission). Không import Gin/pgx
        management/           quy tắc quản lý role và phép gán role (last-admin, leo thang quyền). Không import Gin/pgx
        postgres/             adapter PostgreSQL: bootstrap, kiểm tra quyền và transaction quản lý (khóa hàng)
        rbachttp/             adapter HTTP: RequirePermission và tám route quản lý, nhận Auth() và CSRF() dưới dạng gin.HandlerFunc
    platform/
      database/               Open: tạo pgxpool và Ping khi khởi động
      httpapi/                BindJSON, Success, Fail, Middleware (request ID, log, recovery), MethodNotAllowed
    shared/
      apperror/               *apperror.Error, Kind, FieldError. Không biết HTTP
      requestid/              đặt/lấy request ID trong context
  migrations/                 SQL Goose, tên <timestamp>_<module>.sql
  scripts/smoke.py            smoke test, không phải ứng dụng
```

Có bốn module: `identity`, `content` (chi tiết ở [Content](content.md)), `taxonomy` (category, tag và liên kết với content, chi tiết ở [Taxonomy](taxonomy.md)) và `rbac` (schema, bootstrap, kiểm tra quyền và API quản lý role, chi tiết ở [RBAC](rbac.md)). Module mới thêm `internal/modules/<tên>/` theo cùng hình dạng; cách làm ở [Mở rộng core](extending.md).

### `internal/platform/` và `internal/shared/`

| | `internal/platform/` | `internal/shared/` |
| --- | --- | --- |
| Vai trò | Hạ tầng kỹ thuật dùng chung: pool PostgreSQL, hợp đồng HTTP (envelope, binding, log, recovery) | Kiểu nhỏ mà mọi tầng cùng dùng: lỗi ứng dụng, request ID |
| Được biết | Gin, pgx, `internal/config`, `internal/shared` | Chỉ thư viện chuẩn |
| Không được import | `internal/modules/*`, `internal/app` | Gin, pgx, `platform`, `modules`, `app` |
| Ai import | `cmd/*`, `internal/app`, adapter HTTP của module | Mọi package trong `internal/` |
| Chứa quy tắc nghiệp vụ | Không | Không |

Quy tắc nghiệp vụ nằm trong gói gốc của module. Chưa có nhu cầu dùng chung thì đừng đưa vào `platform` hay `shared`.

## Luồng một request

1. `httpapi.Middleware` sinh request ID bằng `crypto/rand` và bỏ qua `X-Request-ID` từ client. ID đi vào header response, access log và `requestid.FromContext`.
2. `identityhttp.Handler.NoStore` gắn `Cache-Control: no-store` cho path `/api/v1/auth/`. Middleware toàn cục `publicNoStore` của `internal/app` gắn cùng header cho `/api/v1/public/contents` và path con; nó phải là middleware toàn cục vì Gin chỉ chạy middleware toàn cục cho response 405. Route Content tự gắn `no-store` ở group của chúng; route của module khác không tự có header này.
3. Route nghiệp vụ bind JSON, gọi service với `c.Request.Context()`, rồi `httpapi.Success` hoặc `httpapi.Fail`.
4. Middleware map lỗi sang envelope, ghi một error event và một access event. Access log chỉ có method, route mẫu, status và thời gian xử lý.

Gin luôn ở `ReleaseMode`. Log development/test là text, production là JSON, cả hai ra stderr. Không log body, query, token, cookie, password, URL database, panic value hay lỗi driver thô.

`SetTrustedProxies(nil)`: IP lấy từ kết nối trực tiếp, không tin `X-Forwarded-For`.

## Ranh giới module

Module nghiệp vụ (`internal/modules/<tên>`) có ba lớp:

| Lớp | Package | Import được |
| --- | --- | --- |
| Service, kiểu dữ liệu, interface repository, lỗi sentinel | `<tên>` (gói gốc) | thư viện chuẩn, `internal/shared/*`, thư viện thuần không phụ thuộc Gin, pgx hay `net/http` khi nghiệp vụ cần (ví dụ identity dùng `golang.org/x/crypto/argon2`) |
| SQL | `<tên>/postgres` | gói gốc của chính module, pgx, `internal/shared/*` |
| HTTP | `<tên>/<tên>http` | gói gốc của chính module, Gin, `internal/platform/httpapi`, `internal/shared/*` |

Giữa các module: chỉ import gói gốc của module khác (hợp đồng: kiểu, interface, sentinel, hàm như `identity.PrincipalFromContext`). Không import `postgres/` hay `<tên>http/` của module khác. Có một ngoại lệ về bảng đã được duyệt (X1): hai bảng liên kết của Taxonomy có khóa ngoại sang `contents`, Taxonomy ghi chúng và đọc `contents`, còn Content chỉ đọc chúng bằng `EXISTS` ở bộ lọc danh sách; xem [Taxonomy](taxonomy.md). Phụ thuộc đi vào qua tham số constructor; riêng middleware xác thực truyền vào adapter HTTP dưới dạng `gin.HandlerFunc`. Chi tiết và ví dụ ở [Mở rộng core](extending.md).

`apperror` cũng không import Gin. Handler dịch lỗi bằng `httpapi.Fail`; service trả `*apperror.Error` với message an toàn cho client. `Cause` giữ cho `Unwrap`, `errors.Is` và `errors.As`, kể cả khi service bọc bằng `fmt.Errorf("operation: %w", err)`. Cause không đi vào response hay log nguyên văn. Lỗi `internal` luôn trả thông báo chung, bỏ qua message riêng.

Health và readiness đăng ký trong `internal/app`, không thuộc module identity. Readiness chỉ Ping pool trong `DB_HEALTH_TIMEOUT`. HTTP 200 `{"status":"ready"}` hoặc 503 `{"status":"not ready"}`. Không kiểm tra schema hay migration, và không dùng error envelope.

## Worker nền

`content.ScheduledPublisher` (`internal/modules/content/publisher.go`) là goroutine duy nhất ngoài HTTP. `cmd/api` khởi động nó sau khi pool sẵn sàng và dừng nó trước khi đóng pool. Mỗi 30 giây (hằng `DefaultPublishInterval`, không cấu hình được; lượt đầu chạy ngay) nó gọi `PublishDue` theo từng lô tối đa 50 dòng, mỗi lô một transaction, để chuyển `scheduled` đến hạn sang `published`. Lô chọn dòng bằng `FOR UPDATE SKIP LOCKED`, nên nhiều instance API cùng chạy mà mỗi bản ghi chỉ được đăng một lần. Worker chỉ ghi bảng `contents`, không gọi dịch vụ ngoài. Độ trễ đăng là kỳ vọng cỡ một chu kỳ, không phải cam kết tối đa. Chi tiết, log và shutdown ở [Content](content.md), mục "Worker đăng theo lịch".

## Composition

`cmd/api` là chỗ duy nhất nối concrete type:

- `config.Load`
- `database.Open`
- `identity.NewService(identitypg.New(pool), sessionTTL)`
- `identityhttp.New(service, appOrigin, cookieSecure)`
- `content.NewService(contentpg.New(pool))`
- `rbac.NewAuthorizationService(rbacpg.New(pool))`
- `contenthttp.New(service, auth.Auth(), auth.CSRF(), authz)`
- `contenthttp.NewPublic(content.NewPublicService(contentRepo))`: hai route đọc công khai, không nhận `auth`, `csrf` hay `authz`
- `content.NewScheduledPublisher(contentRepo, content.DefaultPublishInterval, logger)`, rồi `Start()` sau khi pool sẵn sàng và `Shutdown(ctx)` trong giới hạn shutdown chung
- `rbachttp.NewManagementHandler(management.NewService(rbacRepo), auth.Auth(), auth.CSRF(), authz)`
- `taxonomyhttp.NewCategoryHandler(taxonomy.NewCategoryService(taxonomypg.New(pool)), auth.Auth(), auth.CSRF(), authz)`, tương tự `NewTagHandler` và `NewContentLinkHandler`
- `app.NewRouter(logger, pool, healthTimeout, auth, contentAPI, rbacAPI, categoryAPI, tagAPI, contentLinkAPI, publicContentAPI)`

`NewRouter` nhận handler HTTP của từng module làm tham số (`auth *identityhttp.Handler`, `contents *contenthttp.Handler` và các `registrars ...Registrar`, trong đó có handler quản lý RBAC, ba handler Taxonomy và handler công khai của Content) và gọi `Register(api)` trên group `/api/v1`. Handler `nil` thì bỏ qua, đó là cách test của `internal/app` dựng router không cần identity. Không có registry hay container DI: thêm module nghĩa là thêm một dòng nối trong `cmd/api/main.go` và một tham số trong `NewRouter`.

Timeout HTTP của server: `ReadHeaderTimeout` 5s, `ReadTimeout` 15s, `WriteTimeout` 15s, `IdleTimeout` 60s.

Pool: các biến `DB_*` ghi đè option tương ứng trên URL. Chi tiết biến và giá trị mặc định nằm ở README gốc, mục Cấu hình.
