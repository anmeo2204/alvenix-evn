# Identity

Module `internal/modules/identity` cung cấp login, phiên hiện tại và logout. User mới được tạo bằng CLI `cmd/create-user`, active, không có role. User local `admin@alvenix.vn` do `cmd/db-seed` (`UserSeeder`) tạo với password từ `SEED_ADMIN_PASSWORD` (cùng policy 8 ký tự như `create-user`, không có đường vượt policy) và chỉ nhận role `developer` khi chính lượt seed đó tạo tài khoản (tài khoản có sẵn không bị đổi password, trạng thái hay role). Không có đăng ký công khai. Quyền của user do module `rbac` quyết định, xem [RBAC](rbac.md); Identity chỉ xác thực và đưa `Principal` vào context. Thư mục `admin/` ở gốc repo là shell giao diện, không phải quyền của user.

PostgreSQL nằm ở `postgres/`. HTTP, cookie, CSRF và rate limit nằm ở `identityhttp/`.

## Cookie session

Tên cookie: `golang_core_session`.

HttpOnly, `Path=/`, không gắn `Domain`, `SameSite=Lax`. `Secure` theo `SESSION_COOKIE_SECURE`: mặc định true khi `APP_ENV=production`, false ở môi trường khác. Production từ chối `false` và từ chối `APP_ORIGIN` không phải HTTPS.

`MaxAge` là số giây còn lại, làm tròn lên, tối thiểu 1. `Expires` khớp hạn trên server. Hạn là tuyệt đối theo `SESSION_TTL` (mặc định `24h`, từ `1s` đến `720h`, tròn giây). Không gia hạn khi dùng tiếp.

Login thành công sinh token mới và thu hồi token cũ trong cùng transaction. Logout thu hồi session trên server và hết hạn cookie với cùng thuộc tính.

Token session và CSRF đều sinh từ 32 byte `crypto/rand`. PostgreSQL chỉ lưu SHA-256 của session token. CSRF (chuỗi base64 không padding, 43 ký tự) nằm cùng hàng session để `GET /me` trả lại sau khi tải lại trang. CSRF không phải credential độc lập.

JavaScript không đọc được cookie. Giữ CSRF token trong memory. Không ghi token vào `localStorage`.

## Origin và CSRF

Frontend và API cùng origin qua proxy. Không bật CORS cross-origin. `APP_ORIGIN` là allowlist duy nhất: origin trình duyệt nhìn thấy, không có path, query, fragment, userinfo hay dấu `/` cuối. Không lấy origin từ `Host` hay `X-Forwarded-*`.

Login và mọi mutation đã xác thực phải có `Origin` đúng `APP_ORIGIN`. Chỉ khi `Origin` hoàn toàn vắng mới xét `Referer` cùng origin. Thiếu cả hai thì 403. Từ chối `Origin: null`, origin khác, và header forwarded giả.

`GET /me` cần cookie, không cần CSRF. `POST /logout` cần cookie, `X-CSRF-Token` và Origin. Logout thiếu CSRF trả 403 và giữ session.

Middleware `CSRF` bỏ qua GET, HEAD và OPTIONS. Không đặt thao tác ghi dữ liệu lên các method đó. Module sau bảo vệ mutation bằng `auth.Auth()` rồi `auth.CSRF()`. Principal lấy bằng `identity.PrincipalFromContext(ctx)`; struct này không chứa token session thô.

Response auth có `Cache-Control: no-store`.

## Mật khẩu và email

Email được trim và lowercase trước khi lưu hay so khớp. Chỉ nhận email ASCII, tối đa 254 byte. Constraint database buộc lowercase, không whitespace và unique.

Password không normalize và không cắt bớt: tối thiểu 8 ký tự Unicode, tối đa 128 byte UTF-8. Hash Argon2id: 19 MiB, `t=2`, `p=1`, salt ngẫu nhiên 16 byte, key 32 byte. Chuỗi PHC lưu version và tham số để verify. Rehash khi đăng nhập: sau khi login thành công của user active mà hash có tham số (m, t, p) hoặc độ dài key khác hằng hiện hành (`identity.NeedsRehash`), service hash lại password và ghi bằng `UPDATE users SET password_hash=new WHERE id=$1 AND password_hash=old`, nên đổi password đồng thời thắng. Không đổi `auth_generation`, không thu hồi session. Lỗi hash hoặc ghi chỉ log `warn` cố định `password hash upgrade failed`, login vẫn thành công. Việc này dùng chính hash slot của lượt login (tối đa 4 lượt Argon2). Sai password, user inactive và hash hỏng không bao giờ rehash.

