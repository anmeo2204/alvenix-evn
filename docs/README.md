# Tài liệu golang-core

Repo có API Go tại `backend/` và shell giao diện tại `admin/`. Shell được đưa vào nguyên trạng, chưa nối API. Mốc này ghi ở [Trạng thái chuẩn](baseline.md).

Sổ tay lệnh của API (database, biến môi trường, Goose, chạy server, test, smoke) nằm ở [README gốc](../README.md).

| Tài liệu | Nội dung |
| --- | --- |
| [Trạng thái chuẩn](baseline.md) | Cái gì đã có, cái gì chưa đụng, thứ tự khi xây module |
| [Kiến trúc](architecture.md) | Cây package backend, vai trò platform/shared, luồng request, ranh giới module |
| [Hợp đồng HTTP](http.md) | Envelope, mã lỗi, request ID, health |
| [Identity](identity.md) | Session, CSRF, mật khẩu, cookie, rate limit |
| [Mở rộng core](extending.md) | Quy ước ba lớp, ví dụ customers (chỉ là tài liệu), checklist giao card module, migration, test |
| [Implementation plan](GOLANG_CORE_IMPLEMENTATION_PLAN.md) | Lộ trình API-only P00–P15: ranh giới module, identity, vận hành, thứ tự làm |

Shell UI: [admin/README.md](../admin/README.md). Cách gọi HTTP trong `admin/src/lib/api.ts` là phần còn lại của template, không phải hợp đồng API của repo.

Phiên bản đã khóa trong `backend/go.mod`: Go 1.27.1, Gin 1.12.0, pgx/v5 5.12.0, `golang.org/x/crypto` v0.48.0. Goose CLI v3.29.0 là công cụ migration, không phải dependency lúc chạy API.
