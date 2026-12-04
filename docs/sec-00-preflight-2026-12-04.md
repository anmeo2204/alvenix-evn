# SEC-00: preflight và kế hoạch khống chế credential seed (2026-12-04)

Tiếp theo [seed-credential-remediation-2026-12-04.md](seed-credential-remediation-2026-12-04.md).
Phiên chỉ đọc. Báo cáo không chứa giá trị password, hash, token hay connection secret.

## 1. Baseline

- Root: `/Volumes/Work/alvenix/projects/golang-core`, branch `master`.
- HEAD local và `origin/master` cùng là `e98c9b7ac1f33b64f1c8e471a6746742443c443e`.
- Working tree: chỉ có file báo cáo trước (untracked).

## 2. Inventory môi trường

| Môi trường | Định danh | Có thể đã seed bằng UserSeeder | Mức chắc chắn |
| --- | --- | --- | --- |
| Local dev | PostgreSQL `127.0.0.1:5432`, database `golang_core_dev`, role `golang_core_app` (không password) | Có, tài khoản tồn tại | Confirmed |
| Docker | Repo không có Docker/compose | Không | Confirmed (không có) |
| Test | `golang_core_test` cùng server local, schema ngẫu nhiên | Không rõ, chưa kiểm schema `public` | Inferred |
| CI | PostgreSQL service tạm, workflow chỉ build `db-seed` | Không | Inferred |
| Staging | Không có cấu hình hay tài liệu | Không rõ | Unknown |
| Production | Không có cấu hình hay tài liệu | Không rõ | Unknown |
| Máy dev khác | Không rõ | Có thể | Unknown |

## 3. Tài khoản và session (chỉ `golang_core_dev`, read-only)

- `admin@alvenix.vn` tồn tại, `active = true`, hash argon2id, role duy nhất `developer` (system). Đây là user duy nhất.
- Bảng `sessions` có 0 dòng. Thu hồi session: `DELETE FROM sessions WHERE user_id = …`.
- Dev DB ở migration `20261119000100`, repo có 13 migration đến `20261125000100`. Thiếu cột `users.auth_generation` và các migration media.
- Kiểm tra hash bằng `identity.VerifyPassword` trong chương trình tạm ngoài repo (`go run -overlay`), chỉ in một từ: **VALID**. Không thử login HTTP.

| Môi trường | Độ hợp lệ credential |
| --- | --- |
| Local dev | VALID |
| Test | UNKNOWN |
| Staging | UNKNOWN |
| Production | UNKNOWN |

## 4. Thiết kế khống chế

Cơ chế có sẵn (Option A) không dùng được: `PUT /users/:id/password`, `PATCH /users/:id` và API quản trị đều chặn tự đổi tài khoản của mình, và tài khoản role `developer` là `ManagementProtected` (403). Dev DB không có admin nào khác và thiếu `auth_generation`. Không có CLI đổi password.

| Phương án | Đánh giá |
| --- | --- |
| A. Cơ chế có sẵn | Bị chặn |
| B. Thao tác một lần | Đề xuất |
| C. CLI reset-password | Hữu ích về sau, không phải điều kiện tiên quyết |

**Option B:** chương trình Go một lần chạy từ `/tmp` bằng `go run -overlay`, không thêm file tracked. Dùng lại `identity.HashPassword` và `identity.VerifyPassword`.
1. Nhập password mới bằng prompt ẩn hai lần. Từ chối password trùng giá trị seed cũ (so bằng Verify).
2. Một transaction, `SELECT … FOR UPDATE` dòng user, rồi: cập nhật `password_hash` và `updated_at`; xóa session của user; tăng `auth_generation` nếu cột tồn tại.
3. Số dòng ảnh hưởng phải đúng 1, sai thì rollback.
4. Sau commit: password cũ phải INVALID, password mới VALID.

Chặn đưa lại credential qua `db-seed` là bước source riêng: bỏ hằng số, đọc `SEED_ADMIN_PASSWORD` (tối thiểu 15 ký tự), từ chối `APP_ENV=production`. Cho tới khi đó, không chạy `db-seed` trên database mới.

## 5. Kế hoạch SEC-02A (chờ phê duyệt)

**Local dev (`golang_core_dev`)**
- Quyền: phê duyệt rõ của owner.
- Thay đổi DB: 1 dòng `users`, xóa N dòng `sessions` của user (hiện 0).
- Backup trước: `pg_dump` bảng `users` và `user_roles` ra thư mục tạm quyền 600, ngoài repo, xóa sau khi xác minh.
- Lỗi: rollback tự động, không retry.
- Kiểm chứng: Verify cũ/mới, đếm session, không login HTTP.
- Phục hồi: đặt lại password mới bằng cùng công cụ. Không bao giờ khôi phục hash cũ.

**Staging, production:** operator chạy truy vấn đọc `SELECT id, active, created_at FROM users WHERE email = 'admin@alvenix.vn'` cùng role và số session. Không tồn tại thì dừng. Tồn tại thì dùng cùng Option B với phê duyệt riêng cho từng môi trường, cộng cửa sổ thay đổi cho production. Xem log reverse proxy và `sessions.created_at` để tìm đăng nhập trái phép.

Tách riêng, không thuộc 02A: `goose up` dev DB (6 migration), sửa source `db-seed`, redact docs.

## 6. Rủi ro và phê duyệt cần có

- Credential VALID trên dev. Vite đang lắng nghe trên IP tailnet. API chưa chạy nên login chưa tới được, nhưng `make dev` sẽ mở ra cho các máy trong tailnet.
- Staging và production là UNKNOWN. Đây là blocker cho kết luận "đã xử lý xong".
- Giá trị còn trong 5 file PSS ngoài repo và trong `docs/uat04-backend-login-security-review-2026-12-04.md` cùng `backend/seeders/user.go` ở HEAD.
- Dev DB lệch 6 migration so với code.
- Chưa kiểm `golang_core_test`.

Cần phê duyệt: chạy Option B trên dev, nhập password mới ở prompt ẩn, backup `users` và `user_roles`, operator thực hiện bước 0 cho staging và production.

## 7. Khuyến nghị

**CONDITIONAL GO** cho SEC-02A trên local dev sau khi duyệt các mục trên. **NO-GO** cho staging và production cho tới khi biết chúng có tài khoản này hay không.
