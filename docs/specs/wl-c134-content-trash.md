# Spec WL-C134: Admin, màn thùng rác Content

Loại: feature (chỉ `admin/` và tài liệu). Không đổi `backend/`: API đã đủ (xem "API sẵn có"). Spec này được xóa hoặc rút gọn sau khi giao; hợp đồng thật nằm ở `docs/content.md`, `docs/baseline.md`, `admin/README.md`.

Lưu ý: `docs/specs/p1-admin-reference.md` (giả định 1) ghi P1 không dựng UI thùng rác vì khi đó chưa có API. API đã có, card này thay thế giả định đó.

## API sẵn có (đã đối chiếu `docs/content.md`, `docs/rbac.md`)

| Việc | Route | Quyền | Ghi chú |
| --- | --- | --- | --- |
| Danh sách đã xóa | GET `/contents/deleted?page=&per_page=` | `content.delete` | Item là content chín field cộng `deleted_at`; sắp `deleted_at DESC` |
| Khôi phục | POST `/contents/:id/undelete` | `content.delete` | 200 content; 404 nếu không còn trong thùng rác. Khác `POST /:id/restore` (archived → draft) |
| Xóa vĩnh viễn | DELETE `/contents/:id/purge` | `content.delete` | 204; 404 nếu chưa xóa mềm hoặc không có; 409 nếu còn media tham chiếu |

Cả ba chỉ đòi `content.delete`: admin có, editor và viewer không. Không cần quyền mới, không chạy lại `rbac-bootstrap`.

## Quyết định (đổi thì báo lại)

1. **Một route `/contents/trash`**, `requiredPermission: 'content.delete'`. Route tĩnh nên không đụng `/contents/:id`.
2. **Lối vào là nút trong `PageHeader` của `ContentList`** (`ActionLink` tới `/contents/trash`, chỉ hiện khi `can('content.delete')`), đặt cạnh nút "New content". Không thêm mục sidebar riêng, nên `contentMenuItems` và `src/data/menu.ts` không đổi. Trang thùng rác có `ActionLink` "Back to content" ở `PageHeader`. Nếu muốn mục sidebar riêng, báo để đổi.
3. **Khôi phục không cần xác nhận** (hoàn tác được, không mất dữ liệu). Sau khi khôi phục, bản ghi biến mất khỏi danh sách và hiện thông báo thành công ngắn.
4. **Xóa vĩnh viễn luôn qua `Modal` xác nhận**, theo mẫu `ContentEdit` (nút `tone="danger" variant="solid"`, nút Cancel). Nội dung nêu rõ không hoàn tác được và nêu tiêu đề bản ghi.
5. **Lỗi purge:** 409 hiện thông báo cố định ("còn media gắn vào, gỡ liên kết trước"), 404 hiện lỗi chung rồi reload danh sách. Lỗi khác hiện qua `ApiErrorAlert`. Modal đóng khi có lỗi (như `remove()` ở `ContentEdit`).
6. Không sửa shell (`RequireAuth`, `PermissionGate`, `src/lib/api/`). Component từ `@/components/ui` và `@/components/DataTable`. Chuỗi mới chỉ ở `src/locales/en/content.json`.
7. Không làm: xem chi tiết bản ghi đã xóa, chọn nhiều hàng, xóa hàng loạt, "dọn sạch thùng rác", lọc/tìm kiếm trong thùng rác.

## Thay đổi

### `admin/src/features/content/api.ts`

Thêm, mỗi hàm truyền `requiredPermission: 'content.delete'`:

```ts
export interface DeletedContent extends Content { deleted_at: string }
export interface DeletedContentPage { items: DeletedContent[]; pagination: Pagination }
listDeletedContents(page, signal)  // GET /contents/deleted?page=&per_page=20
undeleteContent(id)                // POST /contents/:id/undelete -> Content
purgeContent(id)                   // DELETE /contents/:id/purge, expectedStatus: 204
```

`id` đi qua `encodeURIComponent` như `path()` hiện có.

### `admin/src/features/content/ContentTrash.tsx` (mới)

Theo "Bố trí trang" của `admin/README.md`: `PageHeader` (title "Trash", action "Back to content"), một `Card` gồm `LoadState`, `EmptyState` hoặc `Table` (cột Title, Status `Badge`, Deleted at bằng `toLocaleString(i18n.language)`, cột hành động Restore và Delete permanently), footer có tổng số và `Pagination`.

