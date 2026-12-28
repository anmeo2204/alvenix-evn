# Spec WL-10DF: duyệt giao diện admin bằng mắt và sửa lỗi UX

Loại: development (có phần khảo sát). Phạm vi code: `admin/` (chỉ UI). Làm sau card WL-566F (`docs/specs/verify-password8-admin-layout.md`). Nếu card đó chưa xong hoặc phát hiện lỗi ở `8873c2f`, dùng kết quả của nó làm đầu vào, không chạy lại.

## Mục tiêu

Commit `8873c2f` áp khuôn bố trí chung (xem `admin/README.md`, mục "Bố trí trang") cho content, taxonomy, media, users, roles nhưng chưa ai xem bằng mắt. Card này: (1) duyệt từng trang ở 320, 768, 1024, 1440px và bằng bàn phím, (2) sửa lỗi tiêu đề trang chi tiết user, (3) ghi danh sách vấn đề có ưu tiên, chỉ sửa mục nằm trong khuôn đã ghi.

## Nguồn phải đọc

`admin/AGENTS.md`, `admin/README.md` ("Thêm một trang", "Bố trí trang"), `admin/TEMPLATE_MAP.md`, `docs/testing.md`, skill `frontend-ui-engineering` (checklist: Tab, 4 cỡ, loading/empty/error, token màu, tương phản 4.5:1 / 3:1).

## Ràng buộc

- Chỉ dùng component và token có sẵn (`@/components/ui`, `src/layout`, `src/styles`). Không hard-code màu. Không import từ template (`lumi-fe-core`), không sửa template.
- Giữ nguyên tên truy cập: label, `aria-label`, chữ trên nút. Unit test và Playwright tìm phần tử theo các tên đó.
- `RoleEditor` giữ mọi trình sửa trong DOM và chỉ ẩn bằng CSS để không mất bản nháp khi chuyển role. Không đổi hành vi này (kể cả khi sửa focus/tab order: phần ẩn phải không nhận focus bằng cách ẩn bằng CSS, không bằng unmount).
- Không sửa backend, không đổi hợp đồng API, không thêm dependency.
- Không commit khi chưa hỏi người dùng.

## Phần A. Duyệt giao diện

Môi trường: `make dev` ở gốc repo (API 8080, admin 5173). Đăng nhập bằng admin seed. Đọc `SEED_ADMIN_PASSWORD` từ `backend/.env`, bỏ dấu nháy, không in ra và không ghi vào docs hay log. Login giới hạn 5 lần mỗi email trong 15 phút, nên dùng một phiên và tái sử dụng cookie/trạng thái đã đăng nhập. Trước khi chạy, kiểm tra port 8080/5173 trống; chỉ dừng process của project. Nếu thiếu DB, `node_modules` hay Chromium thì báo blocked, không cài hay tạo mới.

"Bằng mắt" thực hiện bằng Playwright headless (đã cài, Chromium sẵn có): chụp ảnh từng trang ở 320, 768, 1024, 1440px rồi xem ảnh. Ảnh và script tạm để ngoài git (ví dụ `/tmp`), xóa sau khi xong.

Trang cần duyệt (route theo `src/routes.tsx`, đối chiếu menu `src/data/menu.ts`): dashboard/shell (sidebar, header, thu gọn menu ở mobile), content (danh sách, tạo/sửa), taxonomy (category, tag), media (thư viện, upload), users (danh sách, tạo, chi tiết), roles (danh sách, RoleEditor), permissions, login, 404. Với mỗi trang xem đủ trạng thái có thể gây ra: loading, lỗi (`ApiErrorAlert`), trống (`EmptyState`), có dữ liệu, dữ liệu dài (email, tên, slug dài để thử tràn chữ).

Kiểm tra bàn phím mỗi trang: Tab theo thứ tự hợp lý, mọi điều khiển có focus ring nhìn thấy, không có bẫy focus ngoài Modal. Với mọi `Modal` (xác nhận user, xóa content/media/taxonomy, role...): focus vào trong khi mở, Tab/Shift+Tab xoay vòng trong Modal, Escape đóng, focus trả về nút đã mở. Menu mobile và dropdown đóng được bằng Escape.

