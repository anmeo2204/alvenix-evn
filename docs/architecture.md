# Kiến trúc

Repo có hai cây: `backend/` là API, `admin/` là shell UI gọi API qua proxy của Vite, cùng origin với trình duyệt. Trạng thái đó nằm ở [Trạng thái chuẩn](baseline.md). Phần dưới mô tả API.

API là một process. `backend/cmd/api` đọc cấu hình, mở pool, lắp identity, content, taxonomy, rbac và media rồi mới lắng nghe HTTP. Worker đăng nội dung theo lịch và image worker của media chạy trong cùng process (mục Worker nền). Startup Ping thất bại thì đóng pool và thoát mã 1; listener không mở. SIGINT/SIGTERM ngừng nhận kết nối mới và ngừng lượt worker mới, chờ request và lô worker đang chạy trong một giới hạn chung 10 giây, rồi đóng pool. Shutdown sạch trả mã 0; HTTP hoặc worker không dừng đúng hạn trả mã 1.

Ứng dụng chỉ đọc biến môi trường của process. Không tự load `.env` và không chạy migration lúc khởi động.

## Cây package

Cây dưới đây là các thư mục thật dưới `backend/` (không tính `bin/`, thư mục gitignore chứa Goose). Mỗi gói Go trong `internal/` hoặc `cmd/` có đúng vai trò ghi bên phải.

```text
admin/                        shell Vite + React, đăng nhập vào API này qua proxy /api
backend/
  cmd/
    api/                      composition root: config, pool, nối module, HTTP server, shutdown
    create-user/              CLI tạo user qua terminal tương tác
    cleanup-sessions/         CLI xóa session hết hạn (chạy tay hoặc cron; API đã có worker)
    permission-sync/          CLI đăng ký permission catalog, tùy chọn sinh permissions.ts và cấp developer; chạy tay, API không gọi
    db-seed/                  CLI đổ dữ liệu local (UserSeeder, RoleSeeder); không chạy trong goose up
    recover-media/            CLI đối soát và dọn rác media (intent quá hạn, purge thùng rác, variant mồ côi, audit); chạy tay hoặc cron
  internal/
    app/                      NewRouter: middleware chung, health/ready, gọi Register của từng module
    config/                   Load: đọc và kiểm tra biến môi trường
    modules/
      content/                gói gốc của module content: Service, PublicService, Repository, kiểu Content, ScheduledPublisher (worker đăng theo lịch, publisher.go). Không import Gin/pgx/identity
        contenthttp/          adapter HTTP: mười bốn route /contents (kể cả sáu route chuyển trạng thái và ba route thùng rác) nhận Auth() và CSRF() dưới dạng gin.HandlerFunc, và hai route đọc công khai /public/contents không qua Auth/CSRF/quyền
        postgres/             adapter PostgreSQL: Repository cho bảng contents (kể cả sáu phép chuyển trạng thái, PublishDue cho worker và hai truy vấn public)
      taxonomy/               gói gốc của module: kiểu Category/Tag, Repository, sentinel, CategoryService, TagService, ContentLinkService. Không import Gin/pgx/net/http, không import module content
        postgres/             adapter PostgreSQL: Repository cho bốn bảng taxonomy (cây category, liên kết với content), một advisory lock cho reparent và các khóa dòng
        taxonomyhttp/         adapter HTTP: mười sáu route (/categories, /categories/tree, /tags, /contents/:id/categories, /contents/:id/tags), nhận Auth() và CSRF() dưới dạng gin.HandlerFunc
      identity/               gói gốc của module: Service, Repository, Principal, mật khẩu. Không import Gin/pgx
        administrationhttp/  adapter HTTP: administration DTO and user lifecycle routes
        managementpg/        shared PostgreSQL management writer lock/live-authority protocol, reused by RBAC persistence
        identityhttp/         adapter HTTP: route auth, cookie, Auth(), CSRF(), rate limit
        postgres/             adapter PostgreSQL: Repository nhận pgxpool.Pool
      rbac/                   catalog permission (gom từ các module), role built-in `developer`, service đăng ký permission, AuthorizationService (HasPermission). Không import Gin/pgx
        management/           quy tắc quản lý role và phép gán role (leo thang quyền). Không import Gin/pgx
        postgres/             adapter PostgreSQL: đăng ký permission, kiểm tra quyền và transaction quản lý (advisory lock và khóa hàng user)
        rbachttp/             adapter HTTP: RequirePermission và tám route quản lý, nhận Auth() và CSRF() dưới dạng gin.HandlerFunc
      media/                  thư viện media: upload, folder, publish, biến thể ảnh; hợp đồng ở backend/docs/media-*.md. Không import Gin ở gói gốc
        mediahttp/            adapter HTTP /media
        postgres/             adapter PostgreSQL
        local/                lưu local disk
        s3store/              lưu S3 (tùy cấu hình)
    platform/
      database/               Open: tạo pgxpool và Ping khi khởi động
      httpapi/                BindJSON, Success, Fail, Middleware (request ID, log, recovery), MethodNotAllowed
    shared/
      apperror/               *apperror.Error, Kind, FieldError. Không biết HTTP
      requestid/              đặt/lấy request ID trong context
  migrations/                 SQL Goose, tên <timestamp>_<module>.sql
  scripts/smoke.py            smoke test, không phải ứng dụng
```

