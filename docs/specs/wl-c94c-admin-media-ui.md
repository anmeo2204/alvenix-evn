# Spec WL-C94C: giao diện media trong Admin

Loại: feature (chỉ UI). Phạm vi: thư viện, thư mục, picker, thùng rác, variants trong `admin/src/features/media/` và `media.json` (vi/en). Bố cục tham chiếu là ảnh đính kèm card.

## Đã chốt với người yêu cầu

- Chỉ đổi giao diện bằng dữ liệu API hiện có. Không đổi backend.
- Không làm phần cần backend mới: tab "Missing alt text", "Not used", "Videos", badge "No alt text"/"Not used", kích thước ảnh, thời lượng video, dung lượng đã dùng.
- Không chụp ảnh màn hình khi nghiệm thu.
- Vòng sửa sau khi duyệt bản đầu (ảnh tham chiếu thứ hai và thứ ba; thay quyết định "gom hành động vào menu ..." ban đầu): thêm panel kéo thả upload, thu nhỏ thumbnail, chọn nhiều file có thanh hành động, bấm thẻ mở modal chi tiết. Phần modal cần dữ liệu backend (alt text, "Dùng ở", kích thước ảnh, người tải lên, Thay thế) vẫn bỏ, theo quyết định ban đầu.

## Người dùng thấy gì

### Thư viện media

