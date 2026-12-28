# Hợp đồng HTTP

Prefix hiện tại: `/api/v1`.

## Route

| Method | Path | Auth | Kết quả |
| --- | --- | --- | --- |
| GET | `/api/v1/health` | không | 200 `{"status":"ok"}`. Không gọi database |
| GET | `/api/v1/ready` | không | 200 `{"status":"ready"}` hoặc 503 `{"status":"not ready"}` |
| POST | `/api/v1/auth/login` | Origin | 200 `{"data":{"user":{"id","email"},"csrf_token"}}` và `Set-Cookie` |
| GET | `/api/v1/auth/me` | session cookie | 200 `{"data":{"user":{"id","email"},"csrf_token","permissions":[]}}`; quyền live, không trùng, theo thứ tự catalog |
| POST | `/api/v1/auth/logout` | session, CSRF, Origin | 204, không body |
| PATCH | `/api/v1/auth/me` | session, CSRF, Origin | 200 `{"data":{"user":{...}}}`. JSON `display_name` (tối đa 100 ký tự, rỗng là xóa) |
| PUT | `/api/v1/auth/me/avatar` | session, CSRF, Origin | 204. multipart field `file`: jpeg, png hoặc webp, tối đa 1 MB và 4096x4096 |
| DELETE | `/api/v1/auth/me/avatar` | session, CSRF, Origin | 204, idempotent |
| GET | `/api/v1/users/:id/avatar` | session | Bytes ảnh, 404 khi chưa có |
| POST | `/api/v1/auth/password` | session, CSRF, Origin | 204, không body. JSON `current_password`, `new_password` |
| POST | `/api/v1/contents` | session, CSRF, Origin | 201 `{"data": <content>}` |
| GET | `/api/v1/contents/:id` | session cookie | 200 `{"data": <content>}` |
| GET | `/api/v1/contents` | session cookie | 200 `{"data":{"items","pagination"}}` |
| PATCH | `/api/v1/contents/:id` | session, CSRF, Origin | 200 `{"data": <content>}` |
| DELETE | `/api/v1/contents/:id` | session, CSRF, Origin | 204, không body |
| POST | `/api/v1/contents/:id/publish`, `/schedule`, `/cancel-schedule`, `/unpublish`, `/archive`, `/restore` | session, CSRF, Origin, `content.publish` | 200 `{"data": <content>}`; 409 `CONFLICT` khi trạng thái hiện tại không phải nguồn của route |
| GET | `/api/v1/public/contents` | không | 200 `{"data":{"items","pagination"}}`, mỗi item năm field |
| GET | `/api/v1/public/contents/:slug` | không | 200 `{"data": <public content>}` hoặc 404 `NOT_FOUND` |
| GET | `/api/v1/permissions`, `/api/v1/roles` | session, `roles.read` | 200 `{"data": [...]}` |
| POST | `/api/v1/roles` | session, CSRF, Origin, `roles.manage` | 201 `{"data": <role>}` |
| PATCH | `/api/v1/roles/:id` | session, CSRF, Origin, `roles.manage` | 200 `{"data": <role>}` |
| DELETE | `/api/v1/roles/:id` | session, CSRF, Origin, `roles.manage` | 204, không body |
| PUT | `/api/v1/roles/:id/permissions` | session, CSRF, Origin, `roles.manage` | 200 `{"data": <role>}` |
| GET | `/api/v1/users/:id/roles` | session, `users.roles.read` | 200 `{"data": [<role>]}` |
| PUT | `/api/v1/users/:id/roles` | session, CSRF, Origin, `users.roles.manage` | 200 `{"data": [<role>]}` |

Không có đăng ký tài khoản công khai. Hai route `/api/v1/public/contents` đọc không cần session, CSRF hay permission, và cùng route giao media công khai chịu giới hạn `PUBLIC_RATE_LIMIT` (vượt ngưỡng: 429 `RATE_LIMITED`, `Retry-After`, `Cache-Control: no-store`; xem [Identity](identity.md)); chỉ trả nội dung `published` chưa xóa mềm, và mọi response của chúng (kể cả 400, 404, 405) có `Cache-Control: no-store`. Các route Content còn lại và tám route RBAC đều đòi permission: thiếu quyền trả 403 `FORBIDDEN`, lỗi khi kiểm tra quyền trả 500 `INTERNAL_ERROR`. Chi tiết cookie, CSRF và rate limit nằm ở [Identity](identity.md). Route content, route chuyển trạng thái và route công khai nằm ở [Content](content.md), role và permission nằm ở [RBAC](rbac.md).

