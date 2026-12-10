# Spec WL-10C3: Media, thùng rác (khôi phục, xóa vĩnh viễn) và xem variants

Loại: feature (`backend/` media + `admin/` + tài liệu). Người dùng đã duyệt đưa phần backend còn thiếu vào card này (card gốc ghi "thiếu API thì dừng"). Spec này được xóa hoặc rút gọn sau khi giao; hợp đồng thật nằm ở `backend/docs/media-library.md`, `backend/MEDIA.md`, `docs/rbac.md`, `docs/baseline.md`, `admin/README.md`.

## Hiện trạng đã đối chiếu code

| Việc | Có sẵn? | Ghi chú |
| --- | --- | --- |
| Khôi phục | Có: POST `/media/:id/restore`, quyền `media.restore` | 200 Media `private`; 409 nếu hết hạn, đã purge, thiếu/hỏng byte |
| Danh sách đã xóa | **Không**: mọi query đọc có `deleted_at IS NULL` | Thêm mới |
| Xóa vĩnh viễn | **Không**: chỉ worker `recover-media` purge, và chỉ sau `retention_until` | Thêm mới |
| Variants | **Không**: chỉ GET `/media/:id/variants/:variant` (phát file) | Thêm route liệt kê metadata |

Nhãn variant do worker cố định: `thumbnail-v1`, `resize-v1`, `webp-v1` (chỉ ảnh `ready`).

## Quyết định (đổi thì báo lại)

1. **Không thêm permission mới.** Tránh đổi catalog RBAC và chạy lại `rbac-bootstrap` (mặt RBAC là stable surface). Ánh xạ, theo đúng mẫu Content (`undelete`/`purge`/`deleted` đều dùng `content.delete`):
   - GET `/media/deleted`: `media.restore`.
   - DELETE `/media/:id/purge`: `media.delete`.
   - GET `/media/:id/variants`: `media.read`.
   Cả `media.delete` và `media.restore` chỉ role `admin` có. Phương án khác: permission riêng `media.purge`; tốn thêm bootstrap và migration dữ liệu role.
2. **Xóa vĩnh viễn bỏ qua thời hạn lưu 30 ngày** (người dùng chủ động, có Modal xác nhận). Vẫn giữ các chặn an toàn của worker: không còn Content live tham chiếu, không có job `running` còn lease. Đã purge thì 404.
3. **Danh sách đã xóa** gồm Media có `deleted_at IS NOT NULL AND purged_at IS NULL`, kể cả đã quá `retention_until` (UI hiện "Expired", tắt nút Restore, vẫn cho xóa vĩnh viễn). Sắp `deleted_at DESC, id`.
4. **Variants chỉ trả metadata an toàn**: `variant`, `mime`, `bytes`. Không trả `storage_backend`, key, checksum (docs cấm lộ storage field).
5. Khôi phục không cần xác nhận (hoàn tác được). Media khôi phục về `private`; UI nói rõ.
6. Không làm: chọn nhiều, xóa hàng loạt, "dọn sạch thùng rác", lọc trong thùng rác, xem variant của media chưa ready, sửa shell (`RequireAuth`, `PermissionGate`, `src/lib/api/`).

## Backend

### Hợp đồng HTTP (thêm vào `backend/docs/media-library.md`)

Tất cả dưới `/api/v1`, envelope và `Cache-Control: no-store` như các route media khác.

- `GET /media/deleted`: session + `media.restore`. Query `page`, `per_page` (như `GET /media`, tối đa 100). Trả `data.items` (Media như list cộng `deleted_at`, `retention_until`) và `data.pagination`. Route tĩnh đăng ký trước `/:id` (Gin đã chạy được với `/media/folders`).
- `DELETE /media/:id/purge`: session + CSRF + `media.delete`. 204. Xóa object gốc và variant đã publish ở đúng backend ghi nhận, xác nhận đã mất, rồi đặt `purged_at`. 404: id không tồn tại, còn live (chưa xóa mềm), hoặc đã purge. 409: còn Content live tham chiếu, đang có job `running` còn lease, hoặc row đang bị khóa. Lỗi storage: 500, tombstone giữ nguyên để thử lại (worker hoặc gọi lại).
- `GET /media/:id/variants`: session + `media.read`. Trả mảng `[{variant, mime, bytes}]` sắp theo `variant`, chỉ Media live + `ready` (mảng rỗng với PDF/document). 404 nếu Media không live. Tải byte vẫn qua route `/variants/:variant` có sẵn.

### Code (ranh giới ba lớp hiện có, `internal/modules/media/`)

