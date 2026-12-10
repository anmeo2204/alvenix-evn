# Spec WL-9223: dọn khóa i18n không dùng và kiểm tra fallback ngôn ngữ

Loại: chore. Phạm vi code: `admin/` (`src/locales/`, `src/i18n/`, `index.html`, `public/flags/`, test). Làm sau cùng, sau các card thùng rác, media, rich-text, vì chúng có thể thêm khóa mới. Trước khi bắt đầu, rebase/đọc lại `src/locales/en/` ở nhánh hiện tại.

## Nguồn phải đọc

`admin/AGENTS.md`, `admin/README.md`, `docs/testing.md`, `admin/src/i18n/index.ts`, `admin/src/i18n/languages.ts`.

## Hiện trạng (đã khảo sát)

- `en` được nạp sẵn (`resources.en`, `partialBundledLanguages: true`). Locale khác nạp lười qua `resourcesToBackend` bằng `import.meta.glob`.
- `fallbackLng: 'en'`, `keySeparator: false`, `defaultNS: 'common'`.
- `de, es, fr, ja, nl, pt, zh` (sẽ bị xóa, xem Phần B) không có `content.json`, `media.json`, `taxonomy.json`, `users.json` (chỉ `en` có). `NAMESPACES` vẫn liệt kê bốn namespace này.
- Khi thiếu file, loader trả `Promise.reject(new Error('No locale: ...'))`. Chưa có test chứng minh i18next vẫn rơi về `en` và không để khóa thô hoặc lỗi chưa xử lý.
- Phần phân trang dùng `common:pagination` (`components/ui/Pagination.tsx`) và Lightbox dùng `common:previous`, `common:next`. Các khóa `previous`, `next`, `page`, `pagination`, `pickerPagination` trong `content`, `media`, `taxonomy`, `users` có vẻ không còn ai gọi (cần xác minh, xem dưới).

## Phần A. Khóa không dùng

1. Với mỗi khóa trong `en/content.json`, `media.json`, `taxonomy.json`, `users.json`, kiểm tra có được dùng không. Viết script tạm ở `/tmp` (không commit), quét `src/**/*.{ts,tsx}` trừ `src/locales`, tìm:
   - gọi tĩnh `t('ns:key')`, `t('key')` khi file dùng `useTranslation('ns')` hoặc `ns: 'ns'`, `i18nKey="..."`;
   - gọi động: `t(\`status_${x}\`)`, `t(\`action_${x}\`)`, `t(\`ns:${key}\`)`, `t(key)` với `key` từ hằng/mảng/map. Với mỗi mẫu động, liệt kê tập giá trị có thể có (ví dụ `status_draft|scheduled|published|archived`, `action_publish|schedule|reschedule|cancel-schedule|unpublish|archive|restore`, `image|pdf|document`, `ready|processing|failed|uploading`) và coi các khóa đó là đang dùng.
2. Khóa chỉ được xóa khi không khớp cách gọi tĩnh lẫn động. Khóa nghi ngờ thì giữ và ghi vào báo cáo.
3. Xóa khóa khỏi `en` (nguồn duy nhất cho bốn namespace này). Giữ nguyên thứ tự và định dạng JSON phẳng (4 dấu cách, theo `prettier`).
4. Ứng viên đã biết: `previous`, `next`, `page`, `pagination`, `pickerPagination` ở bốn namespace. Chỉ là ứng viên, vẫn phải xác minh. Quét toàn bộ khóa, không chỉ năm khóa này.
5. Không xóa khóa ở namespace khác (`common`, `demo`, ... ) trừ khi card cho phép. Có khóa thừa ở namespace khác thì chỉ ghi vào báo cáo.
6. Test hiện có tìm phần tử theo tên truy cập (label, `aria-label`, chữ trên nút). Các chuỗi hiển thị phải không đổi.

## Phần B. Chỉ giữ `en` và `vi` (quyết định của người dùng)

Người dùng chốt: ứng dụng chỉ hỗ trợ tiếng Việt (`vi`) và English (`en`). Bỏ các locale còn lại (`de`, `es`, `fr`, `ja`, `nl`, `pt`, `zh`). `en` vẫn là nguồn và là fallback.

