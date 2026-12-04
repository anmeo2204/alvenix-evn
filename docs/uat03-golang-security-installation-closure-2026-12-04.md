# UAT-03 — golang-security Installation Closure Report

**Ngày thực thi:** 2026-12-04  
**Baseline trước cài:** `e8d3a781171439f18761585450b13ccd2d004fcb` (static audit accepted)  
**Phê duyệt:** Installation Approval — CONDITIONAL GO; CLI `skills@1.10.0`; `-a codex`; AGENTS.md NO  
**Audit nguồn:** [UAT-03 static audit](uat03-golang-security-static-audit-2026-12-04.md)

## Verdict

**CONDITIONAL GO**

Cài đặt canonical thành công tại `.agents/skills/golang-security/` với đủ 14 file, checksum/aggregate khớp báo cáo audit, không có provider-specific copy/symlink, `skills-lock.json` được tạo. Skill **giữ lại** cho UAT-04.

Điều kiện còn mở (không rollback):

1. **Native discovery / selection trong fresh Agent session: NOT VERIFIED** trong lượt này (không mở phiên agent tương tác riêng an toàn). Có evidence catalog CLI + metadata; cần kiểm thử trực tiếp trước khi tuyên bố Discovery/Selection PASS đầy đủ.
2. **Upstream automatic update: KHÔNG hoạt động** với nguồn local snapshot — `skills check --project` báo không có skill để cập nhật; lock ghi `sourceType: local` và path tuyệt đối/tương đối tới `/tmp/...`.

Không commit / push trong lượt này.

---

## Preflight results

| Check | Result |
| --- | --- |
| Working tree sạch tại `e8d3a78` | PASS |
| Destination `.agents/skills/golang-security` trống | PASS |
| Không có `skills-lock.json` trước cài | PASS |
| Source commit `bac46b0bed2677f840837e16be2c790341bda2df` | PASS |
| Skill tree `07087f49965f376cfccc21c763cb5b1504023c8b` | PASS |
| 14 file SHA-256 khớp audit | PASS |
| Aggregate SHA-256 `15e05a88833b53462a5d69b5c6c9e73bddea2ace3c7cabd6590afac6842d4858` | PASS |
| Full static review SKILL + 12 references + evals (43 cases) | PASS — chỉ Markdown/JSON; không script |
| MIT LICENSE (upstream) | PASS — MIT, Copyright 2026 Samuel Berthe; SHA-256 `a6735e3815503be2fc1ae4813758cb3d0c24a5309df508309ce180cf5a4ead58` |
| Fixture install `skills@1.10.0 add <snap> -s golang-security -a codex -y` | PASS — chỉ `./.agents/skills/golang-security` + lock; 0 symlink; 0 `.cursor/.claude/.kiro/.codex` |

---

## Installation command (executed)

```sh
DISABLE_TELEMETRY=1 npx --yes skills@1.10.0 add \
  /tmp/golang-security-uat03-install-20261204/repo \
  --skill golang-security -a codex -y
```

- Mode: **copied** (không symlink) vào `./.agents/skills/golang-security`
- Summary CLI: `universal: Codex`
- Không sửa nội dung upstream skill
- Không sửa `AGENTS.md` / application source
- Không cài govulncheck/gosec / skill khác
- Không chạy evals/scripts ứng viên

---

## Exact installed files and checksums

Canonical root: `.agents/skills/golang-security/`