Route không tồn tại trả 404 `NOT_FOUND`. Method không hỗ trợ trên route tồn tại trả 405 `METHOD_NOT_ALLOWED`.

## Thành công

Handler dùng `httpapi.Success(c, status, data)`.

- Status khác 204: body `{"data": ...}`. Success body không thêm request ID.
- Status 204: không body. Data truyền vào bị bỏ qua.

Health và readiness giữ JSON riêng ở bảng trên, kể cả readiness 503. Cả hai vẫn có header `X-Request-ID`.

## Lỗi

`httpapi.Fail(c, err)` ghi lỗi cho middleware và dừng chuỗi handler. Handler `return` ngay sau `Fail`. Không gọi thêm `c.Error` và không ghi JSON lần nữa.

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

`details` chỉ có khi có lỗi field, và chỉ gồm `field` cùng `code`. Không có giá trị client gửi lên.

| Tình huống | HTTP | Code | Message mặc định |
| --- | --- | --- | --- |
| validation, JSON sai cú pháp hoặc sai kiểu | 400 | `VALIDATION_ERROR` | `Request validation failed`. JSON không hợp lệ: `Invalid JSON request` |
| `apperror.Unauthorized` | 401 | `UNAUTHORIZED` | `Unauthorized` |
| `apperror.Forbidden` | 403 | `FORBIDDEN` | `Forbidden` |
| `apperror.NotFound`, route không tồn tại | 404 | `NOT_FOUND` | `Resource not found` |
| method không hỗ trợ | 405 | `METHOD_NOT_ALLOWED` | `Method not allowed` |
| `apperror.Conflict` | 409 | `CONFLICT` | `Resource conflict` |
| `apperror.RateLimited` | 429 | `RATE_LIMITED` | `Too many requests`, kèm `Retry-After`. Login ghi đè thành `Too many login attempts`. Route public giữ message mặc định |
| internal, lỗi không nhận diện, panic | 500 | `INTERNAL_ERROR` | `Internal server error` |

Message mặc định bị thay khi `PublicMessage` khác rỗng, trừ kind internal và lỗi không nhận diện. Readiness 503 không dùng envelope này.

Tạo lỗi nghiệp vụ bằng `apperror.New(kind, publicMessage, cause)`. Field dùng `Fields: []apperror.FieldError`. `Error()` chỉ trả kind, để cause và message không lọt ra ngoài qua log nhầm.

Middleware ghi một error event và một access event cho mỗi request lỗi. Không log text của cause, panic value, request body, token, cookie, SQL hay credential. Riêng error event của lỗi 500 không phải panic có thêm: `cause_type` (tên Go type của cause sâu nhất, vắng khi lỗi không có cause), `sqlstate` và `constraint` (chỉ khi chuỗi lỗi có `*pgconn.PgError`). `sqlstate` chỉ được ghi khi khớp `^[0-9A-Z]{5}$`, `constraint` khi khớp `^[a-z_][a-z0-9_]{0,62}$`; giá trị không khớp bị bỏ. Lỗi 4xx và panic không có ba field này. Response không đổi.

Recovery và error responder không ghi thêm JSON nếu response đã bắt đầu ghi, đã flush hoặc đã hijack. Status và body đã gửi được giữ; lỗi vẫn được log kèm request ID. Handler streaming hoặc hijack tự đóng tài nguyên của nó.

## Bind JSON

`httpapi.BindJSON` yêu cầu đúng một JSON value, không null. Nó xử lý lỗi cú pháp, lỗi kiểu và validator sẵn của Gin. Không đổi validator global.

Validation đọc tag `binding`. Đường dẫn field theo tag `json` (ví dụ `address.city_name`). Với slice hoặc map, path bỏ index và key. `code` là tag validator (`required`, `email`, `min`); sai kiểu JSON dùng `type`. Response không chứa lỗi decoder thô, giá trị bị từ chối hay tham số validation.

## Request ID

Mọi request nhận ID do server sinh. Client không đặt được ID này. Trong service, lấy bằng `requestid.FromContext(ctx)`.

## Gọi từ handler

```go
var input struct {
    Email string `json:"email" binding:"required,email"`
}
if err := httpapi.BindJSON(c, &input); err != nil {
    httpapi.Fail(c, err)
    return
}
httpapi.Success(c, http.StatusOK, input)
```

Service nhận `c.Request.Context()` và không import Gin. Khi service trả lỗi: `httpapi.Fail(c, err)` rồi `return`.

## A03.1 user administration

See [User administration API, lifecycle and deployment](user-administration.md) for the dedicated six-field DTO, routes, permissions, generation migration, shared writer locking and final-QA hand-off. Auth/me user fields remain unchanged.
