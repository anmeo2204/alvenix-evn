# Spec WL-8212: trang đăng nhập admin theo Lumi Login V1

Loại: feature (UI). Phạm vi code: `admin/` (`src/components/auth/{LoginView,AuthLayout}.tsx`, `src/features/identity/LoginRoute.tsx`, `src/locales/{vi,en}/auth.json`). Không sửa backend, không đổi hợp đồng API, không thêm dependency.

## Nguồn phải đọc

`admin/AGENTS.md` (template chỉ đọc, không import, không sửa), `admin/TEMPLATE_MAP.md`, `docs/testing.md`. Template V1: `lumi-fe-core/src/pages/auth/LoginPage.tsx` (`AuthLayout variant="split"`), `components/auth/AuthShowcase.tsx`.

## Người dùng thấy gì

Trang `/auth/login` dạng chia đôi (Login V1 của Lumi):

- Màn hình rộng: bên trái là khung thương hiệu, bên phải là form đăng nhập. Khung thương hiệu có logo, tiêu đề lớn kèm cụm từ đổi luân phiên (`showcaseTitle` + `showcaseWord1..3`), mô tả ngắn, ba dòng điểm nổi bật (`showcaseFeat1..3`) và dòng bản quyền ở cuối. Nền khung có họa tiết đường mảnh theo tông màu chủ đạo.
- Màn hình hẹp (điện thoại): không ẩn nội dung nào. Khung thương hiệu xếp phía trên form, form ở dưới, cuộn dọc bình thường, không tràn ngang.
- Góc trên bên phải luôn có nút đổi sáng/tối và chọn ngôn ngữ, bấm được ở cả hai cỡ màn hình.
- Form giữ nguyên nội dung hiện tại: tiêu đề "Chào mừng trở lại" và mô tả, ô Email, ô Mật khẩu (có nút hiện/ẩn), nút "Đăng nhập".
- Chế độ tối và sáng đều đọc được, chỉ dùng token màu có sẵn của app.
- Người dùng bật "giảm chuyển động" thì họa tiết và chữ luân phiên đứng yên.

## Giữ nguyên hành vi

- Khách chưa đăng nhập vào trang được yêu cầu bị đưa tới `/auth/login`. Sau khi đăng nhập, đưa về đúng trang ban đầu qua `safeRedirectPath`; đường dẫn lạ hoặc ngoài app về `/`.
- Đang kiểm tra phiên: hiện màn hình tải (`PageLoader`). Lỗi kiểm tra phiên: hiện `AuthErrorPanel` có nút Thử lại. Cả hai không hiện khung chia đôi.
- Lỗi form vẫn hiện như cũ: thiếu/sai email, thiếu mật khẩu, mật khẩu dưới 8 ký tự (hiện khi rời ô hoặc khi gửi); lỗi đăng nhập sai (400/401), quá giới hạn có/không có số giây chờ (429), nguồn không tin cậy (origin), lỗi CSRF, lỗi mạng. Lỗi hiện trong khung cảnh báo phía trên form và form rung nhẹ khi lỗi (không rung nếu bật giảm chuyển động).
- Nút "Đăng nhập" hiện trạng thái đang tải và không gửi lại lần hai khi đang gửi.
- Phím Enter trong ô Email hoặc Mật khẩu gửi form.
- Nhãn truy cập giữ nguyên: label Email, Mật khẩu, nút hiện/ẩn mật khẩu, nút Đăng nhập, nút đổi giao diện, chọn ngôn ngữ. Có đúng một tiêu đề `h1` (tiêu đề form). Tiêu đề khung thương hiệu là `h2`. Thứ tự Tab: nút điều khiển góc trên, logo, Email, Mật khẩu, nút hiện/ẩn, Đăng nhập, không có điểm dừng thừa trong họa tiết.

## Cố ý không đưa vào (quyết định mặc định, người dùng có thể đảo)

Backend chưa có các luồng này, nên không hiện liên kết hay nút nào cho chúng:

- "Ghi nhớ đăng nhập", "Quên mật khẩu?", "Tạo tài khoản", đăng nhập mạng xã hội, màn hình khóa.
- Khối trích dẫn khách hàng ("Maya Chen, Northwind"), điểm đánh giá 4.9 và "12k+ đội nhóm" của template, vì là số liệu và người mẫu không có thật. Các khóa `testimonial*`, `trustTeams` vẫn nằm trong `auth.json` và không bị xóa ở card này.

## i18n

- Khóa hiện có (`showcase*`, `loginTitle`, `loginSubtitle`...) đã có ở `en` và `vi`, dùng lại. Nội dung hiển thị `vi` và `en` khớp nhau, chuyển ngôn ngữ ngay trên trang không tải lại.
- Chỉ thêm khóa mới nếu cần (ví dụ nhãn cho vùng khung thương hiệu). Khóa mới có đủ `en` và `vi`, cùng placeholder, JSON phẳng 4 dấu cách.
- Chuỗi hiện có của form và thông báo lỗi không đổi chữ.
- Tên thương hiệu và dòng bản quyền lấy từ cấu hình thương hiệu có sẵn, không gõ cứng.