Có năm module: `identity`, `content` ([Content](content.md)), `taxonomy` ([Taxonomy](taxonomy.md)), `rbac` ([RBAC](rbac.md)) và `media` ([Media library](../backend/docs/media-library.md)). Module mới thêm `internal/modules/<tên>/` theo cùng hình dạng; cách làm ở [Mở rộng core](extending.md).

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

`app.Options.TrustedProxies` (từ env `TRUSTED_PROXIES`) vào `SetTrustedProxies`; rỗng thì IP lấy từ kết nối trực tiếp và không tin `X-Forwarded-For`. `RemoteIPHeaders` chỉ gồm `X-Forwarded-For`. Middleware toàn cục `httpapi.RateLimit` giới hạn GET/HEAD trên `/api/v1/public/contents*` và `/api/v1/public/media/*` theo `ClientIP()` (`PUBLIC_RATE_LIMIT`, cửa sổ 1 phút, in-memory một process); `/health` và `/ready` không bị giới hạn. Mã cửa sổ cố định dùng chung ở `httpapi.Limiter` với rate limit login.

## Ranh giới module

Module nghiệp vụ (`internal/modules/<tên>`) có ba lớp:

| Lớp | Package | Import được |
| --- | --- | --- |
| Service, kiểu dữ liệu, interface repository, lỗi sentinel | `<tên>` (gói gốc) | thư viện chuẩn, `internal/shared/*`, thư viện thuần không phụ thuộc Gin, pgx hay `net/http` khi nghiệp vụ cần (ví dụ identity dùng `golang.org/x/crypto/argon2`) |
| SQL | `<tên>/postgres` | gói gốc của chính module, pgx, `internal/shared/*` |
| HTTP | `<tên>/<tên>http` | gói gốc của chính module, Gin, `internal/platform/httpapi`, `internal/shared/*` |

Giữa các module: chỉ import gói gốc của module khác (hợp đồng: kiểu, interface, sentinel, hàm như `identity.PrincipalFromContext`). Không import `postgres/` hay `<tên>http/` của module khác, trừ hai điểm dùng chung đã chấp nhận: các adapter HTTP import `rbac/rbachttp` cho middleware `RequirePermission`, và `rbac/postgres` dùng lại giao thức khóa quản trị ở `identity/managementpg`. Có một ngoại lệ về bảng đã được duyệt (X1): hai bảng liên kết của Taxonomy có khóa ngoại sang `contents`, Taxonomy ghi chúng và đọc `contents`, còn Content chỉ đọc chúng bằng `EXISTS` ở bộ lọc danh sách; xem [Taxonomy](taxonomy.md). Phụ thuộc đi vào qua tham số constructor; riêng middleware xác thực truyền vào adapter HTTP dưới dạng `gin.HandlerFunc`. Chi tiết và ví dụ ở [Mở rộng core](extending.md).

`apperror` cũng không import Gin. Handler dịch lỗi bằng `httpapi.Fail`; service trả `*apperror.Error` với message an toàn cho client. `Cause` giữ cho `Unwrap`, `errors.Is` và `errors.As`, kể cả khi service bọc bằng `fmt.Errorf("operation: %w", err)`. Cause không đi vào response hay log nguyên văn. Lỗi `internal` luôn trả thông báo chung, bỏ qua message riêng.

Health và readiness đăng ký trong `internal/app`, không thuộc module identity. Readiness chỉ Ping pool trong `DB_HEALTH_TIMEOUT`. HTTP 200 `{"status":"ready"}` hoặc 503 `{"status":"not ready"}`. Không kiểm tra schema hay migration, và không dùng error envelope.

## Worker nền

Ba worker ngoài HTTP, cùng process API, cùng ngân sách shutdown 10 giây. `cmd/api` giữ danh sách `backgroundWorker` có tên và `shutdown` dừng chúng song song với HTTP; exit code 0 chỉ khi mọi thành phần dừng đúng hạn, pool đóng sau cùng:

1. `content.ScheduledPublisher` — mỗi 30 giây (`DefaultPublishInterval`) gọi `PublishDue` theo lô tối đa 50, `FOR UPDATE SKIP LOCKED`. Chi tiết [Content](content.md).
2. Media image worker — xử lý biến thể ảnh; chi tiết [media worker](../backend/docs/media-worker.md).
3. `identity.SessionCleaner` — xóa session hết hạn mỗi `SESSION_CLEANUP_INTERVAL` (mặc định 1 giờ, `0` tắt), xem [Identity](identity.md).

## Composition

`cmd/api` là chỗ duy nhất nối concrete type: `config.Load` / `LoadMedia`, `database.Open`, identity + administration HTTP, content (+ public + publisher), rbac management, taxonomy (category/tag/content-link), media (+ image worker), rồi `app.NewRouter(...)` với các handler đó. Xem `backend/cmd/api/main.go`.

`NewRouter` nhận handler HTTP từng module và gọi `Register(api)` trên `/api/v1`. Handler `nil` thì bỏ qua (test). Không có registry/DI container: thêm module = thêm nối dây trong `cmd/api` và tham số router.

Timeout HTTP của server: `ReadHeaderTimeout` 5s, `ReadTimeout` 15s, `WriteTimeout` 15s, `IdleTimeout` 60s.

Pool: các biến `DB_*` ghi đè option tương ứng trên URL. Chi tiết biến và giá trị mặc định nằm ở README gốc, mục Cấu hình.
