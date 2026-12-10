# Spec WL-11CE: trình soạn rich-text cho body content

Loại: feature. Phạm vi: `admin/` (UI) và `backend/internal/modules/content` (sanitize body, đã được duyệt). Làm sau hai card kiểm chứng (WL-566F, WL-10DF) và card thùng rác content, vì cùng sửa màn Content; không chạy cùng lúc trong cùng thư mục.

## Nguồn đã đọc

`AGENTS.md`, `admin/AGENTS.md`, `admin/README.md` (dòng 188: `RichTextEditor` không nằm trong barrel `@/components/ui`), `docs/content.md`, `docs/testing.md`, `admin/src/components/ui/RichTextEditor.tsx`, `admin/src/features/content/ContentForm.tsx`, `backend/internal/modules/content/contenthttp/public.go`.

## Kết quả điều tra (bắt buộc trước khi code)

| Câu hỏi | Kết quả |
| --- | --- |
| Backend lưu body dạng gì? | Cột `contents.body` là `text`, mặc định `''`. Backend chỉ kiểm: không chứa NUL, tối đa 1 MiB cho cả request. Không parse, không gán định dạng. |
| Editor xuất gì? | `RichTextEditor` (Tiptap) có `value`/`onChange` là chuỗi **HTML** (`<p>`, `<a href>`, ...). |
| Backend có sanitize không? | **Không.** Không có `bluemonday`, `html.Escape` hay sanitize nào trong code `backend/` (chỉ test). `public.go` trả `body` nguyên văn qua `GET /api/v1/public/contents[/:slug]`. |
| Admin có tự render body HTML không? | Không. `admin/src` không dùng `dangerouslySetInnerHTML` (chỉ có `lib/highlightHtml.ts`, render bằng text node). Rủi ro nằm ở **consumer của Public API**, không ở admin. |

Kết luận: nếu thay textarea bằng editor và không làm gì thêm, người có `content.update` lưu được HTML tùy ý (qua editor, hoặc gọi API trực tiếp, kể cả khi editor đã lọc) và Public API phát nguyên văn cho site render. Đây là rủi ro stored XSS. Theo yêu cầu card, **dừng và báo trước khi code**; cần người dùng chọn hướng ở mục "Quyết định cần chốt".

Lưu ý: lọc ở editor không đủ. Tiptap chỉ chuẩn hóa trong trình duyệt; mọi client gọi `POST/PATCH /contents` đều qua mặt được. Phòng thủ phải ở server (khi ghi hoặc khi đọc) hoặc ở bên render.

## Quyết định đã chốt: A (sanitize ở backend khi ghi)

Người dùng đã chọn A. B, C, D bên dưới chỉ để tham khảo, không làm.

- **A (đề xuất): sanitize ở backend khi ghi** (POST/PATCH) bằng allowlist thẻ/thuộc tính khớp với những gì editor tạo ra (`p, br, strong, em, u, s, code, pre, blockquote, h1-h3, ul, ol, li, a[href], hr`, `style=text-align` hoặc class tương đương; `href` chỉ `http`, `https`, `mailto`, `tel`). Cần thêm dependency Go (ví dụ `bluemonday`), cập nhật `docs/content.md` (định dạng body là HTML đã sanitize), thêm test. Vượt phạm vi "admin only" của card và chạm vùng content API, nên cần người dùng duyệt. Bản ghi cũ là text thường vẫn hợp lệ (plain text là HTML hợp lệ, nhưng xuống dòng bị mất; xem rủi ro).
- **B: không sanitize, chỉ ghi tài liệu** rằng `body` là HTML không tin cậy và consumer phải sanitize khi render. Nhỏ nhất nhưng không loại bỏ rủi ro; chỉ chấp nhận nếu mọi consumer do bạn kiểm soát.
- **C: không đổi định dạng**: editor xuất Markdown hoặc text, backend giữ nguyên. Cần thêm bước chuyển đổi, và `RichTextEditor` hiện chỉ xuất HTML, nên lớn hơn A.
- **D: hủy hoặc hoãn card** đến khi có kế hoạch sanitize riêng.

Thực hiện cả phần Admin và phần Backend. Thêm dependency Go (`bluemonday` hoặc tương đương) được duyệt cho card này; Developer ghi rõ phiên bản và chạy `go mod tidy`.

## Phần Admin

