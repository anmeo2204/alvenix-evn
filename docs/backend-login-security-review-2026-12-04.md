# Security review: chức năng đăng nhập (Backend), 2026-12-04

Phạm vi: `backend/internal/modules/identity/{service.go, password.go, identityhttp/handler.go, identityhttp/limiter.go, postgres/repository.go, postgres/administration.go}`, `backend/internal/app/routes.go`, `backend/migrations/20261109000100_identity.sql`, `backend/seeders/user.go`, `backend/cmd/db-seed/main.go`. Chỉ đọc source, không chạy test hay công cụ. Không ghi giá trị credential vào báo cáo.

## Kết luận

Luồng login khớp với security contract trong README. Không thấy SQL injection hay authentication bypass. Có một phát hiện mức cao (credential seed cố định) và vài phát hiện mức thấp đến trung bình.

## Phát hiện

### F1. Cao: password admin cố định, yếu, nằm trong source; `db-seed` không có guard môi trường
- `backend/seeders/user.go:12-15` đặt email và password admin thành hằng số trong source. Password chỉ 8 ký tự.
- `HashSeedPassword` (`password.go`) bỏ qua mức tối thiểu 15 ký tự.
- `cmd/db-seed/main.go:61` chỉ gọi `config.Load()`, không kiểm tra `cfg.AppEnv`. Chạy `db-seed` với `DATABASE_URL` trỏ production sẽ tạo tài khoản này với password công khai trong repo.
- README nói `RoleSeeder` gán role `developer` toàn quyền cho user này.
- Mâu thuẫn với README: mục `create-user` ghi "không có credential mặc định".
- Đề xuất: từ chối chạy seeder user khi `AppEnv == "production"`, hoặc đọc password từ prompt hay biến môi trường.

### F2. Trung bình: `SessionByHash` không so `auth_generation`
- `postgres/repository.go:67-76` chỉ lọc `expires_at>now()` và đọc `u.active`. Bảng `sessions` không lưu generation.
- Hiện không khai thác được: `administration.go:106-115` tăng generation và xóa mọi session của user trong cùng transaction khi đổi password, email hoặc vô hiệu hóa. `ReplaceSession` so generation lúc tạo session.
- Rủi ro là phòng thủ chiều sâu: một đường cập nhật `password_hash` không đi qua `Update` sẽ để session cũ còn hiệu lực.
- Đề xuất: lưu generation vào `sessions` hoặc so sánh trong `SessionByHash`.

### F3. Thấp: rate limit có thể bị dùng để khóa tài khoản và làm đầy limiter
- Khóa `email:` cho 5 lần mỗi 15 phút, đếm cả lần thành công (`handler.go:57-72`). 5 request sai tới email nạn nhân chặn đăng nhập của họ 15 phút.
- `limiter.go`: đủ 10.000 entry thì từ chối mọi key mới. Mỗi IP tạo tối đa 20 entry email, cần khoảng 500 IP để làm đầy.
- Limiter chỉ nằm trong memory, một instance, reset khi restart (README đã ghi).

### F4. Thấp: `c.RemoteIP()` qua proxy gộp mọi client vào một quota
- `handler.go:55` dùng `c.RemoteIP()`, `routes.go:48` gọi `SetTrustedProxies(nil)`. Không tin `X-Forwarded-For` là đúng, nhưng sau reverse proxy mọi client chia sẻ 20 lần mỗi 15 phút (README đã ghi).

### F5. Thông tin
- `Login`: khi hash lưu trong DB hỏng, `VerifyPassword` trả lỗi và trả 500, khác với các nhánh 401. Chỉ xảy ra khi dữ liệu hỏng.
- `randomToken` và `CreateUser` không kiểm tra lỗi của `rand.Read`. Chấp nhận được với Go hiện đại; cần xác nhận phiên bản trong `backend/go.mod`.
- Chưa rehash khi tham số Argon2 đổi (README đã ghi).

## Kết quả theo hạng mục

| Hạng mục | Kết quả | Bằng chứng |
| --- | --- | --- |
| Input validation | Đạt | Body tối đa 16 KiB (`handler.go:56`); `BindJSON` với `required`; email ASCII 33-126, tối đa 254, qua `mail.ParseAddress` (`service.go:30-41`); password tối đa 128 byte và hợp lệ UTF-8; CHECK `users_email_normalized` ở DB. |
| SQL injection | Không thấy | Mọi truy vấn dùng placeholder `$n`, không nối chuỗi từ input. |
| Password hashing | Đạt | Argon2id m=19 MiB, t=2, p=1, salt 16 byte từ `crypto/rand`; `ConstantTimeCompare`; kiểm tra biên tham số PHC; tối đa 4 lượt hash đồng thời. |
| Session cookie | Đạt | Token 32 byte từ `crypto/rand`, DB chỉ lưu SHA-256; `HttpOnly`, `SameSite=Lax`, `Path=/`, không `Domain`, `Secure` theo config; production từ chối `Secure=false` và origin không HTTPS (`config.go:110-118`); login thay session cũ trong một transaction; TTL tuyệt đối. |
| CSRF | Đạt | Origin so với allowlist `APP_ORIGIN`, không dùng `Host` hay `X-Forwarded-*`; Referer chỉ khi vắng hẳn Origin; token đồng bộ so bằng `ConstantTimeCompare`; `Auth` đi trước `CSRF`. |
| Rate limiting | Đạt có giới hạn | 20 lần mỗi IP, 5 lần mỗi email băm, cửa sổ 15 phút, có mutex, sweep và trần dung lượng. Xem F3, F4. |
| Authentication bypass | Không thấy | Email không tồn tại, password sai, user inactive và password quá dài đều trả cùng 401; token sai định dạng bị từ chối trước DB; session hết hạn bị lọc ở SQL và Go; `FOR SHARE` chặn user inactive tạo session; response auth có `no-store`. |

## Tài liệu và source đã dùng
- `README.md`, `AGENTS.md` (gốc repo)
- `backend/internal/modules/identity/service.go`, `password.go`
- `backend/internal/modules/identity/identityhttp/handler.go`, `limiter.go`
- `backend/internal/modules/identity/postgres/repository.go`, `administration.go` (một phần)
- `backend/internal/app/routes.go`
- `backend/migrations/20261109000100_identity.sql`
- `backend/seeders/user.go`, `backend/cmd/db-seed/main.go` (một phần)
- Kết quả grep cho `backend/internal/config/config.go` và `backend/migrations/20261125000100_auth_generation.sql`

Skills: không dùng skill nào (`graphify`, `orca-computer-use` có sẵn nhưng không cần).

## Chưa kiểm tra
Không chạy test hay khai thác thực tế; không đọc `docs/` hiện có, `administrationhttp`, cấu hình reverse proxy production, phiên bản Go và dependency.
