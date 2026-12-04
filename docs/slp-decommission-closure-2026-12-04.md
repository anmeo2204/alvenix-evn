# golang-core — SLP Decommission Closure Report

**Ngày thực thi:** 2026-12-04  
**Baseline Git:** `938dcab39f97b619083ce90e1e1cdabf38a6fd53` (`Add AGENTS.md with project working guidelines`)  
**Branch:** `master` tracking `origin/master`  
**Phê duyệt:** SLP Decommission Approval — migrate YES; engineering rule NO; golang-security NO  
**Kế hoạch nguồn:** [SLP Legacy Audit & PSS Transition](slp-legacy-audit-pss-transition-2026-12-04.md)  
**Phạm vi kết thúc lượt:** Không commit, không push.

## Verdict

**GO**

SLP Orchestrator và `slp-manager` đã được gỡ sau khi `TEST_POLICY` nằm ở `docs/TEST_POLICY.md` với đủ 17 lệnh `run` giữ nguyên. Pointer AGENTS/README/CI/docs đã retarget. Fast regression PASS (admin cần `npm ci` theo prerequisite sẵn có). PSS workspace structure vẫn present. Global Management Skill vẫn discover được. Không đụng application source, test logic, `paseo.json`, `.worktreeinclude`, credentials hay provider config.

---

## Execution order

| Phase | Kết quả |
| --- | --- |
| Preflight | Working tree chỉ có docs audit untracked sẵn có; HEAD `938dcab`; inventory SLP refs hoàn tất |
| Migrate | Tạo `docs/TEST_POLICY.md`; strip SLP orchestration; giữ commands/tiers/baselines/DB isolation/blocked≠pass/heavy serialization |
| Retarget | AGENTS, README, admin README, docs index, ADMIN-ROADMAP §10, admin.yml path filters, `.gitignore` comment; superseded banners |
| Verify | So khớp 17 `run` strings trước/sau = identical; pointers trỏ `docs/TEST_POLICY.md` |
| Remove | Xóa `.slp/**`, `.agents/skills/slp-manager/**`, `.claude/skills/slp-manager/**` |
| Regression | Fast gates PASS (chi tiết dưới) |
| Closure | Báo cáo này |

---

## File inventory

### Added

| File | Ghi chú |
| --- | --- |
| `docs/TEST_POLICY.md` | Canonical Test Policy (SHA-256 `955a0ae165ad9f451028ed27c0c0d8044660a98ad994e86d7b5e390d59567065`) |
| `docs/slp-legacy-audit-pss-transition-2026-12-04.md` | Audit plan (đã có từ lượt trước; đánh dấu Approved) |
| `docs/skills-coverage-review-2026-12-04.md` | Đánh giá skills cũ; banner **Superseded** |
| `docs/slp-decommission-closure-2026-12-04.md` | Báo cáo đóng này |

### Modified

| File | Thay đổi |
| --- | --- |
| `AGENTS.md` | Pointer → `docs/TEST_POLICY.md`; ghi Direct Agent / không dùng SLP |
| `README.md` | Link Test Policy mới |
| `admin/README.md` | Link tường minh tới `docs/TEST_POLICY.md`; bỏ “feature pipelines” |
| `docs/README.md` | Mục Test Policy + link closure |
| `docs/ADMIN-ROADMAP.md` | §10 → Direct Agent + PSS |
| `.github/workflows/admin.yml` | Path filter `docs/TEST_POLICY.md` (2 chỗ) |
| `.gitignore` | Comment bỏ “slp-manager” |
| `docs/skills-coverage-review-2026-12-04.md` | Banner superseded |
| `docs/slp-legacy-audit-pss-transition-2026-12-04.md` | Banner approved + link closure |

### Removed (22 tracked paths)

**`.slp/`**

- `SUPERVISOR.md`, `LEAD.md`, `QA_LEAD.md`
- `context/ARCHITECTURE.md`, `context/BUSINESS.md`
- `peers/ARCHITECT.md`, `GO_BACKEND_DEVELOPER.md`, `QA_GRADER.md`, `REACT_DEVELOPER.md`, `SECURITY_ADVISOR.md`
- `standards/ENGINEERING.md`, `standards/TEST_POLICY.md`

**Skills**

- `.agents/skills/slp-manager/SKILL.md` + 4 references
- `.claude/skills/slp-manager/SKILL.md` + 4 references

Thư mục `.agents/skills/` và `.claude/skills/` giữ lại (rỗng), phù hợp PSS workspace.

### Unchanged (constraint evidence)

- `paseo.json`, `.worktreeinclude`
- Application source dưới `backend/`, `admin/src/`, test scripts/package manifests
- Global Management Skill tại `~/.agents/skills/manage-project-skills/`
- Không cài skill mới; không tạo `.agents/rules` / knowledge stub

---

## Preservation evidence

| Yêu cầu bảo toàn | Evidence |
| --- | --- |
| 17 lệnh `run` | Script đối chiếu trước/sau: missing=[], changed=[]; danh sách giữ nguyên (format/vet/unit/race/3 builds + 5 admin fast + 2 engine + 3 integration) |
| Tiers fast/engine/integration | Có trong YAML `docs/TEST_POLICY.md` |
| Measured baselines | Giữ các `measured:` gốc (kể cả UNVERIFIED) |
| DB isolation / `golang_core_test` | Giữ trong Manual + heavy_resources notes |
| blocked ≠ pass | Giữ Tier Rules mục 4 và prose manual |
| Heavy resource `max_concurrent: 1` | Giữ đủ 4 heavy resources |
| Strip chỉ SLP | Đã bỏ Dry Run/Validate/Start Run/`slp_stage_report`/peer scheduling; đổi `where` sang `local-dev-and-pr` / `final-qa` |
| Link A02.3 | Cập nhật relative path `../admin/README.md#a023-live-permission-authority` |