Điều cần ghi nhận: bố cục vỡ, cuộn ngang, tràn/cắt chữ, bảng không dùng được ở 320px, thiếu hoặc mất focus ring, tương phản dưới ngưỡng ở cả theme sáng và tối nếu đổi được, vùng bấm quá nhỏ trên mobile, thiếu trạng thái loading/lỗi/trống, lệch khuôn so với "Bố trí trang".

## Phần B. Sửa lỗi tiêu đề trang chi tiết user

Triệu chứng: sau khi đổi email và lưu thành công, `PageHeader` vẫn hiện email cũ tới khi tải lại.

Nguyên nhân gốc (đã đọc `admin/src/features/users/UserDetail.tsx`): `UserDetail` lấy `title={load.data?.email ?? t('detail')}` từ `useUserLoad`, còn kết quả `patchUser` được `UserEditor` giữ trong state cục bộ (`setUser(updated)`). `load.data` không đổi sau khi lưu, nên tiêu đề (và `document.title` qua `useDocumentTitle`) cũ.

Hướng sửa tối thiểu: `UserDetail` giữ email hiện hành và truyền `onSaved(updated: User)` xuống `UserEditor`; `mutate` gọi `onSaved` ngay sau `patchUser` thành công. Tiêu đề = email từ `onSaved` nếu có, ngược lại `load.data?.email`. Phải reset khi đổi `id` (route đổi sang user khác) và khi `load.data` mới về (revalidate) thì lấy theo dữ liệu mới nhất. Không đổi chữ/label, không đổi hành vi draft/modal/revalidate hiện có. Developer có thể chọn cách khác nhỏ hơn nếu giữ đúng các điều kiện trên.

Test (thêm vào `users.test.tsx`, theo mẫu test hiện có): đổi email, xác nhận Modal, sau khi lưu thành công `PageHeader` hiện email mới (không còn email cũ) và `document.title` khớp. Test phải fail trước khi sửa. Thêm một ca: chuyển sang user khác thì tiêu đề không giữ email của user trước.

## Phần C. Danh sách vấn đề và phạm vi sửa

Ghi danh sách vào `docs/specs/wl-10df-admin-visual-review.md` mục "Kết quả duyệt" (bảng: trang, cỡ/điều kiện, mô tả, mức, trạng thái đã sửa/để lại). Mức: P1 chặn dùng (vỡ bố cục, không thao tác được bằng bàn phím, mất focus trong Modal), P2 ảnh hưởng rõ (tràn chữ, thiếu focus ring, tương phản), P3 thẩm mỹ.

Chỉ sửa mục thuộc khuôn trong README (vị trí action, cấu trúc Card/Toolbar/Table/footer, `grid gap-6 lg:grid-cols-3`, trạng thái, Badge, định dạng ngày, bố trí nút form) và sửa bằng class/token có sẵn. Mục cần component mới, đổi thiết kế, đổi hành vi hoặc nằm ngoài khuôn thì để lại danh sách kèm mức, không sửa. Mỗi sửa phải kèm test hoặc ghi rõ vì sao chỉ kiểm bằng mắt.

## Kiểm tra (tier fast + smoke fixture)

Chạy tuần tự trong `admin/`: `npm run typecheck`, `npm run test:unit`, `npm run lint`, `npm run format:check`, `npm run build`, `npm run test:smoke`. Theo `docs/testing.md`, không set `IDENTITY_TEST_DATABASE_URL`, không chạy hai bộ nặng cùng lúc; dừng `make dev` trước khi chạy `test:smoke`. Thiếu prerequisite thì báo blocked, không tính pass. Cuối cùng xác nhận không còn process project trên 8080, 5173, 4173 và `git status` chỉ có các file thuộc card.

## Phạm vi ngoài

Backend, `test:integration`, module nghiệp vụ mới, đổi theme/skin, i18n ngoài chuỗi cần cho sửa lỗi, refactor RoleEditor.

## Tiêu chí hoàn thành

