# golang-core — SLP Legacy Audit & PSS Transition

> **Approved 2026-12-04.** Execution and results: [SLP Decommission Closure](slp-decommission-closure-2026-12-04.md).

**Ngày:** 2026-12-04  
**Phạm vi gốc:** Chỉ audit và lập kế hoạch — không sửa, xóa, cài đặt, commit hoặc push.  
**Bối cảnh:** SLP Orchestrator không còn được sử dụng. Project chuyển sang Direct Agent trên Paseo, kết hợp Project Skills System (PSS). Không tiếp tục cập nhật hoặc bảo trì SLP Context.

**Mục tiêu:** Đơn giản hóa AI Workspace, loại bỏ phụ thuộc SLP, bảo toàn engineering / testing / security còn giá trị.

---

## Kết luận ngắn

Có thể gỡ gần như toàn bộ `.slp/` và `slp-manager` sau khi **migrate `TEST_POLICY`** (và vài ràng buộc engineering còn giá trị) sang docs/PSS. `paseo.json` / `.worktreeinclude` **giữ** cho Direct Agent trên Paseo. Không bảo trì SLP Context.

---

## Công cụ và tài liệu đã dùng

| Mục | Giá trị |
| --- | --- |
| Global Management Skill | `manage-project-skills` tại `/Users/anmeo2204/.agents/skills/manage-project-skills/SKILL.md` |
| Reference đã nạp | `.../manage-project-skills/references/discovery-review.md` |
| PSS tham chiếu | `project-skills-system` — architecture, workspace, rules-knowledge, decisions PSS-12, pilot preflight/onboarding/installation |
| Project root | `/Volumes/Work/alvenix/projects/golang-core` |

---

## 1. Kiểm kê tài nguyên liên quan SLP

### 1.1 `.slp/` (12 file)

| Path | Vai trò hiện tại |
| --- | --- |
| `SUPERVISOR.md`, `LEAD.md`, `QA_LEAD.md` | Role SLP / MCP `slp-bus` |
| `peers/*` (5) | Peer catalog + protocol SLP |
| `context/ARCHITECTURE.md`, `BUSINESS.md` | Snapshot 2026-11-13, lệch `docs/` hiện tại |
| `standards/TEST_POLICY.md` | Tier/commands/heavy resources — giá trị cao |
| `standards/ENGINEERING.md` | Pointers + vài rule; một phần stale (bearer, no admin tests) |

### 1.2 Skills

| Path | Ghi chú |
| --- | --- |
| `.agents/skills/slp-manager/` (+ 4 references) | Chỉ phục vụ authoring SLP |
| `.claude/skills/slp-manager/` | Bản copy identical |

### 1.3 Điểm vào / docs / CI / Paseo

| Path | Tham chiếu SLP |
| --- | --- |
| `AGENTS.md` | Link `.slp/standards/TEST_POLICY.md` |
| `admin/AGENTS.md` | Không SLP — shell UI |
| `README.md` | Link TEST_POLICY |
| `admin/README.md` | Nhắc “TEST_POLICY” (tên, không path bắt buộc) |
| `docs/ADMIN-ROADMAP.md` | §10 SLP+Kanbanly, `#slp-skip` |
| `docs/skills-coverage-review-2026-12-04.md` | Báo cáo giả định SLP |
| `.github/workflows/admin.yml` | Path filter `.slp/standards/TEST_POLICY.md` |
| `paseo.json` | Worktree setup (Go/npm) — dùng chung Paseo |
| `.worktreeinclude` | Copy `.env*` vào worktree |
| `.gitignore` | Comment “Added by slp-manager”; ignore coverage/playwright |
| `.git/refs/paseo/` | Runtime Paseo (local git) |

**Không thấy** script/`Makefile` gọi `slp_*`. CI backend **không** path-filter `.slp`.

---

## 2. Phân loại từng tài nguyên

### REMOVE — chỉ SLP, không còn giá trị vận hành Direct Agent

