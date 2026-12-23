# Spec WL-9B3A: sắp xếp danh mục thủ công theo cấp

Loại: tính năng (backend + admin). Chỉ mô tả điều người dùng thấy và làm được.

## Quyết định đã chốt

- Chỉ sắp xếp thủ công trong cùng một cấp (cùng cha). Không có tùy chọn sắp theo tên hoặc ngày tạo.
- Thao tác trên admin: nút lên/xuống, không kéo thả. Dùng được bằng bàn phím.

## Hành vi người dùng thấy

1. Trang Categories hiển thị cây theo thứ tự thủ công. Trong cùng một cấp, danh mục xếp theo thứ tự đã đặt. Hai danh mục cùng thứ tự thì xếp theo tên.
2. Danh mục có sẵn trước khi nâng cấp vẫn hiện theo thứ tự tên như trước. Không mất danh mục nào.
3. Mỗi dòng danh mục có nút "Lên" và nút "Xuống" (en: "Move up", "Move down"), mỗi nút có tên truy cập riêng nêu rõ tên danh mục.
   - Nút "Lên" bị vô hiệu ở danh mục đầu của cấp. Nút "Xuống" bị vô hiệu ở danh mục cuối của cấp.
   - Bấm nút đổi chỗ danh mục với danh mục liền kề trong cùng cấp. Danh mục con đi theo cha. Danh mục khác cấp không bị ảnh hưởng.
   - Dùng được bằng phím Tab, Enter, Space. Sau khi đổi chỗ, tiêu điểm vẫn ở nút vừa bấm (hoặc nút còn dùng được nếu nút đó vừa bị vô hiệu), và danh sách báo thay đổi cho trình đọc màn hình.
   - Khi lưu lỗi, danh sách giữ thứ tự cũ và hiện thông báo lỗi.
4. Danh mục mới tạo xuất hiện ở cuối cấp của nó.
5. Đổi cha của một danh mục (sửa Parent category) đưa danh mục xuống cuối cấp mới.
6. Xóa danh mục không làm các danh mục còn lại đổi thứ tự tương đối.
7. Chỉ người có quyền quản lý danh mục (`categories.manage`) mới thấy và dùng được nút Lên/Xuống. Người chỉ có quyền đọc vẫn thấy thứ tự nhưng không có nút. Yêu cầu đổi thứ tự không có quyền hoặc thiếu CSRF bị từ chối như các thao tác sửa khác.
8. Các nơi khác dùng danh sách danh mục (chọn Parent, chọn category trong form Content) hiển thị cùng thứ tự cây.

## Chuỗi giao diện (en và vi, namespace taxonomy)

- en: "Move up", "Move down", "Move {{name}} up", "Move {{name}} down", "Order updated", "Could not change order".
- vi: "Lên", "Xuống", "Chuyển {{name}} lên", "Chuyển {{name}} xuống", "Đã cập nhật thứ tự", "Không thể đổi thứ tự".

## Nghiệm thu

1. Cây danh mục trả về theo thứ tự thủ công trong từng cấp, cùng thứ tự thì theo tên.
2. Dữ liệu có sẵn sau nâng cấp vẫn hiện theo thứ tự tên, không mất dòng nào.
3. Đổi chỗ lên/xuống trong một cấp chạy đúng. Ở đầu/cuối cấp, nút tương ứng bị vô hiệu. Con đi theo cha. Cấp khác không đổi.
4. Danh mục mới nằm cuối cấp. Đổi cha đưa danh mục xuống cuối cấp mới.
5. Không có quyền `categories.manage` hoặc thiếu CSRF: từ chối. Người chỉ đọc không thấy nút.
6. Thao tác hoàn toàn bằng bàn phím, có tên truy cập, có thông báo khi thành công và khi lỗi. Chuỗi en và vi đầy đủ.
7. Test backend (service, repository integration, handler) cho thứ tự mặc định, đổi thứ tự, cùng cấp, dữ liệu cũ; `go test` pass.
8. `taxonomy.test.tsx` cập nhật; lint, tsc, vitest pass.
9. `docs/taxonomy.md` bỏ câu "chưa có thứ tự sắp xếp tay" và ghi hành vi mới.
