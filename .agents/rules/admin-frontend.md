# Admin frontend

Phạm vi: `admin/`.

## Thiết kế Lumi (bắt buộc cho mọi UI Admin)

Template Lumi (đường dẫn trong `admin/AGENTS.md`) là chuẩn thiết kế. Làm UI mới hoặc sửa UI cũ đều bám theo.

- Dùng component có sẵn trong `@/components/ui`, `@/components/DataTable`, `@/layout` trước. Không tự dựng `<button>`, `<input>`, `<select>`, `<textarea>`, `<table>` thô khi đã có `Button`, `Input`, `Select`, `Textarea`, `DataTable`.
- Thiếu component thì tra `admin/TEMPLATE_MAP.md`, mở đúng demo trong template và copy phần đó vào `src/components/ui` (kèm dependency trực tiếp). Không tự nghĩ kiểu mới, không import từ template.
- Màu, bề mặt, bo góc, bóng đổ đi qua token (`bg-surface`, `text-foreground`, `border-border`, `bg-primary`). Không hard-code hex hay màu Tailwind thô.
- Trang dùng `PageHeader`, nhóm nội dung dùng `Card`/`Panel`, thông báo dùng `Alert`/`Toast`, trạng thái dùng `Badge`, tải dữ liệu dùng `Skeleton`. Khoảng cách và cỡ chữ theo thang của template.
- Hỗ trợ light/dark và i18n (vi, en) ngay từ đầu; mọi nhãn qua `t()`.

### Quy ước cụ thể (đã rà theo Lumi)

- Trang danh sách: `PageHeader` (nút ở `action`, tự nhỏ `sm`) rồi một `Card` gồm `Toolbar` lọc, `LoadState`, `Table` hoặc `EmptyState`, chân trang `flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3`. Mẫu: `features/users/UsersList.tsx`, `features/staff/StaffList.tsx`.
- Nhiều `Card` xếp dọc cách nhau `space-y-6`. Trường trong form cách nhau `space-y-4`. Hàng lọc dùng `gap-3`. `CardHeader` luôn có `subtitle`.
- Ngày: dùng `DatePicker` (`value: Date`), đổi với chuỗi API bằng `fromISODate` / `toISODate` (`lib/dates.ts`), hiển thị bằng `formatDMY` (dd/mm/yyyy). Không dùng `<input type="date">`.
- Xác nhận: `ConfirmModal` + `useConfirm` (`components/ConfirmModal.tsx`), nút nguy hiểm dùng `danger: true`. Không dùng `window.confirm` / `window.alert`. Lỗi thao tác báo bằng toast (`useToast`).
- Modal có form: nút đặt ở `footer` (Hủy `variant="outline"` trước, nút chính sau, `form="<id form>"`), không đặt trong thân modal.
- Nút: mỗi nhóm chỉ một nút `primary`. Hủy là `outline`. Thao tác trên dòng bảng: `ViewAction` hoặc nút icon `size="icon-sm" variant="ghost"` có `aria-label`; thao tác chính của dòng dùng `variant="soft" size="sm"`.
- Trạng thái dùng `Badge` (`variant="dot"` cho trạng thái bản ghi). Tải dữ liệu dùng `LoadingRows` / `LoadState`.
- Ngoại lệ có chủ đích: ô chọn ca trong lưới phân ca dùng `<select>` gốc vì lưới có hàng trăm ô; vẫn phải dùng token màu và vòng focus.

## Menu

- Các chức năng Phân ca (roster, staff, calendar, rosterreport) nằm ở cấp một của sidebar, không gom vào group. Access và Content vẫn giữ group.
- Mỗi module khai báo `menuItems` trong `features/<module>/menu.ts` (hoặc `registration.ts`) và `src/data/menu.ts` chỉ nối các mảng đó.
- Mỗi `key` menu phải có nhãn trong `locales/{vi,en}/nav.json` (đã có test kiểm).

## Form

- Mỗi ô nhập dùng `Field` (`@/components/ui`), gồm `label`, `htmlFor` và `id` khớp trên control (lấy id từ `useId()`). Đây là cách template dựng form: `Label` có `mb-1.5` tạo khoảng cách giữa nhãn và ô.
- Không bọc chữ và `Input` trong một `<label className="block ...">` tự dựng. `space-y-*` không tạo khoảng cách cho text node, nên nhãn dính sát ô nhập.
- Control không nhận `id` (ví dụ `Select`) thì vẫn bọc trong `Field` để có nhãn và khoảng cách, và giữ `aria-label` trên control.

## Danh sách (bảng)

- Bảng nào có trang chi tiết thì truyền `to` cho `Tr` (`@/components/DataTable`). Khi đó bấm vào bất kỳ chỗ nào trên dòng cũng mở chi tiết; link, nút và ô nhập trong dòng vẫn giữ hành động riêng của chúng.
- Cột đầu giữ `RowLink` (tiêu đề) để người dùng bàn phím vẫn mở được bản ghi.
- Cột cuối là cột thao tác: `ActionsTh` ở đầu bảng, mỗi dòng có `<Td className="text-right">` chứa ít nhất `ViewAction`. Thao tác khác của dòng (sửa, xóa, khôi phục) đặt cùng cột này.
- Mẫu: `features/roles/RolesPage.tsx`, `features/users/UsersList.tsx`, `features/content/ContentList.tsx`.

## Kiểm thử

- Không chạy Playwright (`test:smoke`, `test:integration`, script chụp màn hình) khi task chưa cần kiểm thử frontend end-to-end. Lý do: tốn thời gian và token.
- Mặc định chỉ kiểm bằng `npx tsc -p tsconfig.json --noEmit`, `npx eslint <phạm vi>` và `npx vitest run`.
- Chỉ chạy Playwright khi người dùng yêu cầu, hoặc khi QA cuối nhánh theo [Kiểm thử](../../docs/testing.md).
- Nếu bỏ qua Playwright, ghi rõ trong báo cáo rằng chưa chạy.
