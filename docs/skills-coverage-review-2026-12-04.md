# Đánh giá hệ thống Skills — golang-core

> **Superseded (2026-12-04).** SLP Orchestrator đã được phê duyệt decommission. Xem [SLP Legacy Audit & PSS Transition](slp-legacy-audit-pss-transition-2026-12-04.md) và [SLP Decommission Closure](slp-decommission-closure-2026-12-04.md). Giữ file này như lịch sử đánh giá trước khi gỡ SLP.

**Ngày:** 2026-12-04  
**Phạm vi:** Chỉ phân tích và đề xuất — không cài đặt, sửa hoặc xóa tài nguyên trong lượt đánh giá gốc.  
**Project root:** `/Volumes/Work/alvenix/projects/golang-core`

---

## Kết luận ngắn

Project chỉ có 1 skill nội bộ (`slp-manager`) và bộ tài liệu / `TEST_POLICY` / peers SLP khá mạnh. Khoảng trống lớn nhất hiện nay không phải “thiếu skill phổ biến”, mà là **AI context SLP bị lệch so với code thật** (cookie/CSRF, Vitest, Playwright). Chỉ nên cân nhắc cài thêm skill ngoài khi đã khóa revision và không xung đột với Goose/pgx/session cookie.

---

## 1. Phạm vi và bằng chứng

| Mục | Giá trị |
| --- | --- |
| Project root | `/Volumes/Work/alvenix/projects/golang-core` |
| Công việc | Đánh giá coverage Skills + đề xuất khoảng trống |
| Phạm vi đánh giá gốc | Chỉ đọc / đề xuất |
| Ngày đánh giá | 2026-12-04 |

### Stack đã kiểm chứng

- **Backend:** Go `1.27.1`, Gin `1.12.0`, pgx/v5 `5.12.0`, Goose CLI `3.29.0`, PostgreSQL 18 (CI)
- **Admin:** Vite `^6.0.7`, React `^19.2.7`, TypeScript, Tailwind 4, Vitest `3.2.4`, Playwright `1.56.1`
- **Auth hợp đồng hiện tại:** cookie session + CSRF + same-origin (`docs/baseline.md`) — không JWT
- **CI:** `.github/workflows/backend.yml`, `admin.yml`

---

## 2. Kiểm kê tài nguyên AI hiện có

### Skills trong project

| Skill | Đường dẫn | Mô tả ngắn | Đánh giá |
| --- | --- | --- | --- |
| `slp-manager` | `.agents/skills/slp-manager/SKILL.md` | Thiết kế/validate SLP, peers, `TEST_POLICY` | Đáp ứng tốt orchestration SLP |
| `slp-manager` (bản copy) | `.claude/skills/slp-manager/SKILL.md` | Nội dung identical với bản `.agents` | Trùng harness Cursor/Claude — OK, không phải skill mới |

Metadata: có `name` + `description` đầy đủ. Có `references/` (đánh giá không đọc đệ quy theo skill quản lý).

### Không phải Skills nhưng là AI runtime quan trọng

| Tài nguyên | Trạng thái |
| --- | --- |
| `.slp/` (Supervisor/Lead/QA + peers) | Có đủ GO/React developers, Architect, Security Advisor, QA Grader |
| `.slp/standards/TEST_POLICY.md` | Tốt: tier fast/engine/integration, lệnh đo được |
| `docs/*`, `AGENTS.md`, `admin/AGENTS.md` | Tốt cho development/security/maintainability ở lớp tài liệu |
| `.agents/rules/` | Trống |
| `.agents/knowledge/` | Trống |

### Skills user-local đã sẵn

Không cần cài vào project để dùng trong session đánh giá, nhưng worktree SLP peers không tự có chúng trừ khi cài vào project hoặc harness user:

- `manage-project-skills`
- `review-security`
- `create-rule`
- `create-skill`
- `ponytail` (+ review/audit)
- `graphify`

---

## 3. Coverage theo nhu cầu

| Nhu cầu | Bao phủ hiện tại | Khoảng trống có bằng chứng |
| --- | --- | --- |
| Orchestration SLP | `slp-manager` + `.slp/*` | Không cần skill catalog thêm |
| Development Go module | Docs `extending`/`architecture` + peer `GO_BACKEND_DEVELOPER` | Không có skill Go/Gin trong project; peers được chỉ dẫn “discover skill” nhưng không có skill stack để discover |
| Development Admin React | `admin/AGENTS.md` + template map | Tương tự; thiếu skill Vite/React testing nếu peer không đọc README admin |
| Testing | `TEST_POLICY` + suite Go/Vitest/Playwright thật | Peers/context SLP vẫn nói “chưa có unit/browser” → drift nguy hiểm hơn thiếu skill |
| Security | Peer `SECURITY_ADVISOR` + `docs/identity`/`rbac` | Thiếu skill Go security có checklist/tooling (`govulncheck`/`gosec`); peer vẫn nói bearer/`localStorage` (lệch baseline) |
| Performance | Pool config trong README/`TEST_POLICY` | Chưa có quy trình profile/load có skill; chưa thấy pain đo được → chưa đủ bằng chứng để cài |
| Maintainability | Docs mạnh | Rules/knowledge trống; context SLP cũ làm agent “học sai” |