- Tải bằng `useLoad` với `enabled = can('content.delete')`.
- Nút Restore và Delete permanently chỉ hiện khi `can('content.delete')` (trong thực tế trùng quyền vào route, giữ để khớp mẫu `can(...)` ở `ContentEdit` và để test rõ ràng).
- Nút có `aria-label` gồm tiêu đề bản ghi (ví dụ "Restore My post") để test và trình đọc màn hình phân biệt các hàng.
- Đang gọi API thì vô hiệu hóa nút của hàng đó, tránh gửi hai lần.
- Sau restore hoặc purge thành công: reload; nếu trang hiện tại trống mà `page > 1` thì lùi một trang.
- Trạng thái lỗi/tải/trống đủ ba loại, không để trang trắng.

### `admin/src/features/content/registration.tsx`

Thêm `{path: '/contents/trash', element: <ContentTrash />, requiredPermission: 'content.delete'}` vào `contentRoutes`.

### `admin/src/features/content/ContentList.tsx`

Thêm `ActionLink` "Trash" vào `action` của `PageHeader`, bọc bằng `can('content.delete')`. `action` hiện chỉ có một nút, nên gộp hai nút trong một fragment/`div` flex.

### `admin/src/locales/en/content.json`

Khóa mới: `trash`, `trashTitle`, `trashEmpty`, `backToContent`, `deletedAt`, `restore`, `restoreLabel` ("Restore {{title}}"), `restored`, `purge`, `purgeLabel`, `purgeTitle`, `purgeConfirm` (nêu không hoàn tác), `purgeBlocked` (409). Dùng lại `cancel`, `confirm`, `titleField`, `status`, `total`.

## Kiểm thử (unit, Vitest, trong `content.test.tsx` hoặc `contentTrash.test.tsx`)

Phần quyền:
- `registration.test.tsx`: thêm `['/contents/trash', 'content.delete']` vào bảng route/quyền; `contentMenuItems` không đổi.
- Người chỉ có `content.read` không thấy nút Trash ở `ContentList`; có `content.delete` thì thấy.
- Vào `/contents/trash` không có `content.delete` bị chặn bởi `RequirePermission` (theo cách test hiện có), và không gọi `GET /contents/deleted`.
- `api.ts`: ba hàm truyền đúng `requiredPermission`, method, path, `expectedStatus` (mẫu `client.test.ts`/`content.test.tsx`).

Luồng xác nhận và hành động:
- Danh sách hiện đúng hàng, định dạng ngày, tổng số; trống hiện `EmptyState`; lỗi hiện `ApiErrorAlert` có Retry.
- Restore gọi `POST .../undelete` một lần, không mở Modal, hàng biến mất.
- Delete permanently mở Modal và **chưa** gọi API; Cancel đóng Modal và không gọi API; Confirm gọi `DELETE .../purge` đúng một lần rồi reload.
- Purge 409 hiện thông báo cố định, bản ghi vẫn còn; purge 404 reload.
- Hàng cuối của trang 2 bị purge thì lùi về trang 1.

Playwright `test:smoke` (fixture, không cần stack thật): chỉ đảm bảo không vỡ. Nếu `tests/registration.spec.ts` liệt kê route, thêm `/contents/trash`; không bắt buộc viết spec mới.

## Tài liệu

- `docs/content.md`: đoạn mở đầu ("`admin/` có màn Content ...") thêm thùng rác; mục "Khôi phục, xóa vĩnh viễn và danh sách đã xóa" thêm một đoạn ngắn về màn admin (route, quyền, Modal xác nhận purge, 409 do media). Sửa dòng "Hoàn tác | chưa có API khôi phục" trong bảng `archived` và `Xóa mềm` thành `POST /:id/undelete` (đã lỗi thời, mâu thuẫn với mục dưới).
- `docs/baseline.md`, mục "Việc cố ý chưa làm": bỏ "UI thùng rác content" khỏi câu "Admin chưa có UI thùng rác content, restore/purge media, variants media, rich-text và drag-drop" (giữ các mục còn lại).
- `admin/README.md`: nếu có bảng/mục liệt kê màn Content, thêm `/contents/trash`.
- `docs/specs/p1-admin-reference.md`: không sửa (spec lịch sử); đã ghi chú ở đầu spec này.

## Tiêu chí hoàn thành

Chạy trong `admin/` (xem `docs/testing.md`; thiếu `node_modules` hoặc Chromium thì báo blocked, không tự cài):

`npm run typecheck`, `npm run test:unit`, `npm run lint`, `npm run format:check`, `npm run build`, `npm run test:smoke`.

## Việc cần đảm bảo khi làm

- Không sửa `backend/`. Nếu phát hiện API thiếu (ví dụ response list không có `deleted_at`), dừng và báo.
- Hỏi người dùng trước khi commit.
- Thứ tự: làm sau hai card kiểm chứng và duyệt giao diện; độc lập với card media, rich-text, i18n.