- Đầu trang: tiêu đề, mô tả ngắn ("Tải lên, sắp xếp và xuất bản các tệp dùng trong nội dung.") và nút "Tải lên" ở góc phải. Nút chỉ hiện khi có quyền upload. Link vào thùng rác giữ nguyên điều kiện quyền.
- Ngay dưới mô tả là panel upload kéo thả. Kéo file vào thì panel đổi sang trạng thái đang nhận file. Bấm panel hoặc Enter/Space mở hộp chọn file, nên bàn phím dùng được. Chọn hoặc thả nhiều file thì tải lần lượt, mỗi file có trạng thái riêng (chờ, đang tải, xong, lỗi kèm lý do) và file lỗi không chặn các file còn lại. Không còn danh sách hay thanh tiến trình ở đầu trang. Mỗi file đang tải hiện ngay trong lưới (đứng đầu, trước các file có sẵn) dưới dạng thẻ có thumbnail loading (skeleton) và thanh tiến trình nằm ngay dưới thumbnail, tiếp theo là tên file và dòng trạng thái (chờ, x%, đang xử lý khi đã gửi hết byte mà server chưa trả lời, xong). Thanh chạy theo số byte đã gửi của file đó, không nhảy lùi, đổi màu lỗi khi lỗi và có tên truy cập kèm tên file. Thẻ xong biến mất khi danh sách tải lại và file thật xuất hiện; thẻ lỗi ở lại với lý do và nút Đóng. Trình đọc màn hình nhận tóm tắt "x/y tệp" qua vùng trạng thái ẩn. Panel chỉ hiện khi có quyền upload. Nút "Tải lên" ở header và panel dùng chung một luồng. Sau khi tải xong danh sách về trang 1 để thấy file mới.
- Hàng thẻ thư mục phía trên danh sách file. Thẻ "Tất cả file" đứng đầu và đang được chọn khi không lọc thư mục. Bấm một thẻ thư mục thì lọc theo thư mục đó, thẻ đang chọn được tô nổi bật. Thẻ chỉ có tên, không hiện số file hay dung lượng.
- Mỗi thẻ thư mục (trừ "Tất cả file") có menu "..." với Đổi tên và Xóa. Có thẻ "Thư mục mới" để tạo thư mục. Các thao tác này giữ hành vi và quyền hiện tại (`media.manage`). Khi không có quyền này, không hiện hàng thư mục và không lọc theo thư mục, giống hiện nay.
- Thanh lọc dạng tab/pill theo loại: Tất cả, Ảnh, PDF, Tài liệu. Lọc trạng thái (sẵn sàng, đang xử lý, lỗi) vẫn dùng được.
- Ô "Tìm file" lọc theo tên, và chọn sắp xếp (mới nhất, cũ nhất, tên, dung lượng). Cả hai chỉ áp dụng cho các file của trang đang hiển thị, và giao diện nói rõ điều đó.
- Nút chuyển lưới/danh sách. Mặc định là lưới. Chế độ danh sách hiện cùng thông tin trên từng dòng.
- Thẻ file: lưới `grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr))` với khoảng cách hàng 1.5rem, cột 1.25rem (số cột theo chiều rộng, thumbnail không quá sát nhau; cùng lưới ở thư viện, thùng rác và picker). Thumbnail tỉ lệ 4:3, ảnh phủ kín khung (object-cover), bo góc nhẹ và có viền `border-border` để tách khỏi nền. Thẻ được chọn có ring primary, thẻ có focus bàn phím có vòng focus. Tên file, dòng phụ "loại · dung lượng". Trạng thái (đang xử lý, lỗi) và nhãn "Riêng tư/Công khai" hiện dạng nhãn nhỏ ở góc dưới trái thumbnail. File không phải ảnh hiện ô biểu tượng theo loại (PDF, tài liệu). Thẻ không còn các nút Xuất bản/Xóa/Chuyển thư mục nằm sẵn.
- Chọn nhiều file: mỗi thẻ có ô chọn ở góc trên trái thumbnail. Ô hiện khi rê chuột vào thẻ hoặc khi đã có ít nhất một thẻ được chọn, và luôn hiện trên màn hình cảm ứng. Thẻ được chọn có viền nổi bật và ô được tích. Bấm ô chọn không mở modal.
- Bấm thẻ phụ thuộc chế độ. Khi chưa có file nào được chọn, bấm vào khung thẻ (thumbnail hoặc vùng thẻ) mở modal chi tiết. Khi đã có ít nhất một file được chọn (đang ở chế độ chọn), bấm vào khung thẻ chỉ bật/tắt chọn file đó và không mở modal. Muốn mở modal lúc đang chọn thì bấm vào tên file (tiêu đề), và tên file luôn mở modal ở cả hai chế độ. Tên file là liên kết/nút có thể focus bằng bàn phím và mở modal bằng Enter. Bỏ chọn hết thì quay về chế độ không chọn.
- Khi có file được chọn, thanh hành động hiện ở giữa, nằm trong khung danh sách ngay dưới lưới file (trên phần phân trang/tổng số), không đè lên nội dung và không cố định theo màn hình. Khi vị trí đó nằm dưới mép dưới màn hình (danh sách dài, người dùng chưa cuộn tới), thanh bám ở mép dưới màn hình và đi theo khi cuộn. Khi cuộn tới cuối lưới thì thanh về vị trí của nó trong khung danh sách. Thanh không bao giờ rời khung danh sách khi cuộn lên quá đầu danh sách. Thanh có "N file đã chọn", nút "Chuyển tới" (mở danh sách thư mục, gồm "Không thư mục"), "Tải xuống", "Xóa", và "Bỏ chọn". Thanh nổi bật hơn nền trang: nền, viền và bóng lấy từ màu chủ đạo (primary) của theme đang kích hoạt qua token, đổi đúng khi đổi theme sáng/tối hoặc màu theme, chữ đạt tương phản đọc được. Nút theo quyền: Chuyển tới cần `media.update` và `media.manage`, Xóa cần `media.delete`, Tải xuống cần `media.read`. Xóa là xóa mềm và hỏi xác nhận có nêu số file. Mỗi hành động chạy trên từng file đã chọn. Nếu một số file lỗi, các file còn lại vẫn được xử lý, thông báo nêu số file lỗi, và các file lỗi vẫn giữ trạng thái được chọn. Hành động xong thì bỏ chọn các file đã xử lý thành công. Đổi bộ lọc, tìm kiếm hoặc trang thì bỏ chọn. Escape bỏ chọn khi không có menu/modal đang mở.
- Bấm thẻ (tên hoặc thumbnail) mở modal chi tiết, xem mục "Modal chi tiết" bên dưới. Menu "..." trên thẻ không còn, mọi hành động nằm trong modal hoặc thanh hành động.
- Phân trang bằng số trang như hiện nay, kèm tổng số file.
- File đang tải lên hoặc xử lý tự cập nhật trạng thái như hiện nay.

