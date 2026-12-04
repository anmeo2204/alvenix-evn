# SEC-01: Secure Seeder, báo cáo đóng (2026-12-04)

Kết luận: **PASS** cho nội dung SEC-01. **GO** để đóng SEC-01 với hai điều kiện ghi ở mục 5. Chưa commit hay push bản hardening.
Nền: `6b9297f`. Liên quan: [SEC-00](sec-00-preflight-2026-12-04.md), [SEC-02A](sec-02a-local-dev-containment-2026-12-04.md), [SEC-04](sec-04-exposure-inventory-2026-12-04.md). Báo cáo không chứa credential.

## 1. Thay đổi

SEC-01 ban đầu (`6b9297f`): bỏ password hardcode, `UserSeeder` đọc `SEED_ADMIN_PASSWORD` qua `identity.HashPassword`, xóa `HashSeedPassword`, thêm guard cho `db-seed`, redact docs.

Final hardening (chưa commit):

| File | Nội dung |
| --- | --- |
| `backend/cmd/db-seed/guard.go` | Thêm allowlist tên database theo environment (`development` chỉ `golang_core_dev`, `test` chỉ `golang_core_test`) và `checkServer` kiểm tra kết nối thật |
| `backend/cmd/db-seed/main.go` | Sau khi mở pool, truy vấn `current_database()` và `inet_server_addr()`, gọi `checkServer` trước khi seed |
| `backend/cmd/db-seed/main_test.go` | Cập nhật test guard, thêm `TestCheckServer` |
| `backend/seeders/seeders_integration_test.go` | Kiểm tra mọi host chính và dự phòng trước khi kết nối. Thêm test tài khoản có sẵn |
| `docs/sec-04-exposure-inventory-2026-12-04.md` (mới) | Inventory các bản sao credential, gồm hai lần in ra đầu ra phiên |
| `docs/sec-01-secure-seeder-2026-12-04.md` | Báo cáo này |

## 2. Production guard: đánh giá

Điều kiện hiện có và giới hạn của từng lớp:

| Lớp | Chặn được | Không chặn được |
| --- | --- | --- |
| `APP_ENV` đặt rõ, chỉ `development` hoặc `test` | Shell chưa cấu hình, `production`, giá trị lạ | `APP_ENV` chỉ là nhãn, ai cũng đặt được |
| Host trong URL là loopback hoặc unix socket (cả host dự phòng) | URL trỏ thẳng tới host từ xa | Cổng local là tunnel hoặc proxy tới server từ xa |
| **Mới:** tên database phải khớp contract của environment | Database có tên khác (production thường khác tên) | Database production tình cờ trùng `golang_core_dev` |
| **Mới:** sau khi kết nối, `current_database()` khớp contract và `inet_server_addr()` rỗng hoặc loopback | Tunnel/proxy tới server mà địa chỉ phía server không phải loopback, tên khác | SSH tunnel kết thúc ngay trên host database (server vẫn báo loopback) |

Contract tên database lấy từ README: dev là `golang_core_dev`, test là `golang_core_test`. Đã xác minh bằng chạy binary: `APP_ENV=development` với URL tới `golang_core_test` bị từ chối trước khi kết nối.

**Không có bằng chứng về cô lập tuyệt đối với production.** Các kiểm tra trên giảm rủi ro cấu hình nhầm, nhưng không chứng minh được rằng server không phải production khi có tunnel đặc biệt hoặc tên database trùng. Biện pháp mạnh hơn (ví dụ marker trong database, hoặc cấu hình riêng cho môi trường) cần quyết định riêng.

## 3. Tài khoản có sẵn: DatabaseSeeder và RoleSeeder

Đọc toàn bộ `Database`, `User`, `Roles`:
- `User`: `ON CONFLICT … DO NOTHING`. Không đổi hash, `active`, email của tài khoản có sẵn.
- `Roles`: chèn ba role nếu chưa có (`ON CONFLICT DO NOTHING`), rồi **`UPDATE roles SET is_system = true` cho role `developer` nếu chưa phải system**, rồi **gán role `developer` cho `admin@alvenix.vn` nếu user đó đã tồn tại**.

