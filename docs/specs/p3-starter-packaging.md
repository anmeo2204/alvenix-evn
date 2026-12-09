# Spec WL-0BB4: P3 đóng gói starter (fork checklist + smoke)

Loại: docs. Không đổi code, route, schema, script hay hợp đồng HTTP/identity.

## Mục tiêu

Consumer fork repo và chạy được vòng đầu (cấu hình, migrate, seed, đăng nhập, một luồng content) trong một buổi, chỉ bằng một tài liệu dẫn đường. Tài liệu trỏ sang nguồn chuẩn, không chép lại.

## Bối cảnh đã kiểm tra

- Đã có: `docs/baseline.md` (P0, có phân loại stable/mở rộng theo `docs/specs/p0-stable-surface.md`), `docs/extending.md` (bảng "Điểm vào" + checklist card module), README gốc (lệnh DB/Goose/seed/CLI), `admin/README.md` mục "Việc chỉnh đầu tiên" (brand), `backend/scripts/smoke.py` và `admin` `test:smoke`/`test:integration` (tầng integration, cần `golang_core_test`).
- Chưa có: một chỗ gom thứ tự "fork → chạy được" và một smoke tay ghi lệnh + kỳ vọng.
- **Cập nhật sau kiểm tra:** admin tham chiếu hiện có Users, Roles/Permissions, Content (`/contents`), Categories/Tags và Media (`/media`); `baseline.md` và `content.md` đã ghi như vậy. Smoke content chạy **qua API (bắt buộc)** và **qua admin `/contents` (đối chiếu)**. Không viết thêm màn nào.

## Quyết định

1. Tạo **một** file mới `docs/starter.md` (tiếng Việt như phần còn lại của `docs/`) chứa fork checklist, bảng phân biệt tài liệu và smoke path. Không tách nhiều file.
2. Phần "day-1 extend" (tuỳ chọn trong card): chỉ một mục ngắn trong `starter.md` liệt kê các bước và link vào `extending.md` (bảng "Điểm vào", "Checklist giao card module"). Không chép bảng, không tạo module skeleton code.
3. Smoke tay dùng `make dev` + trình duyệt (admin) + `curl` với cookie jar (API content). Không thêm script. `scripts/smoke.py` và Playwright chỉ được nhắc như tầng integration có sẵn (xem `docs/testing.md`), không thay cho smoke tay.

## Phạm vi file

| File | Thay đổi |
| --- | --- |
| `docs/starter.md` | Tạo mới, các mục bên dưới |
| `docs/README.md` | Thêm một dòng `Starter` vào bảng "Hợp đồng sống" hoặc ngay dưới đoạn mở đầu. Giữ nguyên các dòng hiện có |
| `docs/baseline.md` | Thêm một câu/liên kết tới `starter.md` trong mục "Hướng starter" (nếu mục đã có từ P0) hoặc đầu file. Không viết lại nội dung |
| `README.md` (gốc) | Thêm một dòng ở đầu trỏ tới `docs/starter.md` cho người fork. Không đổi nội dung lệnh |
| `admin/README.md` | Chỉ thêm link tới `docs/starter.md` ở mục "Việc chỉnh đầu tiên" nếu cần. Không sửa bước brand đang đúng |

Không đụng `backend/`, `admin/src`, migration, Makefile, CI.

## Nội dung `docs/starter.md`

### 1. Hai nhóm tài liệu

Bảng ngắn: **Stable contracts** (identity, RBAC, HTTP envelope, session/CSRF, content/taxonomy/media shape; nguồn `baseline.md`, `identity.md`, `rbac.md`, `http.md`, `content.md`, `taxonomy.md`, media) so với **Reference admin** (`admin/` shell: Users, Roles/Permissions, brand, menu; nguồn `admin/README.md`). Ghi rõ: fork được thay admin; API contract thì không đổi nghĩa. Lấy phân loại từ `baseline.md`, không bịa mới.

### 2. Fork checklist (thứ tự, mỗi bước có link nguồn)