1. Xóa thư mục `src/locales/{de,es,fr,ja,nl,pt,zh}/` và cờ `public/flags/{de,es,fr,ja,nl,pt,zh}.svg` (khôi phục được bằng git).
2. `src/i18n/languages.ts`: `LANGUAGES` còn `en` và `vi` (label `Vietnamese`, native `Tiếng Việt`, cờ `public/flags/vi.svg`, thêm cờ SVG mới). Sửa comment "mirrors the DeepL translate tool's target set".
3. `index.html` (dòng `var langs = [...]`, script đặt `<html lang>` trước khi vẽ): đổi thành `['en', 'vi']`. Giá trị `language` cũ trong localStorage của người dùng (ví dụ `fr`) không còn hợp lệ; `supportedLngs` làm i18next rơi về `en`, kiểm tra không lỗi và không để `<html lang>` sai.
4. Tạo `src/locales/vi/*.json` (JSON phẳng, cùng khóa với `en` sau khi dọn khóa thừa của phần A). Phạm vi mặc định: dịch các namespace người dùng admin nhìn thấy trong shell và các module nghiệp vụ: `common, nav, header, footer, auth, errors, settings, search, notifications, customizer, users, content, taxonomy, media`. Các namespace demo/template (`dashboard, pages, chat, calendar, pricing, contacts, email, forms, demo, faq, invoice, cookies, scrumboard, widgets, manifest`) không dịch và rơi về `en`. Giữ nguyên placeholder `{{count}}`, `{{page}}`, `{{title}}`... và tên khóa. Không tự dịch máy hàng loạt mà không đọc lại; dùng giọng trang trọng, nhất quán thuật ngữ (content = nội dung, taxonomy = phân loại, media = tệp phương tiện...).
5. `deepl-node` trong `package.json` và mục `tools/translate` trong `.gitignore`: kiểm tra có còn dùng không (thư mục `tools/translate` không có trong repo). Không gỡ dependency trong card này, chỉ ghi vào báo cáo.
6. Tài liệu: sửa chỗ nào trong `admin/README.md` hoặc `docs/` nhắc danh sách ngôn ngữ cũ nếu có.

## Phần C. Fallback về `en`

Cần cho `vi` vì các namespace không dịch (và mọi khóa thiếu) phải rơi về `en`.

1. Viết test (vitest, ví dụ `src/i18n/fallback.test.ts`) dùng instance `i18n` thật:
   - đổi sang `vi`, nạp một namespace có bản dịch và một namespace không có file (ví dụ `demo`, `forms`);
   - khóa có trong `vi` trả bản `vi`; khóa thiếu trong `vi` và namespace thiếu file trả bản `en`, không phải khóa thô;
   - ngôn ngữ không hỗ trợ (`fr`) rơi về `en`;
   - không có lỗi chưa xử lý (unhandled rejection) và không có vòng nạp lại vô hạn khi file thiếu.
2. Nếu test fail hoặc loader báo lỗi, chỉnh cấu hình i18n tối thiểu (hướng ưu tiên: loader trả `{}` cho file thiếu thay vì reject, giữ `fallbackLng: 'en'`). Không thêm dependency.
3. Test cũng khẳng định: mọi khóa trong `vi/<ns>.json` tồn tại trong `en/<ns>.json` (không có khóa mồ côi) và giữ cùng placeholder.
4. Không bỏ namespace nào khỏi `NAMESPACES`.

## Tiêu chí hoàn thành

- Không còn khóa thừa trong `en/{content,media,taxonomy,users}.json` (gồm `previous`, `next`, `page`, `pagination`, `pickerPagination` nếu xác minh là không dùng). Khóa gọi động vẫn còn.
- Chỉ còn locale `en` và `vi`: thư mục locale và cờ của 7 ngôn ngữ khác đã xóa, bộ chọn ngôn ngữ chỉ hiện English và Tiếng Việt, `index.html` khớp `LANGUAGES`.
- `vi` có bản dịch cho các namespace trong phạm vi (Phần B.4), khóa khớp `en`, placeholder nguyên vẹn.
- Test fallback qua: namespace/khóa thiếu ở `vi` và ngôn ngữ không hỗ trợ rơi về `en`. Cấu hình i18n chỉ sửa khi cần.
- Báo cáo ngắn: số khóa xóa theo namespace, khóa nghi ngờ giữ lại, danh sách file xóa, namespace `vi` đã dịch, kết quả fallback.
- Lệnh trong `admin/` đều qua: `npm run typecheck`, `test:unit`, `lint`, `format:check`, `build`, `test:smoke` (cần Chromium; thiếu thì báo blocked theo `docs/testing.md`, không cài thêm). Xem lại `tests/*.spec.ts` và unit test nếu có chỗ phụ thuộc ngôn ngữ đã xóa.
- Không commit khi chưa hỏi người dùng.

## Quyết định đã chốt

Phạm vi bản dịch `vi` theo mặc định ở Phần B.4: chỉ các namespace giao diện chính, demo/template rơi về `en`. Ngoại lệ: nếu `dashboard` là trang đầu thật sau khi đăng nhập (kiểm tra `src/routes.tsx`), dịch thêm `dashboard`; nếu là trang demo thì không.

## Ngoài phạm vi

Thêm locale khác, đổi cách đặt tên khóa, dọn khóa ngoài bốn namespace, gỡ `deepl-node`, sửa backend hay hợp đồng API.
