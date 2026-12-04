# Chẩn đoán Project Skills (read-only), 2026-12-04

Phạm vi: khả năng sử dụng Project Skills trong session Kiro CLI hiện tại. Không sửa file, không cài Skill, không tạo symlink, không đổi cấu hình provider. Nguồn bằng chứng: danh sách skill runtime cung cấp ở context đầu session và kết quả tool (`ls`, `git rev-parse`, `read`, `grep`).

## 1. Skills runtime đã discover

| Skill | Scope | Đường dẫn runtime báo |
| --- | --- | --- |
| `graphify` | Global | `/Users/anmeo2204/.kiro/skills/graphify/SKILL.md` |
| `orca-computer-use` | Global | `/Users/anmeo2204/.kiro/skills/orca-computer-use/SKILL.md` |

- Không có Project-scope skill nào trong catalog.
- `ls -la ~/.kiro/skills`: `graphify` là thư mục thật. `orca-computer-use` là symlink tới `../../.agents/skills/orca-computer-use` (đích nằm dưới `~/.agents/skills/`, vẫn là Global).
- Project root không có `.kiro/` (`ls .kiro`: No such file or directory), nên không có `.kiro/skills/`.

## 2. Canonical path tại Git root

- Git root: `/Volumes/Work/alvenix/projects/golang-core`.
- `.agents/skills/golang-security/SKILL.md` tồn tại, 14332 byte, cùng thư mục có `evals/` và `references/` (14 mục).
- Frontmatter: `name: golang-security`, có `description`, `user-invocable: true`, `metadata.version: "1.2.2"`.

## 3. Native skill catalog

Skill `golang-security` **không** có trong catalog (chỉ có hai skill Global ở mục 1).

Lý do runtime không discover: **NOT VERIFIED**. Sự kiện quan sát được: runtime không đưa `.agents/skills/` của project vào catalog, và project không có `.kiro/skills/`. Việc Kiro CLI có hỗ trợ project-scope tại `.agents/skills/` hay không, và cần cấu hình nào: **NOT VERIFIED** (chưa tra bằng `introspect`).

## 4. Đọc và dùng khi được yêu cầu trực tiếp

- Accessibility: **VERIFIED**. `ls`, `wc` và tool `read` (15 dòng đầu `SKILL.md`) đều thành công.
- Áp dụng nội dung khi bạn chỉ định đích danh: không thấy rào cản kỹ thuật, nhưng chưa thực hiện vì chỉ chẩn đoán và chưa đọc phần thân skill.
- `compatibility` của skill ghi "Designed for Claude Code, Codex or similar harness". Việc skill có phụ thuộc cơ chế mà runtime này không có (gọi skill khác theo tên, `gosec`, `go`): **NOT VERIFIED**.

## 5. Vì sao skill không được dùng trong Backend Login Security Review

| Tầng | Trạng thái | Bằng chứng |
| --- | --- | --- |
| Accessibility | Có | `ls`, `read` thành công. |
| Native Discovery | Không | Catalog chỉ có `graphify`, `orca-computer-use`. |
| Selection | Không xảy ra | Agent không chọn skill. |
| Loading | Không xảy ra | `SKILL.md` không được mở trong review. |

Diễn biến: `AGENTS.md` dòng 6 chỉ dẫn đối chiếu `.agents/skills/`. Trong review, agent chỉ chạy `glob .agents/rules/**` (kết quả rỗng), không liệt kê `.agents/skills/` và không mở `golang-security`. Báo cáo review ghi "không dùng skill nào" và nêu lý do là đọc source trực tiếp đủ, trong khi thực tế agent chưa biết skill project tồn tại.

Kết luận: nguyên nhân là Native Discovery không có, cộng với agent không thực hiện bước discovery thủ công mà `AGENTS.md` chỉ dẫn. Đây là thiếu sót của agent, không phải do file không đọc được. `golang-security` khớp với phạm vi review (SQL injection, cookie, authentication, crypto). Ảnh hưởng của việc bỏ qua tới kết quả review: **NOT VERIFIED**.

## 6. Chỉ dẫn discovery trong `AGENTS.md`

- Dòng 6: "Khi cần một quy trình, đối chiếu tên và mô tả trong `.agents/skills/`. Đọc `SKILL.md` của skill được chọn rồi mở đúng tài liệu kèm theo khi cần."
- Đây là cơ chế thủ công (agent tự liệt kê, đọc frontmatter, chọn, nạp), không phụ thuộc catalog native.
- `.agents/rules/` và `.agents/knowledge/` tồn tại và rỗng.

## Đề xuất (chưa thực hiện)

- Chạy lại review với chỉ định rõ đọc và áp dụng `.agents/skills/golang-security/SKILL.md`.
- Muốn đưa skill vào native catalog: xác minh cơ chế project-scope của Kiro CLI trước (hiện NOT VERIFIED).
