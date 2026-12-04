# SEC-01: Secure Seeder, báo cáo đóng cuối (2026-12-04)

Kết luận: **PASS**. SEC-01 đủ điều kiện **GO** để đóng. Chưa commit hay push bản này.
Nền: `7836aa5`. Liên quan: [SEC-00](sec-00-preflight-2026-12-04.md), [SEC-02A](sec-02a-local-dev-containment-2026-12-04.md), [SEC-04](sec-04-exposure-inventory-2026-12-04.md). Báo cáo không chứa credential.

## 1. Các giai đoạn

1. `6b9297f`: bỏ password hardcode, `SEED_ADMIN_PASSWORD` qua `identity.HashPassword`, xóa `HashSeedPassword`, guard môi trường, redact docs.
2. `7836aa5`: allowlist tên database theo environment, kiểm tra danh tính kết nối thật, test tài khoản có sẵn, inventory SEC-04. Phát hiện `RoleSeeder` mở rộng quyền.
3. Bản này: xử lý mở rộng quyền theo các quyết định đã duyệt. Residual risk của production guard được chấp nhận, guard không mở rộng thêm.

## 2. Lỗi đã sửa: mở rộng quyền trong bootstrap

Trước đây `RoleSeeder` (a) gán `developer` cho mọi tài khoản mang email `admin@alvenix.vn`, kể cả tài khoản có sẵn hoặc inactive, và (b) nâng role `developer` có sẵn thành system role. Cả hai trái contract "chạy lại không đổi role".

Sau khi sửa:

| Quyết định | Cách thực hiện |
| --- | --- |
| Chỉ tài khoản vừa tạo trong cùng transaction nhận `developer` | Một câu lệnh: CTE `INSERT … ON CONFLICT DO NOTHING RETURNING id` rồi `INSERT INTO user_roles` chỉ cho dòng vừa tạo, join role `developer` có `is_system`. Tài khoản có sẵn không trả dòng nên không nhận gì |
| Tài khoản có sẵn giữ password, `active`, role | `UserSeeder` không có nhánh cập nhật nào |
| Không nâng role `developer` có sẵn | Bỏ câu `UPDATE roles SET is_system = true` |
| Role cùng tên sai contract thì fail closed và rollback | Khối kiểm tra trước mọi insert: `developer` phải là system và không có dòng `role_permissions`; `Administrator` và `User` không được là system. Trùng tên không phân biệt hoa thường. Sai thì lỗi `P0001` và không sửa role đó |
| `RoleSeeder` chạy riêng không cấp quyền | `Roles` không còn đụng `user_roles` |
| Bootstrap database mới giữ nguyên | `DatabaseSeeder` giờ kiểm tra password, chạy `RoleSeeder`, rồi `UserSeeder`. Kết quả trên database mới vẫn là 1 user, 3 role, 1 gán `developer` |

Thứ tự đổi để tài khoản mới nhận role trong cùng câu lệnh tạo nó. Password được kiểm tra trước mọi ghi, nên password sai vẫn không để lại role nào.

Hệ quả cần biết: `-class UserSeeder` riêng chỉ gán `developer` nếu role đó đã tồn tại và là system. `-class RoleSeeder` riêng không bao giờ gán role. Muốn cấp role cho tài khoản có sẵn phải dùng quy trình RBAC (`rbac-bootstrap`, management API).

## 3. File thay đổi (bản này, chưa commit)

`backend/seeders/role.go`, `user.go`, `seeders.go`, `seeders_integration_test.go`; tài liệu `README.md`, `backend/migrations/README.md`, `docs/rbac.md`, `docs/identity.md`; báo cáo này.

## 4. Kiểm chứng

Tất cả integration chạy trong schema ngẫu nhiên của `golang_core_test` (helper kiểm tra mọi host chính và dự phòng là local, xác nhận lại tên database sau khi kết nối, drop schema khi xong). Không chạy `db-seed` hay ghi vào `golang_core_dev`, staging, production.

