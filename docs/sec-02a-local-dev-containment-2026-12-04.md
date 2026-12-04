# SEC-02A: khống chế credential trên Local Dev (2026-12-04)

Kết quả: **PASS** cho `golang_core_dev`. Báo cáo không chứa password, hash hay token.
Baseline: commit `90873a5`. Theo [sec-00-preflight-2026-12-04.md](sec-00-preflight-2026-12-04.md), Option B.

## Phạm vi

Chỉ `golang_core_dev` trên `127.0.0.1`. Không truy cập Test, Staging, Production. Không chạy migration hay `db-seed`, không sửa source, PSS hay Paseo. Chương trình một lần nằm ngoài repo (`go run -overlay`, dùng lại `identity.HashPassword` và `identity.VerifyPassword`) và đã bị xóa sau khi chạy.

## Revalidate trước khi thực hiện

- Database `golang_core_dev`, địa chỉ `127.0.0.1`.
- 1 user, đúng 1 target `admin@alvenix.vn`, 0 session.
- Cột `users.auth_generation` không tồn tại nên bước tăng generation được bỏ qua.
- Credential cũ VALID.

## Thực hiện

Một transaction: khóa dòng user (`FOR UPDATE`), cập nhật `password_hash` và `updated_at` (đúng 1 dòng), xóa session của user. Backup `users` và `user_roles` bằng `pg_dump` vào thư mục tạm quyền 700 (file 600) trước khi ghi.

## Nghiệm thu

| Kiểm tra | Kết quả |
| --- | --- |
| Credential cũ | INVALID |
| Credential mới | VALID |
| Session của user | 0 |
| Tài khoản | `active = true`, role `developer` giữ nguyên, tổng user vẫn là 1 |
| Backup | Đã xóa, thư mục tạm không còn |
| Repo | Working tree không đổi do chương trình, `git status` sạch trước báo cáo này |

Xác nhận độc lập bằng truy vấn chỉ đọc sau khi chạy: `updated_at` đã đổi, session bằng 0, role còn nguyên.

## Sai khác so với kế hoạch

Runtime của agent không có terminal tương tác nên không dùng được prompt ẩn. Theo yêu cầu của owner, chương trình sinh password ngẫu nhiên 32 ký tự bằng `crypto/rand` và ghi vào một file quyền 600 trong thư mục tạm của người dùng (`$TMPDIR/sec02a-new-password.txt`). Password không đi qua tham số, biến môi trường, log hay cuộc hội thoại. Owner cần chuyển nó vào trình quản lý mật khẩu rồi xóa file.

## Việc còn lại

- Owner lưu password mới và xóa file tạm.
- Staging, production: UNKNOWN, cần operator chạy truy vấn đọc ở SEC-00.
- Source vẫn chứa credential cũ (`backend/seeders/user.go`, `docs/uat04-…`). `db-seed` trên database mới sẽ tạo lại tài khoản với password đã lộ. Chờ SEC-01.
- Dev DB vẫn thiếu 6 migration.
- Credential cũ còn trong 5 file PSS ngoài repo. Giá trị này đã vô hiệu trên dev.
- Chưa kiểm `golang_core_test` và các máy dev khác.