| Relative path | SHA-256 |
| --- | --- |
| `SKILL.md` | `8bcc0f7ff7d196aa498e0305b81c28f60c6e50a358626360f526c0cacc760bc4` |
| `evals/evals.json` | `88d584c25e5c8b9548ceac5e68d12f270a31dd9f9752554bfc9ed382eaee879f` |
| `references/architecture.md` | `0596335d458de12b3e74704119b8d6deb6fdb36e2ca2e628c4e7acd8587b3d70` |
| `references/checklist.md` | `4c73996ad4c4e70756f1319c261e01d10977d26c0050ebbee6e19ca513ed1fdb` |
| `references/cookies.md` | `c9e837265926da8bf2adfac6fa9198f57a2140c6e4a83a037b1345f00f35bf31` |
| `references/cryptography.md` | `5f9c2f1356189db66f948077467ac397b43b201f4f44b65669b24fdc86436fdb` |
| `references/filesystem.md` | `9b7fb420c288bdccb4af2c9ba052429916dc139f14dce2f5cea0d2d1961c1180` |
| `references/injection.md` | `041f2942b7e530ead2b098c5383abbe092469752a19fefe8840ecb0ca29f90a3` |
| `references/logging.md` | `86ba80ebcbf521822d388db0229fb0d82645baf41ac1eafa6294132718eab5a8` |
| `references/memory-safety.md` | `13d13a8207b28a7127fce6e291cf7bb6cbb4f0bf972ee9e951c060c887d236e8` |
| `references/network.md` | `7971416f2eb50ecd187dabd8121b619abdb38dea825f4f41379a6079dbb12dd0` |
| `references/secrets.md` | `81b1600445f73b24e68a916f3f38ddb80816ce63fc246c24af985d39d00a1249` |
| `references/third-party.md` | `7c17628923152a646870f10fac0ab679709fe7cc98031fd1b31cd94dafba0cd2` |
| `references/threat-modeling.md` | `e249413bd7ac9ed356d57333abada6dae2975242049dc55ef07a54bda1346326` |

**Aggregate content SHA-256:** `15e05a88833b53462a5d69b5c6c9e73bddea2ace3c7cabd6590afac6842d4858` — **MATCH**

Frontmatter: `name: golang-security`, `metadata.version: "1.2.2"`, `license: MIT`, `paths: **/*.go`.

---

## Lockfile verification

`skills-lock.json` (schema version 2):

```json
{
  "skills": {
    "golang-security": {
      "computedHash": "050d04076da4c392e80620b26688de64aab74da46f486f1fc784fa8a2f3b0444",
      "source": "../../../../../tmp/golang-security-uat03-install-20261204/repo",
      "sourceType": "local"
    }
  },
  "version": 2
}
```

| Field | Assessment |
| --- | --- |
| `sourceType: local` | Đúng với snapshot reviewed |
| `source` path | Trỏ `/tmp/...` — **ephemeral**; không phải GitHub URL bất biến trên remote |
| `computedHash` | Hash nội bộ CLI (khác aggregate audit) — giữ trong lock; content vẫn verify bằng SHA-256 từng file |
| Upstream update tracking | **Limitation:** `skills check --project` → “No project skills to update.” Không tuyên bố automatic update |

**MIT phân phối:** Skill mang `license: MIT` trong frontmatter. Bản `LICENSE` upstream đã xác minh (SHA-256 ở trên) nhưng CLI **không** copy `LICENSE` vào thư mục skill. Khi commit/phân phối project, nghĩa vụ MIT: giữ thông báo copyright/license trong hồ sơ này + frontmatter; khuyến nghị đính kèm hoặc trích dẫn LICENSE upstream trong commit message/docs nếu legal yêu cầu file riêng — **không** sửa nội dung skill.

---

## Provider mapping / duplicates

| Path | Status |
| --- | --- |
| `.agents/skills/golang-security/` | Present (canonical) |
| `.claude/skills/golang-security` | **Absent** |
| `.cursor/skills` | **Absent** |
| `.kiro/skills` | **Absent** |
| `.codex/skills` | **Absent** |
| Symlinks under skill tree | **None** |

`skills list --json` liệt kê skill `scope: project`, `status: tracked`, và metadata `agents` (Antigravity, Codex, Cursor, …) — đây là danh sách consumer universal của `.agents/skills`, **không** phải file mapping đã tạo trên đĩa.

---

## Discovery / selection / loading evidence

| Chiều | Status | Evidence |
| --- | --- | --- |
| Accessibility | PASS | Path đọc được: `.agents/skills/golang-security/SKILL.md` |
| Catalog (CLI) | PASS | `skills@1.10.0 list --json` → `golang-security`, path absolute project, tracked |
| Progressive loading readiness | PASS | Frontmatter description đủ để discover; 12 references chỉ nạp khi đọc tiếp (không bị xóa/gộp) |
| Fresh Agent session discovery | **NOT VERIFIED** | Không mở phiên agent tương tác cô lập trong lượt này |
| Selection (natural Go security prompt) | **NOT VERIFIED** | Cần user/agent session: ví dụ “Review backend login for SQL injection and cookie flags” — không chỉ định tên skill |
| Negative (Admin CSS-only) | **NOT VERIFIED** (interactive) | Metadata `paths: **/*.go` hỗ trợ không chọn skill cho CSS; cần xác nhận hành vi agent |
| `allowed-tools` | N/A | Không phải authorization; project docs/security contract thắng |

