# Spec WL-22F3: tự sinh slug từ tên/tiêu đề

Loại: tính năng (admin). Chỉ mô tả điều người dùng thấy và làm được.

Hiện chưa có hàm tạo slug nào trong repo. Ba form có ô Slug nhập tay: Content (Title), Tag (Name), Category (Name). Backend giữ nguyên quy tắc slug `^[a-z0-9-]+$`, tối đa 255 ký tự.

## Quyết định đã chốt

- Áp dụng cho cả ba form: Content, Tag, Category. Dùng chung một hàm tạo slug.
- Chỉ tự sinh khi **tạo mới**. Form sửa bản ghi có sẵn không tự đổi slug khi sửa tên/tiêu đề, để không làm hỏng đường dẫn đã công khai.
- Backend không đổi: không tự chuyển đổi slug phía server, API vẫn nhận slug do client gửi.

## Hành vi người dùng thấy

1. Ở form tạo mới, khi gõ vào ô Title (Content) hoặc Name (Tag, Category), ô Slug tự cập nhật theo từng ký tự gõ.
2. Cách sinh slug:
   - chữ hoa thành chữ thường;
   - bỏ dấu tiếng Việt và dấu phụ khác (ví dụ "Bài viết đầu tiên" thành `bai-viet-dau-tien`; `đ`/`Đ` thành `d`);
   - mọi nhóm ký tự không phải chữ hoặc số (khoảng trắng, dấu câu, ký hiệu) thành một dấu `-`;
   - không có `-` ở đầu hoặc cuối, không có hai `-` liền nhau;
   - cắt tối đa 255 ký tự, không để `-` ở cuối sau khi cắt;
   - tên chỉ gồm ký tự không chuyển được (ví dụ chỉ có emoji hoặc chữ ngoài bảng Latin) cho slug rỗng.
3. Người dùng vẫn sửa được ô Slug bất cứ lúc nào, như hiện nay.
   - Từ lúc người dùng gõ hoặc dán vào ô Slug, slug không bị ghi đè nữa khi tiếp tục gõ tên/tiêu đề.
   - Nếu người dùng xóa sạch ô Slug, ô lại tự theo tên/tiêu đề.
4. Slug tự sinh có thể trùng slug đã có. Khi lưu, lỗi 409 hiện như hiện nay (thông báo slug đã tồn tại) và người dùng sửa slug tay rồi lưu lại. Không tự thêm hậu tố số.
5. Form sửa bản ghi có sẵn: ô Slug hiện slug đang lưu, không tự đổi khi sửa tên/tiêu đề. Người dùng vẫn sửa tay được.
6. Ô Slug bị khóa (không có quyền tạo/sửa) vẫn khóa như hiện nay, không tự cập nhật.
7. Trình đọc màn hình: ô Slug giữ nhãn hiện có, không có thông báo riêng khi slug tự đổi.
8. Không có chuỗi giao diện mới, không cần key en/vi mới.

## Nghiệm thu

1. Form tạo Content, Tag, Category: gõ tên/tiêu đề thì Slug cập nhật theo, đúng các quy tắc ở mục 2. Có test cho: chữ hoa, tiếng Việt có dấu và `đ`, dấu câu và khoảng trắng liền nhau, `-` đầu/cuối, chuỗi dài hơn 255, chuỗi chỉ có ký tự không chuyển được.
2. Slug tự sinh luôn khớp `^[a-z0-9-]+$` (hoặc rỗng).
3. Sau khi sửa tay Slug, gõ tiếp tên/tiêu đề không ghi đè Slug. Xóa sạch Slug thì lại tự theo.
4. Form sửa bản ghi có sẵn không tự đổi Slug khi sửa tên/tiêu đề, và vẫn lưu được slug sửa tay.
5. Slug trùng khi lưu vẫn hiện lỗi 409 như cũ.
6. Tạo mới rồi lưu mà không đụng ô Slug thành công với slug tự sinh.
7. Tests cập nhật (`content.test.tsx`, `taxonomy.test.tsx` và test cho hàm tạo slug); lint, tsc, vitest pass.
8. `admin/README.md` ghi một dòng về hành vi tự sinh slug.