- `library.go`: thêm `LibraryRepository.ListDeleted`, `ListVariants`; thêm `Library.ListDeleted`, `Library.PurgeNow(ctx, id)`, `Library.Variants`. `PurgeNow` dùng lại logic xóa object và xác minh ở `Library.Purge`: tách phần "xóa object của claim rồi `claim.Purge`" thành hàm dùng chung để không nhân đôi, giữ `OperationTimeout`.
- `postgres/lifecycle.go`: `ClaimLifecycle` hiện chỉ có `purge bool` và đòi `retention_until<=now`. Thêm cách yêu cầu "purge ngay" (ví dụ tham số mode) mà **không đổi hành vi đường worker**. Điều kiện eligible cho purge-ngay: `deleted_at IS NOT NULL AND purged_at IS NULL`. Giữ kiểm tra Content live và lease job trong cùng transaction với khóa row.
- `postgres/library.go`: query `ListDeleted` (đếm + trang), `ListVariants` (`media_variants` join `media` live + ready, bỏ key/backend).
- `mediahttp/library.go`: đăng ký ba route, ánh xạ lỗi vào envelope hiện có (`media.NotFound()`, `media.Conflict()`). Với `purge`, `ErrUnavailable` của claim → 409 hoặc 404 theo bảng trên; kiểm tra id UUID → 400.
- Không migration (cột `deleted_at`, `retention_until`, `purged_at` đã có từ `20261124000100`). Không đổi `go.mod`.

### Test backend (fast, không cần DB)

Mở rộng `library_test.go`, `lifecycle_test.go`, `http_test.go` theo fake repository hiện có (cập nhật fake cho interface mới):
- `ListDeleted`: validate page/per_page, trang rỗng trả `[]` không phải `null`.
- `PurgeNow`: xóa đúng key gốc + variant rồi mới `Purge`; lỗi Delete/Exists thì không commit; còn Content live → 409; lease còn hạn → 409; media live hoặc đã purge → 404; **purge-ngay chấp nhận chưa hết retention** trong khi `Library.Purge` (worker) vẫn bỏ qua đến hạn.
- `Variants`: chỉ ready, không lộ backend/key, id sai → 400.
- HTTP: quyền từng route (403 thiếu quyền, 401 chưa đăng nhập, CSRF cho purge), mã trạng thái, `Cache-Control: no-store`.
- Test SQL/race trên PostgreSQL thuộc tầng engine (`IDENTITY_TEST_DATABASE_URL`, xem `docs/testing.md`): viết nếu repo đã có mẫu tương tự, nhưng developer **không tự chạy**; ghi "engine chưa chạy" trong báo cáo.

## Admin (`admin/src/features/media/`)

### `api.ts`

Thêm, mỗi hàm truyền `requiredPermission` đúng route:

```ts
export interface DeletedMedia extends Media { deleted_at: string; retention_until: string }
export interface MediaVariant { variant: string; mime: string; bytes: number }
listDeletedMedia(page, signal)  // GET /media/deleted?page=&per_page=20            media.restore
restoreMedia(id)                // POST /media/:id/restore -> Media                  media.restore
purgeMedia(id)                  // DELETE /media/:id/purge, expectedStatus: 204     media.delete
listVariants(id, signal)        // GET /media/:id/variants -> MediaVariant[]        media.read
mediaVariantUrl(id, variant)    // /api/v1/media/:id/variants/:variant (như mediaFileUrl)
```

`Media`, `MediaQuery`, `listMedia`, `buildRefs`, `mediaFileUrl` giữ nguyên.

### Thùng rác: `MediaTrash.tsx` (mới), route `/media/trash`

- `registration.tsx`: thêm route `requiredPermission: 'media.restore'`. Không thêm mục sidebar (`mediaMenuItems` không đổi).
- Lối vào: `ActionLink` "Trash" trong `action` của `PageHeader` ở `MediaLibrary`, chỉ khi `can('media.restore')`, cạnh nút Upload (gộp hai nút trong một `div` flex). Trang thùng rác có `ActionLink` "Back to media".
- Bố trí theo "Bố trí trang" của `admin/README.md`: một `Card` gồm `LoadState`, `EmptyState` hoặc `Table` (Name, Kind, Deleted at, Retention until/Expired `Badge`, hành động), footer tổng số + `Pagination`.
- Restore: nút `aria-label` "Restore {tên}", chỉ khi `can('media.restore')` và chưa hết hạn; không Modal; thành công thì reload và hiện thông báo "restored as private". 409 hiện thông báo cố định (hết hạn hoặc byte không còn).
- Xóa vĩnh viễn: nút "Delete permanently {tên}" chỉ khi `can('media.delete')`; luôn qua `Modal` (nút `tone="danger"`, Cancel `variant="outline"`), nội dung nêu không hoàn tác và bỏ qua thời hạn 30 ngày. Modal đóng khi có lỗi. 409 hiện thông báo cố định (còn content tham chiếu hoặc đang xử lý), 404 reload. Khi gọi API thì vô hiệu hóa nút của hàng.
- Sau thao tác thành công: reload; nếu trang trống và `page > 1` thì lùi một trang.

