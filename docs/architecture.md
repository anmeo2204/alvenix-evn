# Kiến trúc

Repo có hai cây: `backend/` là API, `admin/` là shell UI chưa nối vào API. Trạng thái đó nằm ở [Trạng thái chuẩn](baseline.md). Phần dưới mô tả API.

API là một process. `backend/cmd/api` đọc cấu hình, mở pool, lắp identity rồi mới lắng nghe HTTP. Startup Ping thất bại thì đóng pool và thoát mã 1; listener không mở. SIGINT/SIGTERM ngừng nhận kết nối mới, chờ request tối đa 10 giây, rồi đóng pool. Shutdown sạch trả mã 0.

Ứng dụng chỉ đọc biến môi trường của process. Không tự load `.env` và không chạy migration lúc khởi động.

## Cây package

```text
admin/                     shell Vite + React, chưa gọi API này
backend/
  cmd/api                  composition root của HTTP server
  cmd/create-user          tạo user qua terminal tương tác
  cmd/cleanup-sessions     xóa session hết hạn, chạy tay
  internal/app             đăng ký route /api/v1
  internal/config          kiểm tra environment
  internal/platform/database    pgxpool
  internal/platform/httpapi     bind JSON, envelope, log, recovery
  internal/modules/identity     service và repository, không phụ thuộc Gin
    postgres/              triển khai PostgreSQL
    identityhttp/          route, cookie, CSRF, rate limit
  internal/shared/apperror lỗi nghiệp vụ, không biết HTTP
  internal/shared/requestid
  migrations/              SQL Goose
  scripts/smoke.py         smoke test, không phải ứng dụng
```

Ba binary dùng chung vòng đời config và database: API, `create-user`, `cleanup-sessions`. CLI đóng pool trước khi thoát và không mở HTTP.

## Luồng một request

1. `httpapi.Middleware` sinh request ID bằng `crypto/rand` và bỏ qua `X-Request-ID` từ client. ID đi vào header response, access log và `requestid.FromContext`.
2. `identityhttp.Handler.NoStore` gắn `Cache-Control: no-store` cho path `/api/v1/auth/`.
3. Route nghiệp vụ bind JSON, gọi service với `c.Request.Context()`, rồi `httpapi.Success` hoặc `httpapi.Fail`.
4. Middleware map lỗi sang envelope, ghi một error event và một access event. Access log chỉ có method, route mẫu, status và thời gian xử lý.

Gin luôn ở `ReleaseMode`. Log development/test là text, production là JSON, cả hai ra stderr. Không log body, query, token, cookie, password, URL database, panic value hay lỗi driver thô.

`SetTrustedProxies(nil)`: IP lấy từ kết nối trực tiếp, không tin `X-Forwarded-For`.

## Ranh giới module

Module nghiệp vụ (`internal/modules/<tên>`) giữ service, kiểu dữ liệu và interface repository. Package đó không import Gin. Adapter HTTP và SQL nằm ở package con.

`apperror` cũng không import Gin. Handler dịch lỗi bằng `httpapi.Fail`; service trả `*apperror.Error` với message an toàn cho client. `Cause` giữ cho `Unwrap`, `errors.Is` và `errors.As`, kể cả khi service bọc bằng `fmt.Errorf("operation: %w", err)`. Cause không đi vào response hay log nguyên văn. Lỗi `internal` luôn trả thông báo chung, bỏ qua message riêng.

Health và readiness đăng ký trong `internal/app`, không thuộc module identity. Readiness chỉ Ping pool trong `DB_HEALTH_TIMEOUT`. HTTP 200 `{"status":"ready"}` hoặc 503 `{"status":"not ready"}`. Không kiểm tra schema hay migration, và không dùng error envelope.

## Composition

`cmd/api` là chỗ duy nhất nối concrete type:

- `config.Load`
- `database.Open`
- `identity.NewService(identitypg.New(pool), sessionTTL)`
- `identityhttp.New(service, appOrigin, cookieSecure)`
- `app.NewRouter(logger, pool, healthTimeout, auth)`

Timeout HTTP của server: `ReadHeaderTimeout` 5s, `ReadTimeout` 15s, `WriteTimeout` 15s, `IdleTimeout` 60s.

Pool: các biến `DB_*` ghi đè option tương ứng trên URL. Chi tiết biến và giá trị mặc định nằm ở README gốc, mục Cấu hình.