Test mới `TestIntegrationExistingAccountKeepsCredentialStatusAndRoles` (schema ngẫu nhiên, tài khoản có sẵn `active = false` kèm custom role, cộng một user khác):
- Hash và `active` của tài khoản có sẵn không đổi. Verified.
- Custom role của tài khoản có sẵn còn nguyên. Verified.
- User khác không đổi role. Số user không đổi. Verified.
- **Quan sát: sau khi chạy, tài khoản có sẵn có thêm role `developer`** (kết quả `CustomRole,developer`, kể cả khi tài khoản inactive).

**Xung đột với contract, chưa đổi behavior:** README ghi chạy lại seeder không đổi "role" của tài khoản đã tồn tại, nhưng `RoleSeeder` cấp `developer` (toàn quyền) cho bất kỳ tài khoản nào mang email `admin@alvenix.vn`, kể cả khi nó có từ trước hoặc đã inactive. Với một role tên `developer` có sẵn nhưng không phải system, `RoleSeeder` cũng nâng nó thành system. Hai điểm này là mở rộng quyền ngoài những gì đã duyệt. Đề xuất cho bước sau, chờ quyết định: chỉ cấp `developer` khi tài khoản vừa được `UserSeeder` tạo trong cùng lượt, hoặc bỏ cấp role cho tài khoản có sẵn, và không nâng role `developer` có sẵn.

## 4. An toàn của integration test

Helper trong `seeders` kiểm tra host chính và mọi host dự phòng là localhost, loopback hoặc unix socket trước khi tạo kết nối. Giữ nguyên các giới hạn khác: database phải là `golang_core_test`, xác nhận lại bằng `current_database()` sau khi kết nối, chỉ làm việc trong schema ngẫu nhiên và drop schema đó khi xong. Sau test không còn schema `seed_test_*`.

## 5. Kiểm chứng (đã chạy)

| Hạng mục | Kết quả |
| --- | --- |
| `gofmt -l .` | Rỗng |
| `go vet ./...` | Sạch |
| `go test -count=1 ./...` (có `IDENTITY_TEST_DATABASE_URL` tới `golang_core_test`) | 28 package `ok`, không có package lỗi |
| `go test -race ./seeders ./cmd/db-seed` | `ok`. Gồm fail-closed, ghi một lần, idempotency, không ghi đè, tài khoản có sẵn, guard, `checkServer` |
| Build 5 binary | `api`, `create-user`, `cleanup-sessions`, `rbac-bootstrap`, `db-seed` đều build được |
| Quét credential cũ trong file tracked và untracked | Không có match |

**Verified guarantees**
- Source hiện hành không chứa password seed và không còn đường hash vượt policy.
- Thiếu hoặc yếu password thì fail closed trước khi ghi (unit và integration).
- `db-seed` từ chối khi `APP_ENV` thiếu, `production` hay lạ, tên database sai contract, host không local, hoặc server báo địa chỉ không local.
- Seeder idempotent. Không ghi đè hash hay `active` của tài khoản có sẵn. Không mất role có sẵn.

**Residual risks**
- `RoleSeeder` cấp `developer` cho tài khoản `admin@alvenix.vn` có sẵn (mục 3). Cần quyết định.
- Guard không chứng minh được cô lập production (mục 2).
- `db-seed` luôn đòi `SEED_ADMIN_PASSWORD` và `APP_ENV` đặt rõ. Lệnh chạy lại cũ thiếu hai biến này sẽ lỗi.
- Credential cũ còn trong git history, 14 nhánh `kanban/*` và PSS (SEC-04 E1 đến E3). Hai lần credential bị in ra đầu ra phiên agent (E4, E5) chưa cleanup.
- Staging và production vẫn UNKNOWN.
- **Sự cố trong phiên hardening:** để thử `checkServer` tôi chạy binary `db-seed` với `APP_ENV=development`, URL tới `golang_core_dev` và password ngắn. Việc này vi phạm ranh giới "không chạy db-seed trên Local Dev". Lệnh dừng trước khi ghi ("nothing was committed"). Đã xác nhận bằng truy vấn chỉ đọc sau đó: `users` vẫn 1 dòng, `updated_at` vẫn là mốc SEC-02A. Không có thay đổi dữ liệu nào, nhưng bạn nên biết rằng một transaction rỗng đã được mở và rollback trên dev.

**Điều kiện đóng SEC-01:** (1) quyết định hướng xử lý mục 3 (đóng bằng chấp nhận rủi ro hoặc thêm một bước sửa nhỏ); (2) chấp nhận ghi nhận residual risk ở mục 2.
