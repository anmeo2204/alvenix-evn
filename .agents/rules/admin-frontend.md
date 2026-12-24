# Admin frontend

Phạm vi: `admin/`.

## Form

- Mỗi ô nhập dùng `Field` (`@/components/ui`), gồm `label`, `htmlFor` và `id` khớp trên control (lấy id từ `useId()`). Đây là cách template dựng form: `Label` có `mb-1.5` tạo khoảng cách giữa nhãn và ô.
- Không bọc chữ và `Input` trong một `<label className="block ...">` tự dựng. `space-y-*` không tạo khoảng cách cho text node, nên nhãn dính sát ô nhập.
- Control không nhận `id` (ví dụ `Select`) thì vẫn bọc trong `Field` để có nhãn và khoảng cách, và giữ `aria-label` trên control.

## Kiểm thử

- Không chạy Playwright (`test:smoke`, `test:integration`, script chụp màn hình) khi task chưa cần kiểm thử frontend end-to-end. Lý do: tốn thời gian và token.
- Mặc định chỉ kiểm bằng `npx tsc -p tsconfig.json --noEmit`, `npx eslint <phạm vi>` và `npx vitest run`.
- Chỉ chạy Playwright khi người dùng yêu cầu, hoặc khi QA cuối nhánh theo [Kiểm thử](../../docs/testing.md).
- Nếu bỏ qua Playwright, ghi rõ trong báo cáo rằng chưa chạy.
