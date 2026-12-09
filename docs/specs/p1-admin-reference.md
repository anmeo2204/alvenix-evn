# Spec WL-323F: P1 admin tham chiếu Content → Taxonomy → Media

Loại: feature (chỉ `admin/`). Không đổi route, schema hay hợp đồng HTTP của `backend/`. Mục tiêu là chứng minh pattern "API đã có → gắn một trang", không phải UX CMS đầy đủ. Sau khi giao, hợp đồng thật nằm ở `docs/baseline.md` và `admin/README.md`; spec này được xóa hoặc rút gọn.

## Giả định đã chốt (đổi thì báo lại)

1. **Dependency P2**: chỉ cần P2 cho hai việc ngoài phạm vi UI này (restore xóa mềm, throttle `/public/*`). Spec P2 (`docs/specs/p2-backend-ops.md`) chưa merge: `docs/content.md` vẫn ghi chưa có hoàn tác xóa mềm. P1 **không** dựng UI "thùng rác" (`undelete`, `purge`, `GET /contents/deleted`). Content: xóa mềm có nút Delete, không có màn khôi phục. Các tính năng còn lại của P1 chạy trên API đã có.
2. **Link media ↔ content dùng API sẵn có** `GET/PUT /contents/:id/media` (body `{"media":[{"media_id","role","position"}]}`, role `featured|gallery|attachment`, tối đa một `featured`, PUT thay toàn bộ danh sách). Route đã có trong `contenthttp/handler.go` nhưng chưa nằm trong `docs/content.md`; spec này yêu cầu bổ sung doc (mục Tài liệu). Picker chỉ cho gắn role `featured` và `gallery`; `attachment` không làm.
3. **Không sửa shell**: không đổi `RequireAuth`, `PermissionGate`, client `src/lib/api/`. `apiUpload` đã có sẵn cho upload.
4. **Không import template Lumi** (xem `admin/AGENTS.md`). Component dùng từ `src/components/ui` (đã có `Select`, `Modal`, `Pagination`, `Tabs`, `Badge`, `Input`, `Textarea`, `DatePicker`, `FileUpload`...). Thiếu thì copy đúng phần cần, không copy page demo.
5. Chuỗi UI mới chỉ ở `src/locales/en/*.json` (namespace mới `content`, `taxonomy`, `media`), ngôn ngữ khác dùng fallback.
6. Theo pattern Users/Roles hiện có: `LoadState`, hook load theo `AbortSignal` (`useUserLoad`/`useRoleLoad`), form dùng `ApiError.details` để hiện lỗi từng field, 409 hiện message cố định.

## Cấu trúc file

Một module một thư mục, giống `features/roles/`:

```
admin/src/features/content/   api.ts  registration.tsx  ContentList.tsx  ContentForm.tsx  ContentMedia.tsx  ContentTaxonomy.tsx  ContentLifecycle.tsx  content.test.tsx
admin/src/features/taxonomy/  api.ts  registration.tsx  CategoriesPage.tsx  TagsPage.tsx  taxonomy.test.tsx
admin/src/features/media/     api.ts  registration.tsx  MediaLibrary.tsx  MediaPicker.tsx  media.test.tsx
```

Tên file chỉ là gợi ý; giữ đúng ranh giới thư mục và pattern `api.ts` + `registration.tsx` (`xxxRoutes: AppRoute[]`, `xxxMenuItems: MenuItem[]`). Developer được gộp/tách component nếu đơn giản hơn.

Đăng ký: spread `contentRoutes`, `taxonomyRoutes`, `mediaRoutes` vào `appRoutes` ở `src/routes.tsx`; spread menu items vào `src/data/menu.ts`; thêm key vào `src/locales/en/nav.json`. Mở rộng `src/registration.test.tsx` theo thứ tự route mới.

## Giai đoạn 1: Content

Route và quyền (khớp `docs/rbac.md`):

| Route admin | Quyền để vào route (`requiredPermission`) | Ghi chú |
| --- | --- | --- |
| `/contents` | `content.read` | List: lọc `status` (4 giá trị), `category_id`, `tag_id`, phân trang `page`/`per_page` |
| `/contents/new` | `content.create` | Form `title`, `slug`, `body` (Textarea thường, không rich-text) |
| `/contents/:id` | `content.read` | Xem/sửa; field và nút sửa chỉ hiện khi có `content.update` |

`api.ts` gọi: `GET/POST /contents`, `GET/PATCH/DELETE /contents/:id`, sáu POST chuyển trạng thái. Mỗi hàm truyền `requiredPermission` đúng quyền backend như `roles/api.ts`.

Lifecycle tối thiểu, hiển thị theo `status` hiện tại và chỉ khi có `content.publish` (bảng nguồn ở `docs/content.md`, mục "Chuyển trạng thái"):

| Trạng thái | Nút |
| --- | --- |
| `draft` | Publish, Schedule (nhập `scheduled_at` tương lai), Archive |
| `scheduled` | Publish, Reschedule, Cancel schedule, Archive |
| `published` | Unpublish, Archive |
| `archived` | Restore (về draft) |

Delete (`content.delete`) có xác nhận. Sau mỗi transition, thay state bằng content trả về (không reload mù). 409/404 hiện lỗi và tải lại bản ghi. PATCH không gửi `status`.

Taxonomy và Media gắn trong form edit (làm sau khi Giai đoạn 2 và 3 xong, xem dưới): hai phần "Categories/Tags" (`GET/PUT /contents/:id/categories|tags`) và "Media" (`GET/PUT /contents/:id/media`).