| Acceptance | Test | Kết quả |
| --- | --- | --- |
| Fresh bootstrap | `TestIntegrationFreshBootstrap` | PASS: 1 user, 3 role (`developer` là system), đúng 1 gán `developer`, 0 `role_permissions` |
| Tài khoản có sẵn với custom role | `…ExistingAccountsAreUntouched/custom_role` | PASS: hash, `active`, role không đổi, không thêm `developer` |
| Tài khoản có sẵn inactive | `…/inactive` | PASS: vẫn inactive, không thêm role |
| Tài khoản có sẵn không role | `…/no_role` | PASS: vẫn không có role |
| Tài khoản có sẵn đã có `developer` | `…/developer_account` | PASS: giữ nguyên |
| Role `developer` không phải system (cả `Developer`), `Administrator`/`user` là system, `developer` có permission | `TestIntegrationConflictingRolesFailClosedAndRollBack` (5 trường hợp) | PASS: `Database` và `Roles` đều lỗi, rollback giữ nguyên snapshot, và không ghi gì ngay cả khi chạy ngoài transaction |
| `RoleSeeder` chạy riêng | `TestIntegrationStandaloneRolesAssignNothing` | PASS: chỉ thêm role còn thiếu, không gán, lần hai không đổi |
| Seed lặp lại | `TestIntegrationRepeatedSeedingChangesNothing` | PASS: snapshot (hash, active, `updated_at`, role, gán) không đổi sau hai lần chạy với password khác |
| Transaction rollback | `TestIntegrationTransactionRollbackLeavesNothing` | PASS |
| Không mở rộng quyền | Các test trên cùng kiểm tra tổng số `user_roles` và `role_permissions` | PASS |
| Fail closed password | `TestUserFailsClosedBeforeWrite`, `TestIntegrationInvalidPasswordWritesNothing` | PASS |

Regression: `gofmt -l` rỗng, `go vet ./...` sạch, `go test -race -count=1 ./...` đủ 28 package `ok` và không có lỗi, build đủ 5 binary. Quét credential cũ trên file tracked và untracked không có match. Sau test không còn schema `seed_test_*`. Truy vấn chỉ đọc trên dev: `users` 1 dòng, `updated_at` vẫn là mốc SEC-02A, `roles` 3, `user_roles` 1, không đổi so với trước.

## 5. Verified guarantees

- Source hiện hành không có password seed, không có đường hash vượt policy.
- Password thiếu hoặc yếu thì không ghi gì.
- Seeder không đổi password, `active` hay role của tài khoản có sẵn và không cấp thêm quyền cho nó.
- Chỉ tài khoản vừa tạo mới nhận `developer`, và chỉ khi role đó là system.
- Role cùng tên sai contract làm seeder thất bại mà không bị sửa.
- Seed lặp lại không thay đổi dữ liệu.

## 6. Residual risks

- **Guard production (đã chấp nhận):** `APP_ENV`, host local, tên database và địa chỉ server giảm rủi ro nhầm cấu hình, nhưng không chứng minh được cô lập production. Một SSH tunnel kết thúc ngay trên host database, hoặc database production trùng tên contract, không bị phát hiện. Không có bằng chứng cô lập tuyệt đối.
- **Credential cũ:** vẫn nằm trong git history, 14 nhánh `kanban/*`, 5 file PSS và hai lần in ra đầu ra phiên agent (SEC-04 E1 đến E5, chưa cleanup).
- **Staging và production:** vẫn UNKNOWN. Credential cũ đã INVALID trên dev, nhưng chưa xác minh ở nơi khác.
- **Thay đổi behavior cần biết:** `db-seed` đòi `SEED_ADMIN_PASSWORD` và `APP_ENV` đặt rõ. Role sai contract làm lệnh lỗi thay vì tự sửa.
- **Sự cố trước đó:** ở bước hardening trước tôi từng chạy `db-seed` với password không hợp lệ vào `golang_core_dev` (mở rồi rollback một transaction, không ghi). Lần này không lặp lại, dev DB chỉ được kiểm bằng truy vấn đọc.
- Tài liệu lịch sử còn nhắc tên hàm `HashSeedPassword` đã xóa.

**Kết luận:** PASS, GO để đóng SEC-01 sau khi bạn duyệt commit.