| # | Bước | Nguồn chuẩn |
| --- | --- | --- |
| 1 | Fork/clone, giữ `docs/`, đổi tên module Go nếu cần (nêu rủi ro: import path `golang-core/backend`; chỉ ghi nếu Developer kiểm chứng được cách an toàn, nếu không ghi "ngoài phạm vi starter") | `backend/go.mod` |
| 2 | Brand: `admin/src/config/brand.ts` (`name`, `tagline`, `version`); logo `admin/public/brand/{logo,logo-white,mark}.svg` và `admin/public/favicon.svg`, giữ nguyên tên file | `admin/README.md` "Việc chỉnh đầu tiên" |
| 3 | Env: copy `.env.example` → `.env` (gốc) và `backend/.env.example` → `backend/.env`; biến bắt buộc `DATABASE_URL`; `APP_ORIGIN` là origin admin (`make dev` tự đặt); `TAILSCALE_IP` tuỳ chọn. API không tự đọc `.env` | README gốc "Cấu hình", "Chạy dev" |
| 4 | PostgreSQL local: role/database riêng, không dùng account quản trị | README gốc "PostgreSQL local" |
| 5 | Migration: cài Goose v3.29.0, `goose -env=none up`, `status`. Không chạy Down trên DB có dữ liệu | README gốc "Goose CLI và SQL migrations" |
| 6 | Bootstrap RBAC: `go run ./cmd/rbac-bootstrap` (bắt buộc sau migrate, trước khi dựa vào role `admin`/`editor`/`viewer`) | README gốc "RBAC bootstrap", `rbac.md` |
| 7 | Seed local: `SEED_ADMIN_PASSWORD` (≥ 8 ký tự, nhập bằng prompt ẩn), `APP_ENV=development`, rồi `go run ./cmd/db-seed`. Tạo `admin@alvenix.vn` với role `developer`. Ghi: đổi email seed là sửa code `UserSeeder` hay dùng `create-user` + `rbac-bootstrap -admin-email`; chọn đường đã có sẵn trong docs | README gốc mục seed, `identity.md`, `rbac.md` |
| 8 | Chạy: `make dev`, mở `http://localhost:5173` (không `127.0.0.1`, không `:8080`) | README gốc "Chạy dev" |
| 9 | Kiểm tra fast trước khi commit: lệnh trong `docs/testing.md` | `docs/testing.md` |
| 10 | Việc **không** làm khi fork ở vòng đầu: bật CORS, JWT, migrate lúc startup, token ở `localStorage`; multi-tenant, marketplace module, redesign shell | `baseline.md`, `extending.md` "Việc không làm" |

Mỗi bước ghi kỳ vọng một dòng (ví dụ bước 5: `goose status` liệt kê mọi migration ở `backend/migrations/` là Applied).

### 3. Smoke path

Điều kiện: bước 3–8 xong, `make dev` đang chạy. Bảng gồm cột: bước, lệnh/thao tác, kỳ vọng.

| # | Bước | Kỳ vọng |
| --- | --- | --- |
| S1 | `curl -sS http://127.0.0.1:8080/health` và `/ready` (đúng đường dẫn lấy từ `docs/http.md`) | 200 |
| S2 | Admin: mở `http://localhost:5173` | chuyển tới `/auth/login` |
| S3 | Đăng nhập `admin@alvenix.vn` + `SEED_ADMIN_PASSWORD` | vào trang chủ; menu tài khoản có Sign out |
| S4 | Admin `/users` | thấy danh sách user, có `admin@alvenix.vn` |
| S5 | Admin `/roles` và `/permissions` | thấy role `developer`, `Administrator`, `User` (và `admin`/`editor`/`viewer` sau bootstrap) |
| S6 | API content (`curl` + cookie jar): login qua `POST /api/v1/auth/login` với header `Origin: <APP_ORIGIN>`, lấy `data.csrf_token`; `POST /api/v1/contents` (header `X-CSRF-Token`, `Origin`) tạo `draft` | 201, `status: draft` |
| S7 | `POST /api/v1/contents/<id>/publish` rồi `GET /api/v1/public/contents/<slug>` **không cookie** | publish 200; public 200 |
| S8 | `POST /api/v1/contents/<id>/unpublish` rồi lặp public GET | unpublish 200; public 404 |
| S9 | Sign out ở admin (hoặc `POST /api/v1/auth/logout` với CSRF) | 204; `GET /api/v1/auth/me` trả 401 |

Ghi cách truyền mật khẩu mà không lộ qua history (prompt ẩn, `read -r -s`), không dán token/cookie thật vào docs. S6 phải dùng body JSON đúng field của `content.md` (lấy từ tài liệu, không đoán). Thêm ghi chú: luồng content của admin chưa có UI nên kiểm bằng API.

Cuối mục: trỏ sang smoke tự động (`backend/scripts/smoke.py`, `npm run test:smoke`, `npm run test:integration`) kèm điều kiện của `docs/testing.md` (cần `golang_core_test`, chạy tuần tự, thiếu prerequisite là blocked).

### 4. Day-1 extend (ngắn)

5–7 dòng: chốt API → tạo ba package module → nối dây `cmd/api/main.go` + `internal/app/routes.go` → migration riêng → test không cần DB → cập nhật doc. Mỗi dòng link `extending.md`.

## Việc cần làm (cho Developer)

