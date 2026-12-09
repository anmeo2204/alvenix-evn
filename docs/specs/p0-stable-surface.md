# Spec WL-7E13: P0 khóa hợp đồng starter (stable surface)

Loại: docs. Không đổi code, route, schema hay hợp đồng HTTP/identity.

## Mục tiêu

Chốt trong docs bề mặt ổn định của starter để consumer fork biết phần nào không được đổi và phần nào được mở rộng. Làm trước harden/ops (P2), admin tham chiếu (P1) và P3.

## Phạm vi file

| File | Thay đổi |
| --- | --- |
| `docs/baseline.md` | Thêm mục "Hướng starter" và mục "Stable và mở rộng được". Giữ nguyên các mục hiện có |
| `docs/README.md` | Thêm dòng trỏ tới hai mục mới trong bảng "Hợp đồng sống" (chỉ sửa mô tả dòng Trạng thái chuẩn) |

Không tạo tài liệu mới ngoài file spec này.

## Nội dung cần ghi trong `docs/baseline.md`

### 1. Hướng starter (starter B)

- golang-core là starter cho dự án CMS: consumer fork lấy identity, RBAC, envelope HTTP, session/CSRF làm nền, rồi thêm module nghiệp vụ.
- Quyết định giữ nguyên (nhắc lại, trỏ tới tài liệu nguồn, không viết lại): cookie session, không JWT, không CORS, không DI container, không Redis; module ba lớp; API không tự migration, không đọc `.env`.
- Thứ tự phase: **P0 → P2 → P1 → P3**.
  - P0: khóa hợp đồng (card này).
  - P2: harden/ops.
  - P1: admin tham chiếu.
  - P3: các việc sau cùng.
  - Tên đầy đủ của P1/P2/P3 lấy từ card Parent "[Roadmap] golang-core starter (B → ops → admin ref)". Nếu Parent không mô tả, chỉ ghi nhãn phase, không bịa phạm vi.

### 2. Stable và mở rộng được

Hai bảng, mỗi dòng gồm: khu vực, mức, quy tắc cho fork, tài liệu nguồn.

**Stable** (đổi là breaking, phải cập nhật README và docs cùng lúc theo [extending](extending.md)):

| Khu vực | Gồm | Nguồn |
| --- | --- | --- |
| Identity | Cookie `golang_core_session`, login/me/logout, schema `users`/`sessions`, mật khẩu, rate limit | `identity.md` |
| RBAC | Catalog permission, system role, bootstrap, middleware, route quản lý role | `rbac.md` |
| HTTP envelope | Prefix `/api/v1`, `{"data"}`, `{"error":{code,message,details?},"request_id"}`, mã lỗi, request ID | `http.md` |
| Session/CSRF | `X-CSRF-Token` + `Origin` khớp `APP_ORIGIN` cho mutation đã đăng nhập | `identity.md` |

**Ổn định shape, mở rộng có doc** (route và shape field hiện có không đổi nghĩa; được thêm field/route/giá trị mới nếu ghi vào doc module):

| Khu vực | Gồm | Nguồn |
| --- | --- | --- |
| Content | CRUD, soft delete, vòng đời draft/scheduled/published/archived, `/public/contents` | `content.md` |
| Taxonomy | Category, tag, liên kết content, ngoại lệ X1 | `taxonomy.md` |
| Media | Upload/library/worker, local và S3 | `backend/docs/media-library.md`, `media-worker.md` |

Quy tắc mở rộng cho consumer (ghi dưới bảng, ngắn):
- Thêm bằng module mới theo [extending](extending.md); không sửa hành vi module stable.
- Thêm field vào response chỉ ở dạng additive; không đổi tên/xóa/đổi kiểu field đang có.
- Permission mới thêm vào catalog; không đổi tên permission hiện có.
- Mọi mở rộng cập nhật doc module tương ứng trong cùng thay đổi.

## Việc cần làm (cho Developer)

1. Đọc `identity.md`, `http.md`, `rbac.md`, `content.md`, `taxonomy.md`, `backend/docs/media-library.md` để bảng "Stable" và "Mở rộng" khớp thực tế. Mọi chi tiết trong bảng phải kiểm chứng được từ tài liệu hoặc code; không thêm quy ước mới.
2. Sửa `docs/baseline.md` như trên. Giữ nguyên các mục "Hợp đồng giữ nguyên khi thêm module", "Việc cố ý chưa làm", "Thứ tự khi bắt đầu một module".
3. Sửa dòng "Trạng thái chuẩn" trong `docs/README.md`.
4. Kiểm tra link tương đối trong các file đã sửa còn trỏ đúng.

## Không làm

- Không đổi route, envelope, identity, RBAC, schema, migration.
- Không viết màn content/taxonomy/media trong `admin/`.
- Không thêm tính năng, test code hay script.

## Acceptance

1. `docs/baseline.md` nêu mục tiêu starter B và thứ tự phase P0→P2→P1→P3.
2. `docs/baseline.md` có mục "stable vs extendable" cho consumer fork, đúng phân loại: identity/RBAC/HTTP envelope/session-CSRF là stable; content/taxonomy/media là ổn định shape, mở rộng có doc.
3. `docs/README.md` phản ánh mục mới; mọi link tương đối trong file sửa còn hợp lệ.
4. `git diff --stat` chỉ gồm file dưới `docs/`; không có thay đổi trong `backend/` hay `admin/`.

## Kiểm thử

Chỉ docs, tier fast không cần chạy test Go/admin. Kiểm tra: `git diff --stat` chỉ chạm `docs/`, và duyệt link tương đối (ví dụ `grep -o '\](\([^)]*\))'` rồi kiểm tra file tồn tại).

## Giả định

- Mục mới đặt trong `baseline.md` (theo card), không tách file riêng.
- Tài liệu viết bằng tiếng Việt như phần còn lại của `docs/`.
- Nội dung P1/P2/P3 chỉ lấy từ card Parent; chưa đọc được từ card này.