| Tài nguyên | Lý do |
| --- | --- |
| `.slp/SUPERVISOR.md`, `LEAD.md`, `QA_LEAD.md` | Orchestration SLP |
| `.slp/peers/**` | Peer + `slp_*` protocol |
| `.slp/context/**` | Snapshot lệch; canonical nằm ở `docs/` |
| `.agents/skills/slp-manager/**` | Skill SLP-only |
| `.claude/skills/slp-manager/**` | Mirror SLP-only |
| Thư mục `.slp/` sau khi migrate xong standards | Không còn file cần giữ in-place |

### MIGRATE — còn giá trị → chuyển canonical

| Nguồn | Giữ gì | Đích đề xuất | Không làm |
| --- | --- | --- | --- |
| `.slp/standards/TEST_POLICY.md` | YAML tiers/commands, heavy_resources, quy ước unit, DB safety, A02.3 handoff, baselines | **`docs/TEST_POLICY.md`** (một nguồn trong docs) | Không copy nguyên xi sang `.agents/knowledge` |
| `.slp/standards/ENGINEERING.md` | Chỉ phần còn đúng: env không auto-load secrets; module boundary Gin; admin theo `admin/AGENTS.md`; Down/test DB (đã có chi tiết hơn ở `backend/migrations/README.md` + README) | **Không file mới nếu docs đủ** — nếu cần agent-facing ngắn: **một rule** `.agents/rules/engineering-constraints.md` trỏ Source sang README/migrations/docs | Không migrate câu bearer / “no unit suite” |
| `AGENTS.md` link TEST_POLICY | Đổi path → `docs/TEST_POLICY.md` | Sửa pointer | — |
| `README.md`, `admin.yml` path filters | Cập nhật path mới | Sửa | — |
| `docs/ADMIN-ROADMAP.md` §10 | Đổi quy trình → Direct Agent / PSS (bỏ `#slp-skip`, Kanbanly SLP) | Sửa section | Không xóa roadmap sản phẩm |
| `docs/skills-coverage-review-2026-12-04.md` | Ghi chú superseded / hoặc archive | Sửa header hoặc thay bằng báo cáo transition | Có thể KEEP lịch sử |

### KEEP — độc lập SLP

| Tài nguyên | Lý do |
| --- | --- |
| `docs/*` (architecture, baseline, identity, rbac, extending, …) | Canonical sản phẩm |
| `admin/AGENTS.md`, `admin/README.md`, `admin/TEMPLATE_MAP.md` | Direct Agent UI |
| `.github/workflows/*` (logic test) | CI thật |
| `paseo.json`, `.worktreeinclude` | Direct Agent / worktree Paseo |
| Ignore `coverage/`, `test-results/`, `playwright-report/` | Vẫn đúng |
| `.agents/rules/`, `.agents/knowledge/` (rỗng) | Hợp đồng PSS |
| Global `manage-project-skills` | PSS Management Skill |

### REVIEW — chưa đủ bằng chứng / quyết định vận hành

| Mục | Câu hỏi mở |
| --- | --- |
| Giữ nguyên tên `TEST_POLICY` vs đổi `docs/testing.md` | Ưu tiên giữ tên để giảm churn link |
| Có tạo rule engineering mỏng không | Chỉ nếu AGENTS + docs vẫn khiến agent bỏ sót ràng buộc secrets/DB |
| Knowledge stub trỏ `docs/TEST_POLICY.md` | PSS freshness hữu ích vs trùng pointer với AGENTS — mặc định **không** tạo nếu AGENTS đã trỏ |
| `.claude/skills/` sau khi xóa slp-manager | Xóa luôn thư mục rỗng / để PSS initialize — tùy provider mirror policy |
| `.git/refs/paseo/` | Runtime local; không commit plan |
| Historical “Dry Run/Validate/Start Run” prose trong TEST_POLICY khi migrate | **Strip** khi migrate (SLP operator steps) |

---

## 3. Canonical cho standards / testing