### Modal chi tiết

- Hai cột, modal lớn hơn bản trước: chiếm gần hết chiều rộng và chiều cao cửa sổ trình duyệt (chừa lề nhỏ), trên màn hình rộng lớn hơn nhiều so với bản đầu. Bên trái là vùng xem trước: ảnh được căn giữa cả chiều ngang và chiều dọc trong vùng, hiện vừa khung, không bị cắt và không bị kéo giãn, kể cả ảnh đứng, ảnh ngang và ảnh nhỏ (ảnh nhỏ không phóng to quá kích thước gốc). File PDF và tài liệu hiện ô biểu tượng theo loại cùng tên. Mũi tên trái/phải chuyển sang file trước/sau trong danh sách đang hiển thị, dưới ảnh có "3 / 36" (vị trí trên tổng số file của bộ lọc hiện tại). Phím mũi tên trái/phải cũng chuyển file. Mũi tên bị tắt ở file đầu và cuối của trang đang tải.
- Bên phải, đầu cột: tên file, dòng phụ "loại · dung lượng", nút đóng. Escape và bấm nền tối đóng modal, focus trả về thẻ đã mở. Focus bị giữ trong modal khi mở.
- Mục "Liên kết": ô hiển thị đường dẫn tuyệt đối tới file và nút "Sao chép liên kết", báo "Đã sao chép" khi xong. File công khai dùng đường dẫn công khai. File riêng tư không có liên kết sao chép, thay bằng dòng giải thích cần xuất bản để có liên kết, kèm nút Xuất bản nếu có quyền `media.publish`. Có nút Hủy xuất bản cho file công khai.
- Mục "Chi tiết": Thư mục (có thể đổi bằng danh sách chọn nếu có quyền), Loại (ví dụ Ảnh (JPG), PDF), Dung lượng, Trạng thái, Hiển thị (Riêng tư/Công khai), Ngày tải lên. Không hiện kích thước ảnh và người tải lên vì API chưa có.
- Mục "Variants": cho ảnh đã sẵn sàng và có quyền đọc, dùng lại hành vi variants hiện tại.
- Chân modal: "Xóa" (xóa mềm, hỏi xác nhận, sau khi xóa modal chuyển sang file kế tiếp hoặc đóng nếu hết) và "Tải xuống". Không có "Thay thế" và không có ô alt text, "Dùng ở", vì cần backend mới.
- Cột phải cuộn riêng khi nội dung dài. Trên màn hình hẹp, modal chuyển thành một cột: xem trước ở trên, thông tin ở dưới.

### Thùng rác

- Dùng cùng thẻ lưới và thanh công cụ như thư viện, chỉ ở dạng lưới.
- Mỗi thẻ có Khôi phục và Xóa vĩnh viễn (thẻ nhỏ gọn như thư viện, nút nằm trong thẻ hoặc menu "...", Developer chọn cách ít thay đổi DOM nhất). File bản cũ không có hạn lưu giữ vẫn không khôi phục được và giữ cách báo hiện tại. Xóa vĩnh viễn vẫn hỏi xác nhận.

### Picker (chọn media trong Content)

- Cùng kiểu thẻ, thumbnail nhỏ và thanh lọc/tìm kiếm với thư viện. Bấm thẻ vẫn chọn như hiện nay, không mở modal chi tiết và không có thanh hành động hàng loạt. Giữ nguyên hành vi: chọn ảnh đại diện, thêm/bớt/sắp xếp thứ tự gallery, Lưu và Hủy, giữ nguyên các liên kết media khác (attachment).