1. `ContentForm.tsx`: thay `Textarea` của trường body bằng `RichTextEditor` (import `@/components/ui/RichTextEditor`, không qua barrel). Truyền `value={body}`, `onChange={setBody}`, `disabled={!editable}`, `aria-label={t('body')}`, `linkLabels` lấy từ i18n namespace `content` (thêm key vi/en nếu thiếu, theo cách các file i18n hiện có). Giữ `Field label={t('body')}`; kiểm tra `htmlFor` vẫn gắn được label (Tiptap không có `id` như textarea), nếu không thì dùng `aria-label` và giữ tên truy cập "Body" cho test.
2. Lazy-load: `const RichTextEditor = lazy(() => import('@/components/ui/RichTextEditor').then(m => ({default: m.RichTextEditor})))` (kiểm tra export thực tế) bọc trong `Suspense` với `Skeleton` có chiều cao gần bằng editor để tránh nhảy bố cục. Không import editor ở nơi nào khác trong bundle chính; `ContentList` và các trang khác không được kéo Tiptap vào.
3. Giá trị rỗng: Tiptap trả `<p></p>` khi trống. Chuẩn hóa về `''` trước khi gửi (so với `editor.isEmpty` hoặc so chuỗi `<p></p>`) để body rỗng vẫn là `''` như hợp đồng, và bản ghi không bị coi là đã sửa khi chỉ mở rồi lưu. Kiểm tra `ContentForm` hiện có test `writes[0].body` bằng `''` (content.test.tsx dòng 110).
4. Bản ghi cũ là text thường có xuống dòng: Tiptap gộp thành một đoạn. Ghi rõ vào docs; không tự chuyển đổi dữ liệu (không migration). Developer xác nhận hành vi và ghi lại.
5. Không đổi API client (`api.ts`), không đổi hợp đồng: `body` vẫn là chuỗi.
6. Không thêm dependency (Tiptap đã có trong `package.json`).

## Phần Backend

- Sanitize trong `content.Service` (lớp service, không trong handler hay repository) trước khi gọi `Repository.Create/Update`; tính độ dài 1 MiB trên giá trị đã sanitize không đổi hợp đồng lỗi. Test bảng: `<script>`, `onerror=`, `javascript:` trong `href`, `<iframe>`, `style` lạ, HTML hỏng, chuỗi rỗng, văn bản thường.
- `docs/content.md`: ghi định dạng body (HTML đã sanitize, allowlist), cột `body` vẫn `text`, Public API trả nguyên văn giá trị đã lưu. Cập nhật bảng POST/PATCH.
- Bản ghi đã lưu trước đó không được sanitize lại tự động; nêu trong docs và để người dùng quyết định có cần script backfill (ngoài phạm vi, không migration trừ khi được yêu cầu).
- Chạy `gofmt -l .`, `go vet ./...`, `unset IDENTITY_TEST_DATABASE_URL && go test ./...` theo `docs/testing.md` (tầng fast). Không chạy engine/integration trừ khi được yêu cầu.

## Kiểm thử và bằng chứng

- Admin (tầng fast, chạy trong `admin/`): `npm run typecheck`, `npm run test:unit`, `npm run lint`, `npm run format:check`, `npm run build`. Cả năm phải qua.
- Unit test cập nhật `content.test.tsx`: tạo mới gửi `body: ''`; sửa gửi HTML người dùng nhập; editor khóa khi thiếu `content.update`. Nếu Tiptap/jsdom khó mô phỏng gõ, mock `RichTextEditor` ở mức module và test việc truyền `value`, `onChange`, `disabled`, và chuẩn hóa rỗng.
- Kích thước bundle: chạy `npm run build` **trước** khi sửa (ghi lại size chunk chính `index-*.js` và tổng, raw và gzip), rồi sau khi sửa. Kết quả mong đợi: chunk chính gần như không đổi, có chunk riêng cho editor (Tiptap/ProseMirror). Ghi bảng trước/sau trong ghi chú giao việc, không commit file build.
- Không chạy `test:smoke`, `test:integration`, Playwright hay Postgres nếu không được yêu cầu (`docs/testing.md`, quy tắc 1).
- Ghi định dạng body và cách chống XSS vào `docs/content.md` (cả A và B).

## Tiêu chí hoàn thành

Xem Workpad. Không commit khi chưa hỏi người dùng.

## Ngoài phạm vi

Upload ảnh trong editor, nhúng media, chuyển dữ liệu cũ, render body ở trang public (không có trong repo), đổi RBAC, đổi vòng đời content, sửa `ContentList` hoặc luồng thùng rác.

## Rủi ro

- Stored XSS ở Public API (mục trên). Mức nghiêm trọng cao nếu site public render HTML thô.
- Bản ghi cũ dạng text mất xuống dòng khi mở bằng editor và lưu lại.
- Xung đột file với card thùng rác content (cùng `features/content/`): làm tuần tự.
- Tên truy cập "Body" có thể đổi khi bỏ `textarea`; test hiện tại có thể tìm theo label.