---

## 4. Skill Discovery

**Công cụ:** `npx skills` 1.10.1, `DISABLE_TELEMETRY=1`  
**Ngày:** 2026-12-04  
**Giao diện công khai:** <https://skills.sh/>

| Query | Kết quả chính đã sàng |
| --- | --- |
| `golang security` | `samber/cc-skills-golang@golang-security` (~46.1K) nổi bật |
| `vite react` | Nhiều scaffold/dashboard; `react-vite-best-practices` nhắm Vite 8 (lệch Vite 6) |
| `golang gin` | Suite Gin (API/DB/auth/testing) — thường JWT/GORM/testcontainers/migrate |
| `playwright testing` | Nhiều E2E generic; Microsoft component-testing là gallery pattern mới |
| `postgres pgx goose` | Gần như không có Goose/pgx đúng stack; Supabase Postgres rất phổ biến nhưng gắn Supabase/RLS |
| `code review security` | `getsentry/skills@security-review`, OWASP playbook, … |
| `vitest react` | `iliaal/ai-skills@testing-react`, `affaan-m/ecc@react-testing`, … |

---

## 5. Đánh giá ứng viên (review tĩnh)

### Đề xuất / cân nhắc

#### A. `samber/cc-skills-golang@golang-security` — ưu tiên cao nhất trong catalog

- **Nguồn:** <https://github.com/samber/cc-skills-golang> — path `skills/golang-security/`
- **Revision** đã thấy trên `main` liên quan path: `bac46b0bed2677f840837e16be2c790341bda2df` (2026-09-02); frontmatter version `1.2.2`; license MIT
- **Đã đọc:** `SKILL.md` raw + danh sách `references/` + evals; không thấy script runtime trong skill (chỉ markdown/evals)
- **Phù hợp:** injection/crypto/cookies/secrets/logging, checklist review, `govulncheck`/`gosec`, `-race`
- **Rủi ro:** `allowed-tools` rộng (Edit/Write/Bash/Agent/EnterWorktree); orchestration multi-agent có thể lệch SLP; dependency bảo `govulncheck` trong khi description chuyển dependency scanning sang skill khác — cần pin SHA trước khi cài
- **Tương thích:** tốt với Go backend; không thay peer Security Advisor / docs identity

#### B. Nội bộ (không catalog): refresh `.slp` context + điền `.agents/rules` / `.agents/knowledge` — ưu tiên ngang hoặc cao hơn A

- **Lý do:** peers / `ENGINEERING.md` / `ARCHITECTURE.md` còn “bearer client”, “no unit/browser”, trong khi `docs/baseline.md` + `admin/` đã cookie + Vitest + Playwright
- Đây là khoảng trống đã xác minh bằng đọc file, ảnh hưởng trực tiếp quality/security/maintainability của agent runs
- **Rủi ro thấp** nếu chỉ sửa cho khớp evidence; dùng `slp-manager` khi chỉnh peers

#### C. `iliaal/ai-skills@testing-react` — ưu tiên trung bình, có điều kiện

- Phù hợp stack Vitest + RTL + Playwright đã có
- **Rủi ro:** publisher nhỏ hơn; có thể gợi ý layout/`e2e/` khác convention hiện tại (`admin/tests`, `*.test.tsx`)
- Chỉ nên cân nhắc nếu muốn chuẩn hóa cách viết test mới; không cần để “setup testing” (đã có)

#### D. `getsentry/skills@security-review` — tùy chọn cho PR review ngoài SLP

- Scope “chỉ report trên diff đã cho”, research cả repo — hợp review PR
- Trùng một phần với user-local `review-security` (subagent Cursor) → ưu tiên tái sử dụng local trước khi cài vào project

### Loại / không cài vì phổ biến

| Ứng viên | Lý do loại |
| --- | --- |
| Suite `golang-gin-*` (henriqueatila/cylixlee) | JWT, GORM/sqlx, testcontainers, golang-migrate — xung đột Goose/pgx/cookie |
| `react-vite-best-practices` (asyrafhussin) | Target Vite 8/Rolldown; project Vite 6 |
| `supabase-postgres-best-practices` | Gắn Supabase/RLS; project tự quản Postgres + RBAC app-level |
| `microsoft/playwright` component-testing | Gallery/`*.story.tsx` mới — chồng lên Vitest+RTL + smoke/integration sẵn có |
| `frontend-design` / design-taste leaderboard | Không khớp admin shell đã khóa token/template Lumi |
| Performance profiler / pool tuner | Chưa có bằng chứng bottleneck; README đã có knobs pool |

