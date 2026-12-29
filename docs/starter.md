# Starter: fork và chạy vòng đầu

Dành cho người fork golang-core. File này chỉ cho thứ tự và kỳ vọng; lệnh đầy đủ và quy tắc nằm ở nguồn được link. Bối cảnh phase: [baseline](baseline.md#hướng-starter-starter-b).

## 1. Hai nhóm tài liệu

| Nhóm | Gồm | Nguồn | Khi fork |
| --- | --- | --- | --- |
| **Stable contracts** | Identity, RBAC, HTTP envelope, session/CSRF (stable); content, taxonomy, media (ổn định shape, mở rộng có doc) | [baseline](baseline.md#stable-và-mở-rộng-được), [identity](identity.md), [rbac](rbac.md), [http](http.md), [content](content.md), [taxonomy](taxonomy.md), [media](../backend/docs/media-library.md) | Giữ nghĩa. Chỉ thêm theo [extending](extending.md) |
| **Reference admin** | Shell `admin/`: đăng nhập, Users, Roles/Permissions, Content, Categories/Tags, Media, brand, menu | [admin/README.md](../admin/README.md) | Được sửa hoặc thay. Quyền luôn do backend quyết định |

Admin tham chiếu gồm Users, Roles/Permissions, Content (`/contents`), Categories/Tags và Media (`/media`); chi tiết ở [baseline](baseline.md) và [admin/README.md](../admin/README.md). Smoke content bên dưới chạy qua API và đối chiếu bằng admin `/contents`.

## 2. Fork checklist

Làm lần lượt. Mỗi bước có một kỳ vọng để biết đã xong.

| # | Bước | Kỳ vọng | Nguồn |
| --- | --- | --- | --- |
| 1 | Clone tại một tag phát hành, giữ lịch sử git và `docs/`, đặt golang-core làm `upstream` (mục 5). Giữ nguyên module Go `golang-core/backend` để merge bản mới không conflict ở mọi file `.go` | `git status` sạch; `git remote -v` có `origin` (dự án) và `upstream` (golang-core) | [mục 5](#5-nhận-bản-cập-nhật-từ-core), `backend/go.mod` |
| 2 | Brand: sửa `admin/src/config/brand.ts` (`name`, `tagline`, `version`). Thay `admin/public/brand/{logo,logo-white,mark}.svg` và `admin/public/favicon.svg`, giữ nguyên tên file | Title trình duyệt và favicon đổi khi chạy bước 8 | [admin/README.md](../admin/README.md#việc-chỉnh-đầu-tiên) |
| 3 | Env: `cp .env.example .env` (gốc) và `cp backend/.env.example backend/.env`; điền `DATABASE_URL` (bắt buộc, không commit). `TAILSCALE_IP` để trống cho localhost. API không tự đọc `.env`, `make dev` đọc giúp | `DATABASE_URL` có trong `backend/.env`; `.env` không nằm trong `git status` | [README gốc: Cấu hình](../README.md#cấu-hình), [Chạy dev](../README.md#chạy-dev) |
| 4 | PostgreSQL local: role và database riêng (`golang_core_app`, `golang_core_dev`), không dùng account quản trị | `psql "$DATABASE_URL" -c 'select 1'` trả một dòng | [README gốc: PostgreSQL local](../README.md#postgresql-local) |
| 5 | Migration: cài Goose v3.29.0, từ `backend/` chạy `goose -env=none up` rồi `goose -env=none status`. Không chạy Down trên DB có dữ liệu | `status` liệt kê mọi migration trong `backend/migrations/` là Applied | [README gốc: Goose](../README.md#goose-cli-và-sql-migrations) |
| 6 | Đăng ký permission: từ `backend/`, `go run ./cmd/permission-sync`. Bắt buộc sau migrate | Exit 0; bảng `permissions` có đủ catalog | [README gốc: Đăng ký permission](../README.md#đăng-ký-permission-cmdpermission-sync), [rbac](rbac.md) |
| 7 | Seed local: `APP_ENV=development`, nhập `SEED_ADMIN_PASSWORD` (từ 8 ký tự) bằng prompt ẩn `IFS= read -r -s SEED_ADMIN_PASSWORD; export SEED_ADMIN_PASSWORD`, rồi `go run ./cmd/db-seed`. Tạo `admin@alvenix.vn` với role `developer`. Muốn email khác thì dùng `create-user` rồi `permission-sync -grant-developer <email>`, không sửa seed | Exit 0; chạy lại không đổi gì | [identity](identity.md), [README gốc](../README.md#identity-opaque-session-cookie), [rbac](rbac.md) |
| 8 | Chạy: từ gốc repo `make dev` (cần `npm ci` trong `admin/` lần đầu) | API `http://127.0.0.1:8080`, admin `http://localhost:5173`. Mở bằng `localhost`, không `127.0.0.1` hay `:8080` | [README gốc: Chạy dev](../README.md#chạy-dev) |
| 9 | Trước khi commit: tier fast | Mọi lệnh fast pass | [testing](testing.md) |
| 10 | Vòng đầu **không** làm: bật CORS, JWT, migrate lúc startup, token ở `localStorage`, multi-tenant, marketplace module, redesign shell | | [baseline](baseline.md), [extending](extending.md#việc-không-làm-trong-core-này) |

## 3. Smoke path (tay)

Điều kiện: bước 3 đến 8 xong, `make dev` đang chạy. Shell Bash/Zsh, cần `curl` và `jq`.

Chuẩn bị biến cho S6 đến S9 (không ghi password, token hay cookie vào docs hoặc history):

```sh
API=http://127.0.0.1:8080/api/v1
ORIGIN=http://localhost:5173          # make dev đặt APP_ORIGIN bằng giá trị này
JAR="$(mktemp)"
printf 'Admin password (hidden): '; IFS= read -r -s PW; printf '\n'
```

| # | Thao tác | Kỳ vọng |
| --- | --- | --- |
| S1 | `curl -sS -o /dev/null -w '%{http_code}\n' $API/health` và `$API/ready` | `200` cho cả hai |
| S2 | Admin: mở `http://localhost:5173` | Chuyển tới `/auth/login` |
| S3 | Admin: đăng nhập `admin@alvenix.vn` với `SEED_ADMIN_PASSWORD` | Vào trang chủ; menu tài khoản có Sign out |
| S4 | Admin: `/users` | Danh sách có `admin@alvenix.vn` |
| S5 | Admin: `/roles` và `/permissions` | Chỉ thấy role `developer` |
| S6 | Đăng nhập API rồi tạo draft (body theo [content](content.md#post)):<br>`CSRF=$(jq -n --arg e admin@alvenix.vn --arg p "$PW" '{email:$e,password:$p}' \| curl -sS -c "$JAR" -H "Origin: $ORIGIN" -H 'Content-Type: application/json' -d @- $API/auth/login \| jq -r .data.csrf_token)`<br>`ID=$(curl -sS -b "$JAR" -H "Origin: $ORIGIN" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d '{"title":"Smoke","slug":"smoke-starter","body":"hello"}' $API/contents \| jq -r .data.id)` | 201, `data.status` là `draft` |
| S7 | `curl -sS -b "$JAR" -X POST -H "Origin: $ORIGIN" -H "X-CSRF-Token: $CSRF" $API/contents/$ID/publish`, rồi `curl -sS -w '\n%{http_code}\n' $API/public/contents/smoke-starter` (không cookie) | publish `200`; public `200` |
| S8 | `.../contents/$ID/unpublish` như S7, rồi lặp GET public | unpublish `200`; public `404` |
| S9 | Admin: Sign out. Hoặc `curl -sS -b "$JAR" -X POST -H "Origin: $ORIGIN" -H "X-CSRF-Token: $CSRF" -w '%{http_code}\n' $API/auth/logout`, rồi `GET $API/auth/me` với cookie đó | logout `204`; `/auth/me` `401` |

Dọn sau smoke: `rm -f "$JAR"; unset PW CSRF`. Bản ghi `smoke-starter` còn lại ở draft; slug bị giữ cho tới khi xóa mềm rồi purge ([content](content.md)). Chạy lại S6 cần slug khác hoặc dọn bản ghi trước.

Đối chiếu qua admin (S6 đến S8): đăng nhập admin, mở `/contents`. Sau S6 thấy bản ghi `Smoke` ở `draft`; sau S7 là `published`; sau S8 trở lại `draft`. Cũng có thể tự tạo, publish và unpublish bản ghi ngay trên `/contents` rồi xem lại qua `GET $API/contents/$ID`; trạng thái hai bên phải khớp.

Smoke tự động nằm ở [testing](testing.md): `backend/scripts/smoke.py`, `npm run test:smoke`, `npm run test:integration` (admin). Chúng cần `golang_core_test` do operator cấp, chạy tuần tự; thiếu prerequisite là blocked, không phải pass. Smoke tay trên không thay chúng.

## 4. Day-1 extend

Khi thêm module nghiệp vụ đầu tiên, theo [extending](extending.md):

1. Chốt API contract bằng [checklist giao card](extending.md#checklist-giao-card-module-cho-agent).
2. Tạo ba package `<tên>/`, `<tên>/postgres/`, `<tên>/<tên>http/` ([quy ước ba lớp](extending.md#quy-ước-ba-lớp)).
3. Nối dây `cmd/api/main.go` và `internal/app/routes.go` ([điểm vào](extending.md#điểm-vào-cho-module-nghiệp-vụ-tiếp-theo)).
4. Migration riêng cho module ([migration theo module](extending.md#migration-theo-module)).
5. Test chạy không cần database ([test](extending.md#test)).
6. Cập nhật doc module và [mục lục docs](README.md) trong cùng thay đổi.

## 5. Nhận bản cập nhật từ core

golang-core phát hành bằng annotated tag theo SemVer (`v0.1.0`, ...). Ở `0.x`, bản minor có thể đổi hợp đồng: đọc ghi chú tag trước khi merge. Dự án là bản clone giữ chung lịch sử với core, không dùng GitHub "Template repository" (mất lịch sử, không merge được).

Tạo dự án một lần:

```sh
git clone git@github.com:anmeo2204/golang-core.git <du-an>
cd <du-an>
git checkout -b main v0.3.0
git remote rename origin upstream
git remote add origin git@github.com:<owner>/<du-an>.git
git remote set-url --push upstream DISABLED   # chặn push nhầm vào core
git push -u origin main
```

Biết khi có bản mới: trên GitHub repo golang-core chọn Watch → Custom → Releases để nhận email mỗi lần phát hành. Kiểm tra tay trong dự án:

```sh
git fetch upstream --tags
echo "đang dùng: $(git describe --tags --abbrev=0 main)"
echo "mới nhất:  $(git tag -l 'v*' --sort=-v:refname | head -1)"
```

Nâng cấp lên tag mới, trên branch riêng:

```sh
git switch -c update/v0.3.0 main
git tag -n30 v0.3.0        # đọc ghi chú phát hành: breaking change, migration
git merge v0.3.0
```

Conflict thường chỉ ở các danh sách đăng ký (route, menu, danh sách migration trong test): giữ cả hai bên. Backup DB trước khi migrate.

Sau merge: chạy tier fast ([testing](testing.md)); nếu có migration mới thì `goose -env=none up` rồi `go run ./cmd/permission-sync` trên DB của dự án.

Giữ merge ít conflict:

- Module nghiệp vụ nằm trong thư mục mới (`backend/internal/modules/<module>/`, `admin/src/features/<module>/`, `docs/<module>.md`). Core không đụng các chỗ đó.
- Chỉ sửa file của core ở điểm đăng ký: wiring trong `backend/internal/app`, `backend/internal/modules/rbac/permissions.go`, `admin/src/routes.tsx`, `admin/src/data/menu.ts`, và các file của fork checklist (brand, env).
- Lỗi của core: sửa trong golang-core, phát hành tag, rồi merge về dự án. Không vá thẳng file core trong dự án.
- Không squash hay viết lại toàn bộ lịch sử `main` của dự án: mất gốc chung với core thì không merge được nữa. Dữ liệu nhạy cảm đưa vào `.gitignore` trước khi commit; lỡ commit thì chỉ xóa đúng đường dẫn đó (`git filter-repo --path <đường dẫn> --invert-paths`).

Phát hành ở core (người bảo trì): test, tag annotated có ghi chú (thay đổi, migration, breaking change cho fork), push tag, rồi tạo GitHub Release để người watch nhận thông báo:

```sh
git tag -a vX.Y.Z -m "golang-core vX.Y.Z ..."
git push origin master vX.Y.Z
gh release create vX.Y.Z --verify-tag --notes-from-tag
```