1. Lỗi tiêu đề trang chi tiết user đã sửa, có test (fail trước, pass sau), gồm ca đổi user.
2. Đã duyệt mọi trang ở 320/768/1024/1440px và bằng bàn phím (Tab, focus Modal, Escape); danh sách vấn đề có mức ưu tiên, ghi trạng thái từng mục.
3. Mục đã sửa nằm trong khuôn README, không hard-code màu, không import từ template, tên truy cập không đổi, RoleEditor vẫn giữ mọi trình sửa trong DOM.
4. `typecheck`, `test:unit`, `lint`, `format:check`, `build`, `test:smoke` đều qua.
5. Dọn ảnh/script tạm và process; đã hỏi người dùng trước khi commit.

## Kết quả duyệt

Duyệt bằng Playwright headless ở 320/768/1024/1440px trên `make dev` (theme sáng, có thêm dữ liệu dài: email, tên và slug 60+ ký tự không có khoảng trắng). Các trang: login, home, users (danh sách/tạo/chi tiết), roles, permissions, contents (danh sách/tạo/sửa), categories, tags, media, 404. Bàn phím: Tab, Modal (xóa content/category/tag/role, tạo category, revoke sessions), Escape, menu mobile. Chưa kiểm: theme tối, đo tương phản bằng công cụ, trạng thái loading/error trên backend thật (chỉ xem trạng thái trống và có dữ liệu).

| # | Trang | Cỡ / điều kiện | Mô tả | Mức | Trạng thái |
|---|---|---|---|---|---|
| 1 | User detail | mọi cỡ | `PageHeader` hiện email cũ sau khi lưu | P2 | Đã sửa (`UserDetail`, test `page title follows the saved email...`) |
| 2 | User detail, content edit | mọi cỡ | `routeLayout` coi `/users/:id`, `/contents/:id` là 404 vì so khớp chuỗi, nên `<main>` mất padding và header tràn 24px | P1 | Đã sửa (`matchPath`), test `routeLayout.test.tsx` |
| 3 | Mọi trang có tiêu đề dài | mọi cỡ | Tiêu đề `PageHeader` `shrink-0` làm cả trang cuộn ngang | P1 | Đã sửa (truncate + `title`); breadcrumb ẩn dưới `sm` để tiêu đề không bị cắt còn "Us…" |
| 4 | Categories, tags | 320-1024px | Nhãn `sr-only` (absolute) trong cột action nằm ngoài vùng cuộn của `Table`, trang cuộn ngang ~1071px | P1 | Đã sửa (`relative` ở wrapper `Table`) |
| 5 | Content edit | 320-1440px | `fieldset` Categories/Tags không co lại, tên dài tràn | P2 | Đã sửa (`min-w-0`, `overflow-wrap:anywhere`) |
| 6 | Mọi trang, mobile | 320px | Menu sidebar mở không đóng bằng Escape | P2 | Để lại: đổi hành vi `Sidebar`, ngoài khuôn |
| 7 | Modal có `onClose` không ổn định (roles delete) | desktop | `SheetModal` đặt effect theo `onClose`, nên mỗi lần render lại nó chụp lại "phần tử trước đó" nằm trong Modal. Sau Escape focus rơi về `body` thay vì nút Delete role. Các Modal khác (content, category, tag, user) trả focus đúng | P2 | Để lại: sửa `SheetModal` (giữ `onClose` trong ref), ngoài khuôn |
| 8 | Users, contents (bảng) | 320px | Cột email/title dài không xuống dòng, phải cuộn ngang trong Card (không vỡ trang) | P3 | Để lại |
| 9 | Header | 320px | Nút icon 36-44px, dưới 44px khuyến nghị cho vùng bấm | P3 | Để lại: thuộc shell |
| 10 | Mọi Modal đã thử | desktop | Focus vào trong khi mở, Tab/Shift+Tab xoay vòng, Escape đóng | - | Đạt |
| 11 | Mọi trang | 4 cỡ | Không cuộn ngang trang sau sửa; RoleEditor giữ nguyên DOM | - | Đạt |

Dữ liệu thử tạo trên DB dev: đã xóa content, category, tag. User `wl10df-xxxx…@very-long-domain-example.test` còn lại vì API không có xóa user (405).