---

## 6. Danh sách đề xuất theo ưu tiên

| Ưu tiên | Đề xuất | Lý do | Phạm vi áp dụng | Hành động đề nghị (sau phê duyệt) |
| --- | --- | --- | --- | --- |
| **P0** | Đồng bộ `.slp/context`, `.slp/standards/ENGINEERING.md`, peers (React/Security/Architect/QA) với `docs/baseline.md` + `TEST_POLICY` | Agent đang nhận contract/test sai → hại security & QA | Toàn pipeline SLP | Dùng `slp-manager`; không cài skill ngoài |
| **P0** | Điền `.agents/knowledge/` (cookie/CSRF, module 3-layer, Goose/Down rules) và `.agents/rules/` theo path `backend/**`, `admin/**` | `AGENTS.md` đã trỏ tới đây nhưng trống; tái sử dụng docs, tránh skill Gin generic | Mọi agent đọc project | Dùng `create-rule` / kiến thức nội bộ |
| **P1** | Cân nhắc cài `golang-security` (samber), pin SHA vào `.agents/skills/` (và mirror `.claude` nếu cần) | Lấp gap Go security procedural + tooling; bổ sung peer advisor | Backend review/audit/coding security | Chỉ sau audit SHA + hạn chế mode orchestration nếu conflict SLP |
| **P2** | Tái sử dụng user-local `review-security` / `ponytail` cho review ngoài SLP; chỉ cài `getsentry/security-review` nếu worktree cần skill trong repo | Tránh trùng; maintainability/YAGNI đã có local | PR/diff review | Không cài nếu local đủ |
| **P2** | `testing-react` chỉ khi chuẩn hóa authoring Vitest/Playwright còn lệch | Suite đã tồn tại | `admin/` tests | So convention trước; có thể viết knowledge nội bộ thay thế |
| **P3** | Performance skill / Postgres tuning | Chỉ khi có metric (pprof, slow query, pool exhaustion) | Backend hot paths | Tạm không |

**Không đề xuất** cài thêm skill “vì phổ biến” (design, Remotion, Supabase, Gin boilerplate).

---

## 7. Kết luận

1. Skills hiện tại đáp ứng tốt phần orchestration (`slp-manager`).
2. Chất lượng development/security/QA đang bị giới hạn nhiều hơn bởi drift SLP + rules/knowledge trống hơn là bởi thiếu skill marketplace.
3. Ứng viên catalog đáng giá gần như duy nhất lúc này: `samber/cc-skills-golang@golang-security` (pin revision).
4. Mọi đề xuất cài/sửa cần phê duyệt riêng trước khi áp dụng.

### Hướng tiếp theo (chờ chọn)

- **(a)** Chỉ sync `.slp` + knowledge/rules  
- **(b)** Thêm pin `golang-security`  
- **(c)** Cả hai theo thứ tự P0 → P1  

---

## 8. Audit trail

### Skills đã sử dụng trong lượt đánh giá

| Skill | Nguồn / đường dẫn đã nạp |
| --- | --- |
| `manage-project-skills` | `/Users/anmeo2204/.agents/skills/manage-project-skills/SKILL.md` |
| (reference) discovery-review | `/Users/anmeo2204/.agents/skills/manage-project-skills/references/discovery-review.md` |
| `slp-manager` (đọc frontmatter/đầu) | `/Volumes/Work/alvenix/projects/golang-core/.agents/skills/slp-manager/SKILL.md` |
| | Đối chiếu identical với `.claude/skills/slp-manager/SKILL.md` |

### Tài liệu tham chiếu đã đọc (không đầy đủ recursive)

- `AGENTS.md`, `docs/README.md`, `docs/baseline.md` (đầu), `README.md` (đầu)
- `.slp/standards/TEST_POLICY.md`, `ENGINEERING.md`, `context/ARCHITECTURE.md`
- `.slp/peers/*.md` (frontmatter + workflow)
- `admin/AGENTS.md`
- Candidate: raw `golang-security` SKILL.md; pages skills.sh cho golang-gin-testing, playwright-component-testing, testing-react, react-vite-best-practices, supabase-postgres, getsentry security-review
- User-local: `review-security/SKILL.md` (đầu)

### Skill Discovery queries

1. `golang security`
2. `vite react`
3. `golang gin`
4. `playwright testing`
5. `postgres pgx goose`
6. `code review security`
7. `vitest react`

(+ web search `site:skills.sh …` hỗ trợ sàng lọc)

### Không thực hiện trong lượt đánh giá gốc

Cài skill, sửa/xóa file runtime, chạy apply lifecycle.
