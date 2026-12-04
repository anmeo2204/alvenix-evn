# Tài liệu golang-core

Repo có API Go tại `backend/` và shell giao diện tại `admin/`. Shell đăng nhập vào API bằng cookie session qua proxy của Vite. Mốc này ghi ở [Trạng thái chuẩn](baseline.md).

Sổ tay lệnh của API (database, biến môi trường, Goose, chạy server, test, smoke) nằm ở [README gốc](../README.md).

| Tài liệu | Nội dung |
| --- | --- |
| [Trạng thái chuẩn](baseline.md) | Cái gì đã có, cái gì chưa đụng, thứ tự khi xây module |
| [Kiến trúc](architecture.md) | Cây package backend, vai trò platform/shared, luồng request, ranh giới module |
| [Hợp đồng HTTP](http.md) | Envelope, mã lỗi, request ID, health |
| [Identity](identity.md) | Session, CSRF, mật khẩu, cookie, rate limit |
| [RBAC](rbac.md) | Mô hình dữ liệu, permission và system role, bootstrap admin, middleware phân quyền, tám route quản lý, lỗi, migration, cách thêm permission, test và giới hạn bảo mật |
| [Content](content.md) | Module content: vòng đời bốn trạng thái và quyết định K1, bảng `contents` và giới hạn Down, mười một route Admin (tạo, chi tiết, danh sách, sửa, xóa mềm và sáu route chuyển trạng thái `publish`/`schedule`/`cancel-schedule`/`unpublish`/`archive`/`restore`), phân quyền, hai route đọc công khai (`/public/contents`), worker đăng theo lịch (chu kỳ, lô, shutdown), lỗi, test |
| [Taxonomy](taxonomy.md) | Module taxonomy: bốn bảng (category có cây, tag, liên kết với content), mười lăm route, body và code lỗi, thứ tự kiểm tra, tree, chiến lược đồng thời, ngoại lệ X1, bước bootstrap sau deploy, test |
| [Mở rộng core](extending.md) | Quy ước ba lớp, ví dụ customers (chỉ là tài liệu), checklist giao card module, migration, test |
| [Test Policy](TEST_POLICY.md) | Tier fast/engine/integration, lệnh đo được, DB isolation, blocked≠pass, heavy resources |
| [Implementation plan](GOLANG_CORE_IMPLEMENTATION_PLAN.md) | Lộ trình API-only P00–P15: ranh giới module, identity, vận hành, thứ tự làm |
| [P00 audit](golang-core-P00-audit.md) | Báo cáo baseline và gap P01–P15, chụp tại `163957e` (trước module content); không cập nhật theo code |
| [SLP decommission](slp-decommission-closure-2026-12-04.md) | Báo cáo đóng SLP → Direct Agent / PSS (2026-12-04) |
| [UAT-03 golang-security audit](uat03-golang-security-static-audit-2026-12-04.md) | Static audit + installation plan cho `samber/...@golang-security` |
| [UAT-03 golang-security install](uat03-golang-security-installation-closure-2026-12-04.md) | Closure cài `.agents/skills/golang-security` (CONDITIONAL GO) |
| [UAT-04 backend login security](uat04-backend-login-security-review-2026-12-04.md) | Review security đăng nhập Backend (validation, SQLi, hash, cookie, CSRF, rate limit, bypass) |

Shell UI: [admin/README.md](../admin/README.md). Client HTTP của shell nằm ở `admin/src/lib/api/` và theo hợp đồng ở [Hợp đồng HTTP](http.md) và [Identity](identity.md).

Phiên bản đã khóa trong `backend/go.mod`: Go 1.27.1, Gin 1.12.0, pgx/v5 5.12.0, `golang.org/x/crypto` v0.48.0. Goose CLI v3.29.0 là công cụ migration, không phải dependency lúc chạy API.
