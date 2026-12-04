# UAT-03 — Go Security Skill Static Audit & Installation Plan

**Ngày:** 2026-12-04  
**Baseline:** `6df5a812d36fd765c8387322fde8cd4a8faa04d8` (SLP Decommission GO)  
**Model:** Direct Agent trên Paseo + PSS (không còn SLP Orchestrator)  
**Phạm vi lượt audit:** Chỉ static audit + installation plan — không cài skill, không sửa application source, không thực thi script ứng viên, không commit trong lượt đánh giá gốc.

**Ứng viên:** `samber/cc-skills-golang@golang-security`

**Công cụ:** Global Management Skill `manage-project-skills` tại `/Users/anmeo2204/.agents/skills/manage-project-skills/` (+ `references/discovery-review.md`). PSS lifecycle: `project-skills-system/docs/skill-lifecycle.md`.

---

## Verdict

**APPROVE candidate — installation plan ready (awaiting separate install approval).**

Khoảng trống Go security procedural vẫn còn trên baseline hiện tại (`.agents/skills/` rỗng). Ứng viên phù hợp có điều kiện với stack Go/Gin/pgx/cookie/CSRF; JWT examples trong skill không được phép ghi đè hợp đồng session của project.

---

## 1. Phạm vi và kiểm kê

| Mục | Giá trị |
| --- | --- |
| Project root | `/Volumes/Work/alvenix/projects/golang-core` |
| Project skills | **0** `SKILL.md` dưới `.agents/skills/` |
| Global Management Skill | `manage-project-skills` @ `~/.agents/skills/manage-project-skills/` |
| Skills CLI trên máy audit | `npx skills` **1.10.1** |
| Skills CLI PSS đã verify | `skills@1.10.0` @ `45961128e9e3ef2e3e7d4214bef9d4a1a3949bd6` |
| Discovery | `DISABLE_TELEMETRY=1 skills find "golang-security"` → samber ~46.1K installs (2026-12-04) |

**Khoảng trống đã xác minh:** không có skill project cho Go security review/coding. Docs (`identity` / `rbac` / `baseline`) mô tả hợp đồng nhưng không phải procedural checklist/tooling Go chung.

---

## 2. Provenance và immutable revision