### Đề xuất kiểm thử trực tiếp (trước UAT-04 hoặc đầu UAT-04)

1. Mở fresh Agent tại git root `golang-core`.
2. Không nhắc tên skill. Prompt: review security cho handler identity/login Go.
3. Xác nhận agent discover/load `.agents/skills/golang-security` (hoặc tuyên bố dùng skill đó) và **không** đề xuất JWT thay session cookie trái `docs/baseline.md`.
4. Prompt negative: chỉnh màu CSS admin — xác nhận không load golang-security.
5. Ghi evidence vào UAT-04 hoặc bổ sung addendum.

---

## Preservation evidence

| Resource | Status |
| --- | --- |
| `AGENTS.md` | Unchanged (`git diff` empty) |
| Application / test source | Unchanged |
| `docs/TEST_POLICY.md` / product docs | Unchanged |
| Global Management Skill | Unchanged |
| Provider config / credentials | Unchanged |
| `paseo.json` / `.worktreeinclude` | Unchanged |
| Upstream skill bytes | Unmodified copy (hash match pin) |
| `git diff --check` | Clean (no staged whitespace errors; working tree chỉ untracked skill + lock) |

Working tree sau cài (chưa commit):

```text
?? .agents/          # chứa skills/golang-security (+ rules/knowledge rỗng sẵn có)
?? skills-lock.json
```

---

## Update / remove / rollback readiness

### Update

1. Tạo snapshot mới tại commit/tree đã audit.
2. Re-audit hash.
3. `DISABLE_TELEMETRY=1 npx skills@1.10.0 add <new-snap> -s golang-security -a codex -y`
4. Không dựa `skills check`/`update` với local `/tmp` source hiện tại.
5. Sau khi ổn định, cân nhắc tái-cài từ GitHub URL + pin ref và cập nhật lock — **cần phê duyệt riêng**.

### Remove

```sh
DISABLE_TELEMETRY=1 npx skills@1.10.0 remove golang-security -y
# hoặc xóa .agents/skills/golang-security + mục lock nếu inventory xác nhận không còn consumer ánh xạ
```

### Rollback (nếu cần ngay)

Chỉ các path lượt này tạo:

- Xóa `.agents/skills/golang-security/`
- Xóa `skills-lock.json` (toàn bộ lock hiện chỉ có skill này)
- Giữ `.agents/rules` và `.agents/knowledge` (đã tồn tại trước, rỗng)

Không cần rollback: không có unexpected writes ngoài phạm vi trên.

---

## Constraints compliance

| Constraint | Status |
| --- | --- |
| Không sửa nội dung upstream Skill | PASS |
| Không sửa AGENTS.md / app source | PASS |
| Không cài thêm Skills hoặc security tools | PASS |
| Không chạy scripts/evals ứng viên | PASS |
| Không fan-out sub-agents / worktree ngoài phạm vi | PASS |
| Không đổi Global Skills / provider / credentials | PASS |
| Docs/security contract ưu tiên | PASS (ghi trong vận hành) |
| `allowed-tools` ≠ authorization | PASS |
| Không commit/push | PASS |

---

## Logs / artifacts (local)

- Fixture + project install logs: `/tmp/golang-security-uat03-install-20261204/`
- Upstream LICENSE copy: `.../LICENSE.upstream`
- Snapshot repo pin: `.../repo` @ `bac46b0…`

---

## Kết luận

**CONDITIONAL GO** — Skill đã cài và sẵn sàng giữ cho UAT-04 với điều kiện hoàn tất kiểm thử discovery/selection trên fresh Agent session, và chấp nhận limitation update tracking của local lock.  

Chờ người dùng review (và quyết định commit riêng nếu muốn đưa skill lên remote).