1. Đọc `docs/baseline.md`, `docs/extending.md`, `docs/testing.md`, `docs/http.md`, `docs/content.md` (route, body, field), `docs/identity.md`, README gốc (các mục đã trích), `admin/README.md`, `Makefile`, `.env.example`, `backend/.env.example`.
2. Viết `docs/starter.md` đúng cấu trúc trên. Mọi lệnh, đường dẫn, tên biến phải khớp file thực tế. Không thêm quy ước mới.
3. Chạy smoke S1–S9 nếu có PostgreSQL local dev hợp lệ và quyền theo `docs/testing.md`. Nếu không, **không** tạo database/cài tool; ghi trong báo cáo "smoke chưa chạy thực, lệnh suy ra từ docs" và để Developer/QA xác nhận sau.
4. Thêm link ở `docs/README.md`, `docs/baseline.md`, `README.md` gốc (và `admin/README.md` nếu cần).
5. Kiểm tra link tương đối trong mọi file đã sửa trỏ tới file tồn tại.
6. Khi gặp phát biểu cũ trong README gốc mâu thuẫn với code/docs khác (ví dụ "13 permission", "sáu migration" khi `docs/rbac.md` nói 23 permission và `backend/migrations/` có nhiều hơn sáu file; mô tả smoke ở README gốc), **không sửa ở card này**: liệt kê trong báo cáo kết quả để tạo card riêng. Riêng `starter.md` phải tránh nêu con số dễ lỗi thời; dùng "mọi migration trong `backend/migrations/`".

## Không làm

- Multi-tenant, marketplace module, redesign shell, màn content/taxonomy/media trong `admin/`.
- Module skeleton code, script mới, thay đổi `Makefile`, CI, test code.
- Sửa nội dung kỹ thuật của docs hiện có ngoài các dòng link ở mục "Phạm vi file".
- Chép lại nội dung nguồn chuẩn; chỉ trỏ link.

## Acceptance

1. `docs/starter.md` có fork checklist/day-1 (brand `brand.ts` + logo, env, migration, bootstrap, seed local, chạy) theo thứ tự, mỗi bước có kỳ vọng và link nguồn.
2. `docs/starter.md` phân biệt stable contracts với reference admin và nói rõ admin chưa có UI content.
3. Smoke path S1–S9 ghi rõ lệnh/thao tác và kỳ vọng; lệnh khớp docs nguồn. Báo cáo nêu smoke đã chạy thực hay chưa.
4. `README.md` gốc, `docs/README.md` và `docs/baseline.md` trỏ đúng tới `docs/starter.md`; link tương đối hợp lệ.
5. `git diff --stat` chỉ gồm `docs/**`, `README.md`, và (nếu có) `admin/README.md`; không có thay đổi mã, migration, Makefile hay CI. Không có secret/credential trong docs.

## Kiểm thử

Docs-only, tier fast: không cần test Go/admin. Kiểm `git diff --stat`, kiểm link tương đối (file đích tồn tại), `grep` không có mật khẩu/token thật. Smoke tay chỉ chạy khi có prerequisite sẵn (xem Việc cần làm 3).

## Giả định

- Một file `docs/starter.md`, tiếng Việt, theo mẫu P0.
- P0 (`docs/specs/p0-stable-surface.md`) đã hoặc sẽ có mục "Hướng starter" trong `baseline.md`; nếu chưa có, chỉ thêm một dòng link ở đầu file.
- Email seed `admin@alvenix.vn` và password env là cách seed hiện có; không đổi code seed.

## Sửa sau kiểm tra (bản `docs/starter.md` đã có trong HEAD e1c3dc3)

Developer sửa `docs/starter.md`, không viết lại từ đầu:

1. Mục 1: thay đoạn "Admin tham chiếu của bản commit gốc chỉ có Users và Roles/Permissions... có thể chưa có ở bản bạn fork" bằng: admin tham chiếu gồm Users, Roles/Permissions, Content, Categories/Tags, Media; link `baseline.md`. Không nêu "P1".
2. Mục 3: thêm cột/dòng kiểm qua admin cho S6–S8 (`/contents`: tạo draft, publish, unpublish; kỳ vọng khớp trạng thái API). Xóa câu "S6 đến S8 qua API là đường kiểm duy nhất" và đoạn "nếu bản fork đã có màn đó". Giữ lệnh `curl`.
3. Chạy smoke S1–S9 nếu có prerequisite (testing.md). Nếu không, ghi trong báo cáo "chưa chạy thực". Không tạo DB hay cài tool.
4. Commit: `starter.md` và các dòng link nằm trong commit gộp e1c3dc3 (76 file, gồm `backend/`, `admin/`). Không viết lại lịch sử. Developer ghi chú trong báo cáo rằng tiêu chí 5 được kiểm bằng `git diff` của riêng các file thuộc card (`docs/starter.md`, `docs/specs/p3-starter-packaging.md`, dòng link ở `README.md`, `docs/README.md`, `docs/baseline.md`); commit mới của card chỉ chứa `docs/` và `README.md`.
5. Không sửa số liệu cũ ở README gốc ("13 permission", "sáu migration", "năm binary"); liệt kê trong báo cáo để tạo card riêng.