## Tiêu chí hoàn thành

1. `/auth/login` hiện bố cục chia đôi V1 ở màn hình rộng và xếp chồng, không cuộn ngang, ở màn hình hẹp; nút sáng/tối và ngôn ngữ dùng được ở cả hai.
2. Khung thương hiệu hiện logo, tiêu đề với chữ luân phiên, mô tả, ba điểm nổi bật và bản quyền; không có trích dẫn khách hàng, số liệu mẫu, hay liên kết tới luồng chưa có.
3. Đăng nhập, redirect an toàn, màn hình tải, `AuthErrorPanel`, mọi thông báo lỗi, rung khi lỗi và phím Enter hoạt động như trước.
4. Nhãn truy cập và một `h1` giữ nguyên; thao tác hoàn toàn bằng bàn phím; chế độ tối, sáng và giảm chuyển động đều ổn.
5. Chuỗi `vi` và `en` đầy đủ và khớp nhau, không khóa thô hiện ra khi đổi ngôn ngữ.
6. Lệnh trong `admin/` qua: `npm run typecheck`, `test:unit`, `lint`, `format:check`, `build`, `test:smoke` (cần Chromium; thiếu thì báo blocked theo `docs/testing.md`, không cài thêm). Test hiện có tìm phần tử theo nhãn truy cập nên không phải sửa; nếu phải sửa thì nêu lý do.
7. Không import hay copy ảnh, mock data, route demo từ template; không commit khi chưa hỏi người dùng.

## Bổ sung: lỗi đăng nhập sai không hiện thông báo

Người dùng báo: nhập sai tài khoản hoặc mật khẩu thì trang như tải lại, không hiện lỗi, nên không biết vì sao thất bại. Tiêu chí 3 ở trên (thông báo lỗi hoạt động như trước) vì thế chưa đạt.

### Người dùng phải thấy

- Đăng nhập sai (email hoặc mật khẩu không đúng): form vẫn nằm yên, không có màn hình tải chen ngang, không mất chữ đã nhập ở ô Email. Khung cảnh báo "Email hoặc mật khẩu không đúng." hiện phía trên form và form rung nhẹ.
- Cùng hành vi cho các lỗi còn lại: quá giới hạn (có/không có số giây), nguồn không tin cậy, lỗi CSRF, lỗi mạng. Mỗi lỗi hiện đúng thông báo của nó.
- Bấm "Đăng nhập" lại sau lỗi thì khung cảnh báo cũ mất, gửi lại bình thường. Đăng nhập đúng vẫn chuyển về trang ban đầu.
- Nút "Đăng nhập" chỉ hiện trạng thái đang tải trong lúc gửi, rồi trở lại bình thường khi có lỗi.

### Nguyên nhân đã xác định (chỉ đọc code, chưa chạy lại)

Sau khi đăng nhập thất bại, `AuthProvider.transition` gọi `refresh()`. Khi chưa có user, `refresh()` đặt trạng thái phiên thành `loading`, nên `LoginRoute` hiển thị `PageLoader` và gỡ `LoginView` khỏi màn hình. Mất `LoginView` đồng nghĩa mất thông báo lỗi và dữ liệu đã nhập. Khi `/auth/me` trả 401, trạng thái về `unauthenticated` và form dựng lại từ đầu, không có lỗi. Đây là hành vi có sẵn trong `AuthProvider.tsx` và `LoginRoute.tsx`, card này không làm thay đổi hai file đó. Cần xác nhận lại bằng test trước khi sửa.

### Ràng buộc khi sửa

- Sửa tại gốc (trạng thái phiên hoặc điều kiện hiển thị trong `LoginRoute`), không vá riêng trong `LoginView`. Phải giữ: lần tải phiên đầu hiện `PageLoader`, lỗi kiểm tra phiên hiện `AuthErrorPanel`, đăng nhập đúng redirect qua `safeRedirectPath`, và các test hợp đồng ở `authorization.test.tsx`, `session.test.tsx`.
- Thêm test hồi quy: đăng nhập thất bại (400/401, 429, lỗi mạng) thì `LoginView` không bị gỡ, thông báo hiện và email còn nguyên. Hiện chưa có test nào bao phủ UI này, nên test smoke cũ vẫn qua dù lỗi tồn tại. Nên thêm một kịch bản smoke đăng nhập sai nếu harness hỗ trợ.
- Không đổi chuỗi, không sửa backend, không đổi hợp đồng API.

### Tiêu chí hoàn thành bổ sung

8. Đăng nhập sai hiện thông báo trên form, không có màn hình tải chen ngang, email còn nguyên, form rung (trừ khi bật giảm chuyển động).
9. Có test hồi quy cho đường lỗi đăng nhập, và toàn bộ lệnh ở tiêu chí 6 vẫn qua.