### Variants: trong `MediaItem.tsx`

- Nút "Variants {tên}" (`variant="outline"`) chỉ cho `kind === 'image' && status === 'ready'`, khi `can('media.read')`. Mở `Modal` liệt kê `listVariants`: nhãn, mime, kích thước, và `<img src={mediaVariantUrl(...)}>` cho PNG/WebP (cookie same-origin, như `mediaFileUrl`). Dùng `LoadState`/`ApiErrorAlert`/`EmptyState` trong Modal. Component có thể tách `MediaVariants.tsx`.

### Ràng buộc với MediaPicker và Content

- Không đổi props và export của `MediaPicker.tsx`, `MediaThumb.tsx`, và các export hiện có của `api.ts` (Content dùng chúng). Chỉ thêm, không đổi chữ ký.
- Chuỗi mới chỉ ở `src/locales/en/media.json`. Không đổi tên truy cập hiện có (label, `aria-label`, chữ nút): test và Playwright tìm theo các tên đó.

## Kiểm thử admin (Vitest)

Quyền:
- `registration.test.tsx`: thêm `['/media/trash', 'media.restore']`; `mediaMenuItems` không đổi.
- `ActionLink` Trash chỉ hiện với `media.restore`; không có quyền thì không gọi `GET /media/deleted`.
- Nút Delete permanently chỉ hiện với `media.delete`; nút Restore chỉ với `media.restore`; nút Variants chỉ với `media.read`, ảnh `ready`.
- `api.ts`: bốn hàm mới đúng `requiredPermission`, method, path, `expectedStatus`.

Luồng xác nhận:
- Delete permanently mở Modal và **chưa** gọi API; Cancel đóng và không gọi; Confirm gọi `DELETE .../purge` đúng một lần rồi reload.
- Restore gọi `POST .../restore` một lần, không Modal.
- Purge 409 hiện thông báo cố định; 404 reload; hàng cuối trang 2 bị purge thì lùi về trang 1.
- Mục hết hạn: Restore bị tắt, Delete permanently còn.
- Variants: Modal gọi `listVariants` và hiện danh sách; rỗng thì `EmptyState`.
- Hồi quy: `media.test.tsx` hiện có và `src/features/content` (dùng MediaPicker) vẫn qua.

## Tài liệu

- `backend/docs/media-library.md`: ba route mới, ánh xạ quyền, tính chất bỏ qua retention, mã lỗi.
- `backend/MEDIA.md`: đoạn Retention thêm purge chủ động.
- `docs/rbac.md`: bảng "Dùng ở" chưa có hàng media; thêm hàng cho `media.delete` (kèm purge), `media.restore` (kèm GET `/media/deleted`), `media.read` (kèm variants). Ma trận admin/editor/viewer không đổi.
- `docs/baseline.md`: bỏ "restore/purge media, variants media" khỏi dòng "Admin chưa có ..." (giữ rich-text, drag-drop); cập nhật dòng `backend/` (media) và `admin/` (Media: thùng rác, variants).
- `admin/README.md`: thêm `/media/trash` nếu có mục liệt kê màn.
- `docs/specs/p1-admin-reference.md`: không sửa (lịch sử).

## Tiêu chí hoàn thành

Backend (`backend/`, fast tier, không đặt `IDENTITY_TEST_DATABASE_URL`): `gofmt -l .`, `go vet ./...`, `unset IDENTITY_TEST_DATABASE_URL && go test ./...`, build các `cmd/*`.

Admin (`admin/`): `npm run typecheck`, `npm run test:unit` (gồm `src/features/media` và `src/features/content`), `npm run lint`, `npm run format:check`, `npm run build`, `npm run test:smoke`.

Thiếu Chromium, `node_modules`, DB thì báo blocked, không tự cài hay tạo. Engine test (PostgreSQL) và smoke thật không thuộc fast; báo rõ chưa chạy.

## Việc cần đảm bảo khi làm

- Hỏi người dùng trước khi commit. Working tree đang có thay đổi chưa commit của card khác (thùng rác content, layout): chỉ stage file của card này.
- Thứ tự: làm sau hai card kiểm chứng và duyệt giao diện; độc lập với card thùng rác content, rich-text, i18n.
- Không đổi: cookie session/CSRF, envelope HTTP, các route media hiện có, schema DB.
- Gặp thêm API thiếu ngoài ba mục trên thì dừng và báo.