Ưu tiên: một file policy trong `docs/`, agent vào qua `AGENTS.md`. Không lấp `.agents/knowledge` bằng bản sao docs.

```text
AGENTS.md ──► docs/TEST_POLICY.md   (commands, tiers, heavy resources)
         ──► docs/README.md         (mục lục)
         ──► admin/AGENTS.md        (UI)
         ──► docs/baseline.md …     (hợp đồng)
```

| Nội dung | Hành động migrate |
| --- | --- |
| Lệnh fast/engine/integration + measured YAML | Chuyển sang `docs/TEST_POLICY.md`; bỏ prose “feature peer / slp_stage_report / Dry Run / Start Run” |
| Heavy resource serialize | Giữ — README/admin README nhắc nhưng không đủ catalog |
| Unit conventions Go/Admin | Giữ rút gọn; chi tiết mẫu đã có `docs/extending.md` / admin README — **link**, không paste |
| DB/`golang_core_test`/no Down | Link `backend/migrations/README.md` + README; không nhân bản D8 dài |
| ENGINEERING stale | **Bỏ**; đúng sự thật nằm ở baseline (cookie client) |
| Context ARCHITECTURE/BUSINESS | **Không migrate** — `docs/architecture.md` / `baseline.md` / `rbac.md` đã phủ tốt hơn |

---

## 4. Skill coverage sau Direct Agent

**Kiểm kê project skills sau REMOVE:** `.agents/skills/` **rỗng** (chỉ còn global `manage-project-skills`).

| Nhu cầu Direct Agent | Coverage | Điều chỉnh đề xuất |
| --- | --- | --- |
| Orchestration SLP | Không còn cần | `slp-manager` → REMOVE; **không** thay bằng skill orchestration |
| Chọn/chạy test đúng tier | `docs/TEST_POLICY` + CI + README | Migrate policy; không cần skill testing generic |
| Engineering / module boundaries | `docs/`, `admin/AGENTS.md` | Docs-first; rule mỏng chỉ nếu review sau migrate vẫn thiếu |
| Security Go (cookie/CSRF/RBAC/sql) | Docs mạnh; không skill project | **`golang-security` (samber) vẫn hợp lý hơn trước**: hết xung đột orchestration SLP; vẫn pin SHA; vẫn không thay docs identity |
| Admin Vitest/Playwright | Suite + admin README đã có | **`testing-react` vẫn P2/điều kiện** — không setup lại |
| Vite 8 / Gin+JWT / Supabase / Playwright gallery | — | **Vẫn loại** |
| PR security review | User-local `review-security` | Tái sử dụng; không cài project trừ khi worktree cần |
| Performance | Chưa có pain đo được | **P3 / không cài** |

### Thứ tự đề xuất sau transition (đã chỉnh)

1. **P0 (không skill):** migrate TEST_POLICY + sửa pointers + xóa SLP/skills SLP
2. **P1 (tùy duyệt):** pin `samber/cc-skills-golang@golang-security` vào `.agents/skills/`
3. **P2:** local review tools; `testing-react` chỉ nếu authoring test lệch convention
4. **Không làm:** refresh `.slp` peers (giả định cũ — **hủy**)

---

## 5. Kế hoạch thực thi (chờ phê duyệt)

### 5.1 File cần xóa (sau migrate)

- Toàn bộ `.slp/peers/`, `.slp/SUPERVISOR.md`, `.slp/LEAD.md`, `.slp/QA_LEAD.md`, `.slp/context/`
- `.slp/standards/*` **sau khi** nội dung đã nằm ở đích canonical
- `.agents/skills/slp-manager/` (cả tree)
- `.claude/skills/slp-manager/` (cả tree)
- Thư mục `.slp/` nếu trống

### 5.2 File cần sửa