Rủi ro đã chấp nhận: ngưỡng 8 ký tự được chọn để người dùng dễ nhớ. Hệ thống không kiểm tra password phổ biến hoặc đã bị lộ (ví dụ `12345678`), nên các password này vẫn được nhận. Rate limit login (mục dưới) chỉ làm chậm dò online, không bảo vệ khi hash bị lộ. Trước khi lên production, xem lại quyết định này; hướng đã cân nhắc là kiểm tra Pwned Passwords theo k-anonymity khi tạo và đặt lại password.

Email không tồn tại, sai password và user inactive đều trả cùng 401. Nhánh không tồn tại vẫn chạy verify hash giả để giảm lệch thời gian. Mỗi service chờ tối đa 4 lượt Argon2 cùng lúc, theo request context. Không cam kết mọi request có thời gian cố định. Lỗi database là 500, không đổi thành 401.

## Rate limit login

Cửa sổ cố định 15 phút: 20 lần mỗi IP và 5 lần mỗi email đã chuẩn hóa, tính cả lần thành công. Key email là hash trong memory. Tối đa 10.000 entry; entry hết hạn được dọn khi có request (sweep tối đa mỗi 30 giây, không có goroutine nền). Hết chỗ thì từ chối key mới.

Vượt ngưỡng trả 429 `RATE_LIMITED`, message `Too many login attempts`, có `Retry-After`. Response không đổi theo việc account có tồn tại. Giới hạn này chỉ đúng một process và reset khi restart. IP là `c.ClientIP()`: mặc định (`TRUSTED_PROXIES` rỗng) là địa chỉ kết nối trực tiếp và `X-Forwarded-For` bị bỏ qua. Khi đứng sau reverse proxy, đặt `TRUSTED_PROXIES` (IP/CIDR, phân tách dấu phẩy); chỉ khi kết nối đến từ một địa chỉ trong danh sách này, Gin mới đọc `X-Forwarded-For` (từ phải sang trái, bỏ các hop tin cậy) để lấy IP thật. Giá trị sai làm `config.Load` thất bại. Không đọc `X-Real-IP`. Quota login và quota public cùng dùng IP này.

Body login bị giới hạn 16 KiB.

## Dữ liệu

Migration `backend/migrations/20261109000100_identity.sql`:

- `users`: `id` uuid, `email` unique và đã chuẩn hóa, `display_name` (mặc định rỗng, tối đa 100 ký tự), `password_hash`, `active` mặc định true, `created_at`, `updated_at`.
- `sessions`: `token_hash` bytea 32 byte là khóa chính, `user_id` xóa theo user, `created_at`, `expires_at`, `csrf_token` dài 43. Index theo `user_id` và `expires_at`.

Session hết hạn bị từ chối dù chưa chạy cleanup. `cmd/api` chạy worker `identity.SessionCleaner`: một lượt ngay khi start, rồi mỗi `SESSION_CLEANUP_INTERVAL` (mặc định `1h`, tối thiểu `1m`, `0` tắt). Lỗi chỉ log `session cleanup failed` kèm `cause_type`, chu kỳ sau vẫn chạy; shutdown hủy lượt đang chạy trong cùng giới hạn 10 giây. `go run ./cmd/cleanup-sessions` vẫn là đường chạy tay hoặc cron cho ai tắt worker. Lệnh `DELETE ... WHERE expires_at <= now()` idempotent nên nhiều instance hoặc cron chạy chồng nhau vẫn an toàn. Cron mẫu: `0 * * * * cd /srv/golang-core/backend && ./cleanup-sessions` (build trước bằng `go build -o cleanup-sessions ./cmd/cleanup-sessions`, cùng env với API).

## Việc client làm

