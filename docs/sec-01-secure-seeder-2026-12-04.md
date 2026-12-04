# SEC-01: Secure Seeder (2026-12-04)

Kết luận: **GO** để review và merge. Chưa commit, chưa push.
Baseline `595e705`. Tiếp theo [SEC-00](sec-00-preflight-2026-12-04.md) và [SEC-02A](sec-02a-local-dev-containment-2026-12-04.md). Báo cáo không chứa credential.

## Thay đổi

| File | Nội dung |
| --- | --- |
| `backend/seeders/user.go` | Bỏ hằng số password. Đọc `SEED_ADMIN_PASSWORD`, hash bằng `identity.HashPassword` (policy 15 đến 128 byte). Thiếu hoặc sai policy thì trả lỗi trước khi `Exec`. `ON CONFLICT DO NOTHING` giữ nguyên nên tài khoản có sẵn không bị ghi đè |
| `backend/cmd/db-seed/guard.go` (mới), `main.go` | `guardEnvironment` chạy sau `config.Load` và trước khi mở database |
| `backend/internal/modules/identity/password.go`, `service_test.go` | Xóa `HashSeedPassword`, đường duy nhất vượt policy, và phần test của nó |
| `backend/cmd/db-seed/main_test.go` | Test guard (13 trường hợp) |
| `backend/seeders/seeders_test.go`, `seeders_integration_test.go` (mới) | Test fail-closed, ghi một lần, idempotency, không ghi đè, trên PostgreSQL thật |
| `docs/uat04-backend-login-security-review-2026-12-04.md` | Thay giá trị bằng `[REDACTED]` |
| `README.md`, `backend/migrations/README.md`, `docs/baseline.md`, `docs/identity.md` | Mô tả `SEED_ADMIN_PASSWORD` và guard |

## Production guard

`config.Load` mặc định `APP_ENV` thiếu thành `development`, nên so sánh chuỗi `production` không đủ. Guard dùng allowlist:
1. `APP_ENV` phải được đặt rõ và đúng `development` hoặc `test` (phân biệt hoa thường). Thiếu, rỗng, `production`, `staging` hay biến thể đều bị từ chối.
2. Host trong `DATABASE_URL` phải là loopback (`127.0.0.0/8`, `::1`), `localhost` hoặc unix socket, gồm cả các host dự phòng. `APP_ENV` chỉ là nhãn, nên một shell `development` trỏ vào database từ xa vẫn bị chặn.
3. Lỗi không chứa connection string.

Đã chạy binary thật với database giả: thiếu `APP_ENV`, `production` và `staging` bị từ chối, và host `db.example.com` bị từ chối. Không lần nào mở kết nối.

## Kết quả kiểm chứng

| Yêu cầu | Bằng chứng |
| --- | --- |
| Thiếu password | `TestUserFailsClosedBeforeWrite/missing`: 0 lần `Exec`, `DatabaseSeeder` cũng không ghi |
| Password sai policy | Cùng test: quá ngắn, quá dài, không phải UTF-8. Lỗi không chứa password. Integration xác nhận 0 dòng `users` và `roles` |
| Password hợp lệ | `TestUserValidPasswordWritesOnce`, và integration tạo 1 user, 3 role, 1 liên kết |
| Production, thiếu, không rõ | `TestGuardEnvironment` (13 trường hợp), cộng chạy binary |
| Tài khoản có sẵn không bị ghi đè | `TestIntegrationSeedIdempotentAndNeverOverwrites`: chạy lại với password khác, hash không đổi, password mới không verify, số dòng không đổi, `UserSeeder` đơn lẻ không đụng role |
| Idempotency | Cùng test, số user, role, liên kết giữ nguyên sau lần 2 |
| Không còn hardcoded credential | `grep -F` trên cây làm việc (không tính `.git`, `node_modules`) và trên `git ls-files`: không có match |
| Regression và build | `gofmt -l` rỗng, `go vet ./...` sạch, `go test -count=1 ./...` toàn bộ `ok`, build đủ 5 binary (`api`, `create-user`, `cleanup-sessions`, `rbac-bootstrap`, `db-seed`) |

Integration chạy trong schema ngẫu nhiên của `golang_core_test` (local), không phải `golang_core_dev`. Sau test không còn schema `seed_test_*` hay `rbac_test_*`. Dev DB không bị đụng: `users` vẫn 1 dòng và `updated_at` vẫn là mốc SEC-02A.

## Bảo đảm bảo mật

- Source không còn password seed. Không có đường hash nào bỏ qua policy.
- Fail closed trước khi ghi database nếu password thiếu hoặc yếu.
- `db-seed` không chạy khi môi trường chưa xác thực là local.
- Chạy lại seeder không reset password, đổi role hay sửa tài khoản có sẵn.

## Rủi ro còn lại

- **Hành vi mới:** `db-seed` luôn đòi `SEED_ADMIN_PASSWORD`, kể cả khi tài khoản đã tồn tại và `APP_ENV` phải được đặt rõ. Lệnh chạy lại cũ thiếu hai biến này sẽ thất bại. Đã ghi trong README.
- **Guard chặn mọi DB dev ở host từ xa.** Đó là chủ ý. Nếu cần seed DB dev dùng chung, cần quyết định riêng.
- Credential cũ vẫn nằm trong git history của `origin`, 14 nhánh `kanban/*` và các bản PSS. Nó đã INVALID trên dev. Staging và production vẫn UNKNOWN (SEC-00).
- Tài liệu lịch sử (`docs/seed-credential-remediation-…`, `docs/backend-login-security-review-…`) còn nhắc tên hàm `HashSeedPassword` đã xóa. Đây là bản ghi lịch sử, không sửa.
- Trong lúc làm, một lệnh `sed` in nguyên dòng chứa credential cũ vào đầu ra phiên làm việc. Credential đó đã INVALID trên dev và không có trong báo cáo hay diff. Nên coi nó đã lộ, chỉ xử lý bằng việc xoay ở mọi nơi khác nếu có.

Chờ duyệt trước khi commit hoặc push.