### Trạng thái chung (mọi màn media)

- Đang tải: skeleton có dạng thẻ thay cho chữ "đang tải".
- Rỗng: thông báo rõ. Phân biệt "chưa có file" với "không có file khớp bộ lọc/tìm kiếm" và có cách xóa bộ lọc.
- Lỗi: thông báo lỗi kèm nút thử lại, như hiện nay.
- Trên mobile, thanh công cụ và hàng thư mục không gây cuộn ngang. Hàng thư mục cuộn ngang trong chính nó. Số cột lưới giảm theo chiều rộng.
- Bàn phím: mọi điều khiển, ô chọn, thẻ file, thanh hành động, panel kéo thả và thẻ thư mục dùng được bằng Tab/Enter/Space. Escape đóng menu hoặc modal và trả focus về phần tử đã mở. Ô chọn có tên truy cập kèm tên file. Số file đã chọn được thông báo cho trình đọc màn hình. Thẻ thư mục đang chọn báo trạng thái cho trình đọc màn hình. Mỗi nút trong thẻ có tên truy cập kèm tên file.

## Ràng buộc

- Dùng component trong `admin/src/components/ui` và token màu có sẵn, không hard-code màu. Thiếu component thì copy đúng phần cần từ template theo `admin/TEMPLATE_MAP.md`, không import từ template.
- Chuỗi mới có khóa en. Khóa vi thêm vào `media.json` (vi/en) vì đây là namespace chính.
- Giữ nguyên hành vi và quyền: upload, thư mục, xóa mềm/khôi phục/xóa vĩnh viễn, variants, xuất bản, `media.read/upload/update/delete/restore/publish/manage`.
- Không sửa backend, không đổi `features/media/api.ts` (hợp đồng API), không thêm dependency. Thanh tiến trình upload cần số byte đã gửi, mà `fetch` không cung cấp. Cho phép mở rộng `apiUpload` trong `admin/src/lib/api/` theo hướng cộng thêm: tham số tùy chọn báo tiến trình, truyền qua cơ chế gửi file cho phép đọc tiến trình. Khi không truyền tham số này, hành vi cũ giữ nguyên (CSRF, cookie, quyền `requiredPermission`, mã trạng thái mong đợi, định dạng lỗi, hủy yêu cầu). Cập nhật `client.test.ts` cho phần mở rộng. Dùng component `Progress` có sẵn trong `components/ui`.
- Cập nhật test nếu đổi DOM hoặc nhãn.

## Nghiệm thu

1. Các màn thư viện, thư mục, thùng rác, picker, variants có giao diện thống nhất như mô tả trên và hành vi cũ không đổi.
2. Có skeleton, trạng thái rỗng (hai loại) và lỗi ở mọi màn media. Bố cục dùng được từ màn hình hẹp tới rộng, không cuộn ngang trang.
3. Điều khiển dùng được bằng bàn phím và có tên truy cập; quyền ẩn đúng các nút.
4. Bấm khung thẻ mở modal khi chưa chọn, chỉ bật/tắt chọn khi đang chọn, bấm tên file luôn mở modal. Thanh hành động nằm trong khung danh sách, bám mép dưới màn hình chỉ khi chưa cuộn tới nó, và nổi bật theo màu theme.
5. Upload có thanh tổng và thanh riêng từng file chạy theo byte thật, ảnh trong thumbnail phủ kín không viền.
6. Panel kéo thả, thumbnail nhỏ, chọn nhiều với thanh hành động, và modal chi tiết hoạt động như mô tả trên, hành vi cũ (upload, xóa mềm, xuất bản, variants, chuyển thư mục) không mất.
7. `media.test.tsx`, `mediaTrash.test.tsx`, `api.test.ts` và test content dùng picker pass.
8. `lint`, `tsc` và `vitest` pass trong `admin/`.
