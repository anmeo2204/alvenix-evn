# Báo cáo khắc phục credential seed bị lộ (2026-12-04)

Trạng thái: điều tra chỉ đọc đã xong, kế hoạch khắc phục chờ phê duyệt.
Báo cáo không chứa giá trị credential. Mọi chỗ cần nhắc tới đều ghi `[REDACTED]`.

## 1. Findings

### Credential bị lộ

- Tài khoản: `admin@alvenix.vn`, do `UserSeeder` tạo, có role `developer` (toàn quyền, không cần permission).
- Nguồn: hằng số `adminPassword` tại `backend/seeders/user.go:14`, thêm ở commit `2fa018f` ("Add db-seed command with developer role bypass").
- Password dài 8 ký tự, thấp hơn ngưỡng 15 ký tự của contract. `identity.HashSeedPassword` bỏ qua kiểm tra độ dài nên login vẫn chấp nhận hash này.

### Nơi giá trị xuất hiện

Kiểm bằng `grep -F` trên tên file, không in giá trị.

| Vị trí | Ghi chú |
| --- | --- |
| `backend/seeders/user.go` | Nguồn gốc. |
| `docs/uat04-backend-login-security-review-2026-12-04.md` (dòng 39) | Bản sao plaintext, thêm ở commit `76b1bde`. |
| Git: `origin/master` và 14 nhánh `kanban/*` | Cả hai commit đã push lên `anmeo2204/golang-core`. |
| `~/.paseo/plugin-data/kanbanly/board.json` và `.bak` | Bản PSS evidence. |
| `~/.paseo/projects/workspaces.json` | Bản PSS evidence. |
| `~/.paseo/qa-artifacts/slp-331614f7-qa-cycle-1/QA_PLAN.md` | Bản PSS evidence. |
| `~/.paseo/creations/e7259ecd….json` | Bản PSS evidence. |

`.env` không được git track. `.env.example` không chứa credential. Smoke script dùng password ngẫu nhiên trong memory.

### Hành vi seed không an toàn

- `cmd/db-seed/main.go` chỉ gọi `config.Load()`. Không có guard `APP_ENV=production`, nên chạy với `DATABASE_URL` production sẽ tạo admin với password đã lộ.
- `User()` dùng `ON CONFLICT ... DO NOTHING`. Đổi hằng số trong code không đổi password của database đã seed.
- `HashSeedPassword` là đường duy nhất cho phép password ngắn. `create-user` đòi tối thiểu 15 ký tự.

## 2. Môi trường bị ảnh hưởng

Chưa xác minh được vì chưa có quyền truy cập database.

| Môi trường | Đánh giá |
| --- | --- |
| Development | Giả định còn hợp lệ. README hướng dẫn chạy `db-seed` trên `golang_core_dev`. Mỗi máy dev đã seed đều có tài khoản này. |
| Test | Không ảnh hưởng. Schema ngẫu nhiên, không gọi `db-seed`. |
| Staging | Chưa rõ. Cần operator xác nhận. |
| Production | Chưa rõ. Không có guard ngăn seed. Cần operator xác nhận. |

Tài khoản cần xoay: chỉ `admin@alvenix.vn`, ở mọi database từng chạy `db-seed` hoặc `UserSeeder`.

## 3. Auth logs

- Không tìm thấy log xác thực truy cập được trên máy này.
- Access log của backend chỉ có method, route mẫu, status và thời gian. Không có email hay IP.
- Rate limiter lưu trong memory, reset khi restart.
- Bằng chứng khả thi: bảng `sessions` (`user_id`, `created_at`) của từng database, cùng log reverse proxy hoặc host nếu có. Cần quyền đọc có phê duyệt.

## 4. Kế hoạch khắc phục đề xuất

### A. Thay đổi code

1. `seeders/user.go`: bỏ hằng số password. Đọc `SEED_ADMIN_PASSWORD` từ môi trường. Thiếu hoặc ngắn hơn 15 ký tự thì báo lỗi và không seed. Dùng đường hash có kiểm tra độ dài như `create-user`.
2. `cmd/db-seed/main.go`: từ chối chạy khi `APP_ENV=production`, thoát code 1 trước khi mở database.
3. Xóa `HashSeedPassword` nếu không còn nơi dùng. Sửa `identity/service_test.go:107`.
4. Thay giá trị trong `docs/uat04-backend-login-security-review-2026-12-04.md:39` bằng `[REDACTED]`. Kiểm file `docs/backend-login-security-review-2026-12-04.md` trước khi sửa.
5. Cập nhật README và `docs/identity.md` về `SEED_ADMIN_PASSWORD`. Thêm test cho hai guard.

### B. Vô hiệu hóa credential (cần duyệt từng môi trường)

1. Development: đổi password `admin@alvenix.vn` bằng lệnh có prompt ẩn. Hiện chưa có CLI đổi password, cần thêm một lệnh nhỏ hoặc `UPDATE` thủ công với hash do tool sinh. Sau đó xóa session của user này.
2. Staging và production: bước đầu chỉ đọc, `SELECT id, active, created_at FROM users WHERE email = 'admin@alvenix.vn'`.
   - Nếu tồn tại: đổi password hoặc đặt `active = false`, thu hồi session, rà `user_roles`.
   - Nếu không tồn tại: không cần làm gì.

### C. Bản sao ngoài repo

Năm file trong `~/.paseo/` ở mục 1 chứa giá trị. Ràng buộc cấm sửa PSS nên giữ nguyên. Chúng vô hại sau khi credential bị xoay ở mọi nơi. Chủ PSS có thể tự redact.

### Không làm

Không viết lại git history. Credential đã xoay thì history không còn giá trị khai thác.

## 5. Kế hoạch kiểm chứng

- `go fmt ./...`, `go vet ./...`, `go test ./...` và build cả năm binary theo README.
- Test mới: `db-seed` với `APP_ENV=production` thoát 1 trước khi mở database. Thiếu hoặc ngắn `SEED_ADMIN_PASSWORD` thì UserSeeder trả lỗi.
- `grep -rF` giá trị cũ (qua biến shell, không in) trong repo trả rỗng.
- Sau khi xoay: login bằng password cũ trả 401, session cũ trả 401.
- `python3 scripts/smoke.py` vẫn qua.

## 6. Rủi ro còn lại

- Giá trị vẫn nằm trong git history của `origin`, 14 nhánh `kanban/*` và 5 file PSS. Chỉ an toàn khi credential đã xoay ở mọi nơi.
- Máy dev nào đã chạy `db-seed` đều có tài khoản này. Cần thông báo cho team.
- Chưa biết staging hay production có tài khoản này, và chưa biết đã có đăng nhập trái phép hay chưa.
- Nếu password cũ được dùng lại ở dịch vụ khác, các dịch vụ đó cũng phải xoay.
- `SEED_ADMIN_PASSWORD` truyền qua env có thể vào shell history. Nên dùng prompt ẩn.

## 7. Cần phê duyệt

1. Phần A (thay đổi code).
2. Xác nhận staging và production có tồn tại không, và ai cấp quyền đọc.
3. Cách đổi password ở B1: CLI mới hay `UPDATE` thủ công.