Nội dung ENGINEERING.md không tạo file mới (theo phê duyệt). Phần còn giá trị đã có ở README, `backend/migrations/README.md`, `admin/AGENTS.md`, `docs/baseline.md`.

---

## Regression results

Logs: `/tmp/golang-core-slp-decommission-20261204/regression.log`, `regression-admin.log`, `npm-ci.log`, `verify-meta.log`.

| Command id | Result | Ghi chú |
| --- | --- | --- |
| go-format | PASS | |
| go-vet | PASS | |
| go-unit | PASS | `IDENTITY_TEST_DATABASE_URL` unset |
| go-race-unit | PASS | |
| build-api | PASS | mktemp binary |
| build-create-user | PASS | |
| build-cleanup-sessions | PASS | |
| admin-format | PASS | Sau `npm ci` |
| admin-lint | PASS | Sau `npm ci` |
| admin-typecheck | PASS | Sau `npm ci` |
| admin-unit | PASS | Sau `npm ci` |
| admin-build | PASS | Sau `npm ci` |

Lần chạy admin đầu tiên FAIL vì thiếu dependency trong `admin/node_modules` (vitest / testing-library / playwright types) — đúng prerequisite TEST_POLICY (`npm ci` qua `paseo.json`). Sau `cd admin && npm ci` (645 packages), cả 5 admin fast gates PASS. Không sửa test logic.

Heavy/engine/integration **không chạy** trong lượt này (đúng phạm vi fast regression).

`git diff --check`: sạch.

---

## Remaining SLP references (giữ có chủ đích)

| Location | Lý do giữ |
| --- | --- |
| `AGENTS.md` | Câu “Không dùng SLP Orchestrator” — chỉ dẫn vận hành |
| `docs/ADMIN-ROADMAP.md` | Câu “SLP Orchestrator không còn dùng” |
| `docs/TEST_POLICY.md` header | Ghi nguồn migrate từ `.slp/standards/...` |
| `docs/skills-coverage-review-2026-12-04.md` | Lịch sử đánh giá; banner Superseded |
| `docs/slp-legacy-audit-pss-transition-2026-12-04.md` | Audit plan lịch sử |
| `docs/slp-decommission-closure-2026-12-04.md` | Báo cáo đóng |

**Không còn** operational path tới `.slp/`, `slp-manager` skill, `#slp-skip`, hay `slp-bus` trong AGENTS/README/CI/workflows.

---

## PSS / Skills verification

| Check | Result |
| --- | --- |
| `workspace.py inspect` | `AGENTS.md`, `.agents`, `skills`, `rules`, `knowledge` = **present** |
| `rules_knowledge.py agents-check` | rules/knowledge/skills paths **present** |
| Project skill catalog | **0** `SKILL.md` dưới `.agents/skills` và `.claude/skills` — `slp-manager` đã hết |
| Global Management Skill | **FOUND** `/Users/anmeo2204/.agents/skills/manage-project-skills/SKILL.md` |

---

## Skill Coverage Reassessment (Direct Agent)

| Nhu cầu | Sau decommission | Đề xuất |
| --- | --- | --- |
| Orchestration SLP | Đã loại | Không thay skill |
| Test tier selection | `docs/TEST_POLICY.md` + CI + README | Đủ; không cần skill testing generic |
| Engineering / boundaries | `docs/`, `admin/AGENTS.md`, migrations README | Docs-first; **không** rule mới (đã phê duyệt) |
| Go security procedural | Docs identity/rbac; chưa có project skill | `golang-security` vẫn là ứng viên P1 **tách đợt sau** (đã NO trong batch này) |
| Admin Vitest/Playwright | Suite + admin README | Không cài `testing-react` |
| Management / Find Skills | Global `manage-project-skills` | Giữ nguyên |

---

## Risks / follow-ups (không chặn GO)

1. PSS pilot docs ngoài repo (`project-skills-system`) vẫn mô tả golang-core có `.slp` / `slp-manager` — cập nhật khi PSS cho phép.
2. `docs/golang-core-P00-audit.md` và roadmap lịch sử có thể nhắc quy trình cũ ngoài phạm vi retarget; không phải operational dependency.
3. Engine/integration chưa re-measure trong lượt này (vẫn UNVERIFIED như baseline).

---

## Constraints compliance

| Constraint | Status |
| --- | --- |
| Không đổi application source | PASS |
| Không đổi test logic / không giảm yêu cầu test | PASS (17 runs giữ nguyên) |
| Không tạo engineering rule / knowledge stub | PASS |
| Không cài Skill; không đổi Global Management Skill | PASS |
| Không xóa `.claude` ngoài `slp-manager` | PASS |
| Không đổi `paseo.json`, `.worktreeinclude`, Git refs, credentials, provider config | PASS |
| Không commit / push | PASS |

---

## Kết luận

**GO** — SLP decommission hoàn tất theo kế hoạch đã duyệt. Workspace sẵn sàng cho Direct Agent + PSS với Test Policy canonical tại `docs/TEST_POLICY.md`. Chờ người dùng review và quyết định commit riêng.