1. `POST /api/v1/auth/login` với JSON `email` và `password`, `credentials: 'same-origin'`. Trình duyệt tự gửi `Origin`.
2. Giữ `data.csrf_token`. Sau reload, `GET /api/v1/auth/me` với cookie để lấy lại user và CSRF. 401 nghĩa là chưa đăng nhập.
3. Mutation gửi `X-CSRF-Token`. `POST /api/v1/auth/logout` thành công thì xóa user và CSRF khỏi state.

## Tự sửa hồ sơ

`PATCH /api/v1/auth/me` với JSON `display_name` (session, CSRF, Origin). Giá trị được cắt khoảng trắng hai đầu, tối đa 100 ký tự, không chứa ký tự điều khiển; chuỗi rỗng xóa tên. Thành công trả 200 với `data.user`. `display_name` luôn có trong `user` của login, `/me` và phản hồi này. Chỉ sửa được hồ sơ của chính mình; email đổi qua administration.

## Avatar

Bảng `user_avatars` (`user_id` pk, `mime`, `data` bytea tối đa 1 MiB, `updated_at`), tách khỏi module media nên không cần quyền `media.*`. `PUT /api/v1/auth/me/avatar` nhận multipart `file`. Service kiểm tra bằng `http.DetectContentType` và `image.DecodeConfig`: chỉ jpeg, png, webp, mỗi cạnh tối đa 4096 px; file khác, rỗng hoặc hỏng trả 400. `DELETE` xóa và idempotent. `GET /api/v1/users/:id/avatar` chỉ cho người đã đăng nhập, trả `Cache-Control: private, max-age=86400`, `X-Content-Type-Options: nosniff` và CSP `sandbox`; chưa có avatar trả 404. `user.avatar_version` (0 là chưa có, đổi mỗi lần upload) có trong login, `/me` và `PATCH /me`; client ghép vào `?v=` để làm mới cache. Xóa user xóa luôn avatar (`ON DELETE CASCADE`).

## Tự đổi password

`POST /api/v1/auth/password` với JSON `current_password` và `new_password` (session, CSRF, Origin). Thành công 204 không body. Policy password mới như trên và phải khác password hiện tại. Sai password hiện tại trả 400 `VALIDATION_ERROR` (không phải 401, để client không nhầm với phiên hết hạn). Hash đổi theo điều kiện `password_hash` còn bằng giá trị đã verify, nên đổi đồng thời trả 409. Cùng giao dịch tăng `auth_generation` và xóa mọi session khác của user; session đang dùng giữ nguyên. Rate limit 5 lượt mỗi 15 phút theo user. User inactive bị 401.

Ví dụ fetch và script Python thử local nằm ở README gốc, mục Identity.

## Effective permissions trên `/me`

`GET /api/v1/auth/me` trả `{"data":{"user":{"id":"...","email":"..."},"csrf_token":"...","permissions":["content.read"],"is_developer":false}}`. `is_developer` chỉ là gợi ý cho UI ([RBAC](rbac.md#phạm-vi-cấp-quyền)).
`permissions` là mảng string không trùng, theo thứ tự khai báo của `rbac.Catalog()` (không sắp xếp alphabet); không có quyền trả `[]`, không phải `null`.
Mỗi lần gọi đọc quyền hiện hành bằng `AuthorizationService.HasPermission` cho toàn catalog, không cache theo session hay thời điểm login. Thay đổi user-role hoặc role-permission có hiệu lực ở lần `/me` và request authorization kế tiếp.
Role có tên `developer` không phân biệt hoa/thường được mọi quyền trong catalog kể cả khi không có mapping; không có role-name bypass khác và không trả quyền ngoài catalog.
Session thiếu, sai hoặc hết hạn trả 401; lỗi đọc identity/quyền trả 500 `INTERNAL_ERROR` với thông báo `Internal server error`, không trả snapshot một phần.
Login vẫn chỉ trả user và CSRF token; logout, cookie và middleware giữ nguyên contract.

## A03.1 user administration

See [User administration API, lifecycle and deployment](user-administration.md) for the dedicated six-field DTO, routes, permissions, generation migration, shared writer locking and final-QA hand-off. Auth/me user fields remain unchanged.