| File | Thay đổi |
| --- | --- |
| Tạo `docs/TEST_POLICY.md` | Nội dung migrate + strip SLP |
| `AGENTS.md` | Pointer → `docs/TEST_POLICY.md`; có thể thêm câu “không dùng SLP” nếu cần |
| `README.md` | Link TEST_POLICY mới |
| `.github/workflows/admin.yml` | Path filter → `docs/TEST_POLICY.md` |
| `docs/ADMIN-ROADMAP.md` | Viết lại §10 cho Direct Agent/PSS |
| `docs/README.md` | Thêm mục TEST_POLICY |
| `.gitignore` | Đổi comment bỏ “slp-manager” |
| `admin/README.md` | Chỉ nếu muốn path tường minh tới `docs/TEST_POLICY.md` |
| `docs/skills-coverage-review-2026-12-04.md` | Banner superseded bởi transition plan |

### 5.3 Nội dung bảo toàn

- Machine-readable test tiers + heavy resources + A02.3 handoff
- DB isolation / blocked≠pass / serialize heavy suites
- Toàn bộ `docs/` sản phẩm, CI commands, Paseo setup

### 5.4 Dependency và rủi ro

| Rủi ro | Giảm thiểu |
| --- | --- |
| Agent/CI vẫn path `.slp/...` | Sửa AGENTS + README + admin.yml **cùng PR** với xóa `.slp` |
| Mất measured baselines khi strip quá tay | Giữ YAML + “Commands/Baselines”; bỏ chỉ SLP operator prose |
| PSS pilot docs ngoài repo vẫn kể `.slp` | Nằm ở `project-skills-system` — cập nhật riêng nếu cần, ngoài golang-core |
| Xóa skill trước khi có TEST_POLICY mới | Thứ tự: **migrate → retarget → verify → delete** |
| `paseo.json` bị hiểu là SLP-only | Giữ; ghi chú trong AGENTS nếu cần (“Paseo worktree setup”) |

### 5.5 Verification plan

1. `rg '\.slp|slp-manager|slp_|#slp-skip|slp-bus'` trong repo (trừ lịch sử có chủ đích) → 0 hit vận hành
2. `test -f docs/TEST_POLICY.md` và AGENTS/README/admin.yml trỏ đúng
3. Fast gates mẫu: backend `gofmt`/`go vet`/`go test` (unset DB URL); admin `format:check`/`lint`/`typecheck`/`test:unit` (không chạy heavy trừ khi duyệt)
4. PSS (tùy chọn, read-only): `workspace.py inspect`, `rules_knowledge.py agents-check` trên golang-core
5. Catalog skills project: không còn `slp-manager`; global `manage-project-skills` vẫn discover được
6. Không commit/push cho đến khi được duyệt riêng

---

## 6. Quyết định cần phê duyệt trước khi execute

1. **Approve migrate plan** (docs-first `docs/TEST_POLICY.md`, xóa `.slp` + `slp-manager`) — có/không?
2. **Rule engineering mỏng** — có / không (mặc định đề xuất: không)?
3. **Cài `golang-security` trong cùng đợt hay tách PR sau?** (đề xuất: **tách**, sau khi SLP đã gỡ)

---

## 7. Audit trail

### Skills đã sử dụng

- `manage-project-skills` — `/Users/anmeo2204/.agents/skills/manage-project-skills/SKILL.md`
- Reference: `/Users/anmeo2204/.agents/skills/manage-project-skills/references/discovery-review.md`

### Tài liệu tham chiếu đã đọc

- golang-core: `AGENTS.md`, `.slp/**` (inventory + standards/context/peers), `paseo.json`, `.worktreeinclude`, `.gitignore`, `.github/workflows/admin.yml`, `README.md`, `admin/AGENTS.md`, `docs/ADMIN-ROADMAP.md`, `docs/baseline.md`, `backend/migrations/README.md`
- PSS: `docs/architecture.md`, `docs/workspace.md`, `docs/rules-knowledge.md`, `docs/decisions.md` (PSS-12), pilot preflight/onboarding/installation reports

### Không thực hiện trong lượt audit

Sửa, xóa, cài skill, commit, push.
