# Admin frontend

Phạm vi: `admin/`.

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