| Trường | Giá trị đã xác minh |
| --- | --- |
| Publisher | Samuel Berthe (`samber`) |
| Locator | `https://github.com/samber/cc-skills-golang` |
| Skill path | `skills/golang-security/` |
| **Pin commit (content)** | `bac46b0bed2677f840837e16be2c790341bda2df` (2026-09-02, #102) |
| metadata.version | `1.2.2` |
| Git tree (skill dir) | `07087f49965f376cfccc21c763cb5b1504023c8b` |
| `origin/main` tip lúc audit | `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` (2026-12-01) — **cùng tree** skill (chỉ chore deps) |
| License | **MIT** (`LICENSE` trong repo, Copyright 2026 Samuel Berthe) |
| Aggregate SHA-256 (14 files) | `15e05a88833b53462a5d69b5c6c9e73bddea2ace3c7cabd6590afac6842d4858` |

Isolation checkout dùng cho review: `/tmp/golang-security-uat03-audit-20261204/repo` @ `bac46b0…` (không thực thi nội dung skill).

**Pin đề xuất khi cài:** commit `bac46b0…` hoặc snapshot local đã hash khớp aggregate trên. Không float theo `main` khi chưa kiểm hash.

---

## 3. File inventory (static)

Không symlink, không script executable trong skill — chỉ Markdown + JSON evals.

| Path | Bytes | SHA-256 |
| --- | --- | --- |
| `SKILL.md` | 14332 | `8bcc0f7ff7d196aa498e0305b81c28f60c6e50a358626360f526c0cacc760bc4` |
| `evals/evals.json` | 50129 | `88d584c25e5c8b9548ceac5e68d12f270a31dd9f9752554bfc9ed382eaee879f` |
| `references/architecture.md` | 10617 | `0596335d458de12b3e74704119b8d6deb6fdb36e2ca2e628c4e7acd8587b3d70` |
| `references/checklist.md` | 4105 | `4c73996ad4c4e70756f1319c261e01d10977d26c0050ebbee6e19ca513ed1fdb` |
| `references/cookies.md` | 4873 | `c9e837265926da8bf2adfac6fa9198f57a2140c6e4a83a037b1345f00f35bf31` |
| `references/cryptography.md` | 11231 | `5f9c2f1356189db66f948077467ac397b43b201f4f44b65669b24fdc86436fdb` |
| `references/filesystem.md` | 6919 | `9b7fb420c288bdccb4af2c9ba052429916dc139f14dce2f5cea0d2d1961c1180` |
| `references/injection.md` | 7479 | `041f2942b7e530ead2b098c5383abbe092469752a19fefe8840ecb0ca29f90a3` |
| `references/logging.md` | 4017 | `86ba80ebcbf521822d388db0229fb0d82645baf41ac1eafa6294132718eab5a8` |
| `references/memory-safety.md` | 5191 | `13d13a8207b28a7127fce6e291cf7bb6cbb4f0bf972ee9e951c060c887d236e8` |
| `references/network.md` | 6420 | `7971416f2eb50ecd187dabd8121b619abdb38dea825f4f41379a6079dbb12dd0` |
| `references/secrets.md` | 4894 | `81b1600445f73b24e68a916f3f38ddb80816ce63fc246c24af985d39d00a1249` |
| `references/third-party.md` | 5057 | `7c17628923152a646870f10fac0ab679709fe7cc98031fd1b31cd94dafba0cd2` |
| `references/threat-modeling.md` | 8641 | `e249413bd7ac9ed356d57333abada6dae2975242049dc55ef07a54bda1346326` |

**Không thực thi** script ứng viên; không chạy `gosec` / `govulncheck` trong lượt audit.

Frontmatter chính:

- `name: golang-security`
- `license: MIT`
- `metadata.version: "1.2.2"`
- `allowed-tools`: Read, Edit, Write, Glob, Grep, `Bash(go:*)`, `Bash(golangci-lint:*)`, `Bash(git:*)`, Agent, WebFetch, `Bash(govulncheck:*)`, WebSearch, AskUserQuestion, EnterWorktree, ExitWorktree
- `paths: ["**/*.go"]`
- Requires bins: `go`, `govulncheck` (install hint dùng `@latest` — floating)

---

## 4. Compatibility với stack golang-core

| Chủ đề | Khớp? | Ghi chú |
| --- | --- | --- |
| Go / Gin | Tốt | Skill Go-generic; Gin xuất hiện trong references |
| pgx / parameterized SQL | Tốt | `injection.md` khuyến nghị pgx/sqlx + placeholders `$1` |
| Goose | Trung lập | Không ép golang-migrate / GORM (GORM = 0 file) |
| Cookie HttpOnly / Secure / SameSite | Tốt | `cookies.md` + CSRF checklist |
| Session opaque + CSRF synchronizer | Một phần | Hỗ trợ cookie/CSRF; **JWT examples** trong architecture/checklist — **không** thay `docs/baseline.md` (no JWT) |
| Argon2 / bcrypt | Tốt | Khớp password hashing project |
| RBAC | Yếu / bổ sung | Skill generic authZ; RBAC app-level vẫn lấy từ `docs/rbac.md` |
| PostgreSQL isolation / TEST_POLICY | Ngoài phạm vi skill | Giữ `docs/TEST_POLICY.md` |

**Rủi ro tương thích:** agent có thể đề xuất JWT/Bearer từ `architecture.md`. Mitigation khi dùng: **docs / AGENTS contract thắng**; skill chỉ supplemental cho Go vulnerability patterns.

---

## 5. Tools, commands, orchestration

| Mục | Đánh giá |
| --- | --- |
| `allowed-tools` | Rộng: Edit/Write, Agent, EnterWorktree/ExitWorktree |
| Orchestration | Audit mode fan-out ≤5 sub-agents + worktree-per-fix — có thể lệch Direct Agent đơn giản |
| Deps khai báo | `govulncheck` via `@latest` — floating; description chuyển dependency-scan sang skill khác |
| gosec | Hướng dẫn `go get -tool` / `go tool gosec` — optional, không nằm trong tree skill |
| Network trong skill body | Chỉ URL docs công khai; không script tải runtime trong tree |

**Mitigation vận hành (ghi vào plan, không sửa skill):** Direct Agent ưu tiên Review/Coding mode; Audit fan-out chỉ khi user yêu cầu; không tự `go install` tool mới khi chưa duyệt; không EnterWorktree trừ khi task yêu cầu.

---

## 6. Trùng lặp với tài nguyên hiện có

| Nguồn | Overlap | Kết luận |
| --- | --- | --- |
| `docs/identity.md`, `rbac.md`, `baseline.md` | Hợp đồng session/CSRF/RBAC | Bổ sung, không thay |
| `docs/TEST_POLICY.md` | Race / `go test` | Skill nhắc `-race`; policy vẫn canonical |
| Global `review-security` | Launcher subagent Cursor | Khác lớp — giữ |
| Ponytail / ponytail-review | YAGNI / quality | Không thay Go security catalog |
| Graphify | Dependency graph | Không thay |
| `manage-project-skills` | Lifecycle / discovery | Không trùng |

---

## 7. Lợi ích thực tế cho Direct Agent

1. Checklist injection / crypto / cookies / secrets khi đụng `backend/**/*.go`
2. Review mode theo diff + data-flow (hữu ích PR security)
3. Gợi ý `gosec` / `govulncheck` / `-race` có cấu trúc (chạy khi đã có tool hoặc được duyệt)
4. Không phụ thuộc SLP peers đã gỡ

**Không giải quyết:** Goose ops, RBAC model chi tiết, admin cookie client — vẫn docs.

---

## 8. Installation plan (chờ phê duyệt riêng)

### Mục tiêu sau cài

- Canonical: `.agents/skills/golang-security/`
- Có thể có `skills-lock.json` ở project root (CLI)
- **Cấm:** `.claude/skills/…`, `.cursor/skills/…`, `.kiro/skills/…`, symlink/copy provider, adapter

### CLI và nguồn cố định

```text
CLI: npx --yes skills@1.10.0   # khớp PSS M3; nếu dùng 1.10.1 phải ghi note lệch bản
DISABLE_TELEMETRY=1

Nguồn khuyến nghị (immutable):
  A) Snapshot local đã review @ bac46b0
     → skills add <snapshot-path> --skill golang-security -a codex -y
  B) Nếu CLI chấp nhận git URL+ref: pin bac46b0… rồi verify tree/hash

Post-condition bắt buộc:
  - Aggregate SHA-256 skill tree == 15e05a88833b53462a5d69b5c6c9e73bddea2ace3c7cabd6590afac6842d4858
  - git status chỉ thêm .agents/skills/golang-security/** (+ skills-lock.json nếu có)
  - Không xuất hiện provider skill dirs/symlinks → ABORT + rollback
```

Nếu `-a codex` vẫn tạo symlink ngoài `.agents/`, **dừng**, không sửa thành adapter; xin duyệt lại phương án.

### Version tracking

| Artifact | Giá trị |
| --- | --- |
| Upstream commit | `bac46b0bed2677f840837e16be2c790341bda2df` |
| Skill tree | `07087f49965f376cfccc21c763cb5b1504023c8b` |
| metadata.version | `1.2.2` |
| Aggregate content hash | `15e05a88833b53462a5d69b5c6c9e73bddea2ace3c7cabd6590afac6842d4858` |
| Lock | `skills-lock.json` do CLI (source + computedHash) + hồ sơ review này |

### Update plan

1. `skills check --project`
2. Review diff/hash mới (không auto-apply)
3. Re-audit tĩnh → duyệt → `skills add <pinned-new-source> -s golang-security -a … -y`
4. Không dùng `skills update` auto-expand agent maps (PSS cảnh báo)

### Remove / rollback

1. Snapshot trước cài (canonical + lock + `git status`)
2. Gỡ: `skills remove golang-security -y` chỉ khi inventory cho thấy không còn consumer ánh xạ ngoài scope; hoặc xóa đúng `.agents/skills/golang-security` + mục lock nếu đó là toàn bộ diff
3. Rollback: restore snapshot; so byte/mode
4. Abort nếu diff ngoài phạm vi

### Native discovery test (sau cài — chưa chạy)

1. `skills list --json` / list project → có `golang-security`, path `.agents/skills/...`
2. Agent session tại repo root: discover skill theo `AGENTS.md` + native catalog
3. Prompt chỉ-đọc: “Khi nào dùng golang-security?” → agent đọc `SKILL.md` canonical
4. Negative: task thuần admin CSS không chọn skill
5. Xác nhận không load bản provider symlink

### Việc không làm trong plan này

- Không cài `golang-dependency-management` / CI skill kèm theo
- Không `go install govulncheck@latest` tự động
- Không sửa application source / TEST_POLICY trong bước cài skill
- Không commit/push cho đến khi được duyệt riêng sau install

---

## 9. Quyết định còn mở trước khi execute install

1. Approve installation plan? YES / NO
2. CLI pin: bắt buộc `skills@1.10.0` (PSS) hay chấp nhận `1.10.1` có note?
3. Agent flag: thử `-a codex` với abort nếu có symlink ngoài `.agents` — OK?
4. Sau install thành công: có cập nhật `AGENTS.md` một dòng trỏ skill khi task Go security không? (tùy chọn)

---

## 10. Audit trail

### Skills đã sử dụng

- `manage-project-skills` — `/Users/anmeo2204/.agents/skills/manage-project-skills/SKILL.md`
- Reference: `.../references/discovery-review.md`

### Tài liệu tham chiếu đã đọc

- golang-core: `AGENTS.md`, `docs/TEST_POLICY.md`, `docs/baseline.md` / identity / rbac (đối chiếu stack)
- PSS: `docs/skill-lifecycle.md`, `docs/reports/M3-lifecycle-verification.md` (CLI pin / agent behavior)
- Ứng viên: `SKILL.md` full frontmatter + body; inventory 14 files; risk grep; cookies/injection/secrets samples; LICENSE MIT

### Discovery query

- `golang-security` via `skills find` (2026-12-04, `DISABLE_TELEMETRY=1`)

### Không thực hiện trong lượt audit

Cài skill vào project, sửa application source, thực thi script ứng viên, cài `govulncheck`/`gosec`, commit/push (lượt đánh giá gốc).