## Giai đoạn 2: Taxonomy

| Route admin | Quyền | Ghi chú |
| --- | --- | --- |
| `/categories` | `categories.read` | Hiển thị cây từ `GET /categories/tree` (thụt lề theo cấp, không drag-drop). Create/Edit/Delete chỉ hiện khi có `categories.manage`. Form: `name`, `slug`, `parent_id` (Select từ cây, loại chính nó và con cháu khi sửa) |
| `/tags` | `tags.read` | Danh sách phân trang `GET /tags`, create/edit/delete khi có `tags.manage` |

Lỗi 409 hiện đúng ba message cố định của API (slug trùng, cycle, có con). Không tự sinh slug từ name (backend không tự chuyển đổi). Trong form content, chọn nhãn cho phép đọc với `content.read` (GET liên kết chỉ cần quyền content); danh sách ứng viên lấy từ `GET /categories/tree` / `GET /tags` nên cần `categories.read` / `tags.read`. Thiếu quyền thì ẩn bộ chọn tương ứng và chỉ hiển thị nhãn hiện có, không báo lỗi 403.

## Giai đoạn 3: Media

| Route admin | Quyền | Ghi chú |
| --- | --- | --- |
| `/media` | `media.read` | Library: `GET /media` phân trang, lọc `kind`, `status`, `folder_id`. Lưới/bảng đơn giản. Ảnh preview qua `GET /media/:id/file` (cần session) |
| (trong `/media`) | `media.upload` | Upload bằng `apiUpload('/media', file)`; sau thành công thêm vào danh sách. Giới hạn 16 MiB, lỗi 400 hiện thông báo |
| (trong `/media`) | `media.manage` | Folders: `GET /media/folders`, tạo/đổi tên/xóa. Không có `media.manage` thì ẩn cây folder và lọc folder |
| (trong `/media`) | `media.update`, `media.delete`, `media.publish` | Rename/move, delete (409 khi còn content tham chiếu), publish/unpublish. Chỉ làm khi gọn; nếu không, ghi rõ phần bỏ vào kết quả |

`MediaPicker` (modal dùng lại list `GET /media?status=ready&kind=image`): chọn một ảnh `featured` và nhiều `gallery`, sắp thứ tự bằng `position` (nút lên/xuống, không drag-drop). Lưu qua `PUT /contents/:id/media` (cần `content.update`), gửi cả danh sách. Cần `media.read` để mở picker; thiếu thì chỉ hiển thị `media_id` hiện có.

Ngoài phạm vi: restore/purge media, variants UI, S3 config, chèn token `media://` vào body.

## Không làm

Dashboard ops, notification giả, đăng ký/quên mật khẩu, rich-text editor, tìm kiếm, drag-drop, trang public preview, UI thùng rác content, workflow phê duyệt, sửa shell hoặc client API, sửa `backend/`.

## Acceptance

- [ ] Content: list (lọc status/category/tag, phân trang), tạo, sửa, xóa; transition publish, schedule, cancel-schedule, unpublish, archive, restore hoạt động qua cookie và CSRF; nút hiển thị đúng theo `status` và `content.publish`.
- [ ] Taxonomy: category (cây, parent, create/edit/delete) và tag (list, create/edit/delete) cơ bản; 409 hiển thị thông báo; gán category/tag cho content qua PUT liên kết.
- [ ] Media: upload thấy ngay trong library; folder cơ bản; picker gắn `featured`/`gallery` vào content và lưu qua `PUT /contents/:id/media`.
- [ ] Mọi route `/contents*`, `/categories`, `/tags`, `/media` nằm trong `appRoutes` với `requiredPermission` đúng bảng trên, mục menu cùng quyền; user không có quyền không thấy menu và bị chặn route; nút hành động ẩn khi thiếu quyền ghi tương ứng.
- [ ] Không sửa file ngoài `admin/` trừ tài liệu (mục dưới); không import hay copy page/mock từ template.
- [ ] `cd admin && npm run format:check && npm run lint && npm run typecheck && npm run test:unit && npm run build` xanh.

## Kiểm thử (tầng fast, theo `docs/testing.md`)

- Unit/RTL mỗi feature với `fetch` giả, theo `roles.test.tsx`/`users.test.tsx`: render theo quyền (có/không), header `X-CSRF-Token` trên mutation, hiển thị lỗi `ApiError` và 409, các nhánh nút lifecycle theo status, upload gọi đúng multipart, PUT media gửi đúng body.
- `registration.test.tsx` cập nhật: thứ tự `appRoutes` mới, mỗi route đúng `requiredPermission`, menu lọc theo quyền (`filterMenu`).
- Không chạy Playwright, `test:integration`, Vite QA hay database ở tầng này; để QA cuối nhánh.

## Tài liệu cần cập nhật

- `docs/baseline.md`: sửa dòng `admin/` và mục "Việc cố ý chưa làm" (đã có UI content/taxonomy/media).
- `docs/content.md`, `docs/taxonomy.md`: bỏ câu "chưa có màn hình trong `admin/`"; `docs/content.md` thêm mục route `GET/PUT /contents/:id/media` (hiện chưa có doc).
- `admin/README.md`: bỏ "chưa có UI content/taxonomy/media", thêm các feature vào bảng nếu phù hợp.

## Thứ tự giao

Một PR theo ba commit: Content → Taxonomy → Media, rồi nối phần gắn nhãn và gắn media vào form Content. Dừng và báo lại nếu cần sửa `backend/`, client API hoặc shell.
