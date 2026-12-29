# Tài liệu golang-core

API Go tại `backend/`, shell Vite/React tại `admin/` (cookie session qua proxy Vite). Trạng thái hiện tại: [baseline](baseline.md). Sổ tay lệnh (DB, env, Goose, chạy server): [README gốc](../README.md).

## Hợp đồng sống

| Tài liệu | Nội dung |
| --- | --- |
| [Trạng thái chuẩn](baseline.md) | Cái gì đã có, hướng starter và thứ tự phase, stable vs mở rộng được, cái gì cố ý chưa làm, thứ tự thêm module |
| [Starter](starter.md) | Fork checklist, smoke path, day-1 extend, nhận bản cập nhật từ core (upstream) |
| [Kiến trúc](architecture.md) | Cây package, platform/shared, luồng request, worker, composition |
| [Hợp đồng HTTP](http.md) | Envelope, mã lỗi, request ID, health |
| [Identity](identity.md) | Session, CSRF, mật khẩu, cookie, rate limit |
| [User administration](user-administration.md) | API quản lý user (Admin) |
| [RBAC](rbac.md) | Permission, role developer, permission-sync, middleware, route quản lý |
| [Content](content.md) | Vòng đời content, route Admin/public, worker đăng lịch |
| [Taxonomy](taxonomy.md) | Category, tag, liên kết content, ngoại lệ X1 |
| [Media library](../backend/docs/media-library.md) | API thư viện media (kèm [media worker](../backend/docs/media-worker.md)) |
| [Mở rộng core](extending.md) | Ba lớp module, checklist, migration, test |
| [Kiểm thử](testing.md) | Tier fast / engine / integration |
| [Checklist deploy](../README.md#checklist-deploy) | `goose up` → `permission-sync` → API → `recover-media`, env production, cron |
| [Deploy production](deploy.md) | VPS evn.alvenix.vn: `deploy/deploy.sh`, migration, rollback, log, cài VPS mới |

Shell UI: [admin/README.md](../admin/README.md). Client HTTP: `admin/src/lib/api/`.

Phiên bản khóa trong `backend/go.mod`: Go 1.27.1, Gin 1.12.0, pgx/v5 5.12.0, `golang.org/x/crypto` v0.48.0. Goose CLI v3.29.0 không phải dependency runtime.
