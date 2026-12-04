# PSS Pilot — License Preservation & Portable Lockfile Remediation

**Date:** 2026-12-04  
**Repository:** `golang-core` (`master`)  
**Initial baseline:** `b17352699b79d103da9c5fca171ecad0d5ac5475` (`b173526`)  
**Intermediate commit (lockfile normalization):** `50c446772ad094234089bd8eed17fdf94e369904` (`50c4467`)  
**Reference:** PSS commit `2daccde`, `docs/reports/license-portability-audit.md`  
**CLI:** `skills@1.10.1` (`DISABLE_TELEMETRY=1 npx -y skills@1.10.1`)

## Verdict

**GO**

All remediation requirements and verification checks passed:

- `skills-lock.json` is portable, GitHub-sourced (`samber/cc-skills-golang`), and pinned to immutable upstream commit `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` with no temporary or machine-specific paths.
- `golang-security` remains at `metadata.version: "1.2.2"` with all 14 original upstream skill files byte-identical.
- The complete verbatim upstream MIT `LICENSE` is preserved at `.agents/licenses/golang-security.LICENSE` (outside the hashed skill directory), eliminating the CLI hash mismatch.
- `skills@1.10.1 list --json` reports `"status": "tracked"` (no longer `"modified"`).
- `skills@1.10.1 install -a codex --frozen-lockfile --dry-run` reports zero content drift (`1 skill already installed`).
- Isolated full-repository checkout and `--frozen-lockfile` restoration preserve `.agents/licenses/golang-security.LICENSE`, reproduce all 14 skill files byte-identically, leave `skills-lock.json` unchanged, and create no provider-specific copies or symlinks.

---

## Before / After Lockfile

### Before (`b173526`)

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

### After (`50c4467` — unchanged in final correction)

Normalized via:

```sh
DISABLE_TELEMETRY=1 npx -y skills@1.10.1 add samber/cc-skills-golang --skill golang-security -a codex -y
```

```json
{
  "skills": {
    "golang-security": {
      "commit": "545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf",
      "computedHash": "050d04076da4c392e80620b26688de64aab74da46f486f1fc784fa8a2f3b0444",
      "skillPath": "skills/golang-security/SKILL.md",
      "source": "samber/cc-skills-golang",
      "sourceType": "github"
    }
  },
  "version": 2
}
```

- `skills-lock.json` remained byte-identical to `50c4467` during the license placement correction (`git diff skills-lock.json` = 0 lines).
- Official lockfile schema version `2`; CLI-generated `computedHash` untouched.

---

## Upstream Provenance

| Attribute | Verified Value |
| --- | --- |
| Repository | `https://github.com/samber/cc-skills-golang` |
| Pinned commit | `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` (signed/verified by GitHub, 2026-12-01T12:56:25Z) |
| Upstream skill path | `skills/golang-security/` |
| Upstream skill tree SHA | `07087f49965f376cfccc21c763cb5b1504023c8b` (matches UAT-03 static audit) |
| Skill name & version | `golang-security` — `metadata.version: "1.2.2"` (preserved; no upgrade) |
| Upstream license | MIT License — `Copyright (c) 2026 Samuel Berthe` |
| Upstream `LICENSE` path | Repository root `LICENSE` at `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` |

---

## License Preservation & Skill-to-License Mapping

In `50c4467`, placing `LICENSE` inside `.agents/skills/golang-security/LICENSE` caused `skills@1.10.1` to detect local directory hash drift (`"status": "modified"`), because the CLI hashes all files inside `.agents/skills/<skill>/` while upstream stores `LICENSE` at the repository root.

To preserve both verbatim MIT license compliance and clean lockfile integrity, the file was moved verbatim (`git mv`) to `.agents/licenses/golang-security.LICENSE`.

### License-to-Skill Mapping

| Installed Skill Directory | Preserved License File | Upstream Source & Revision | License & SHA-256 |
| --- | --- | --- | --- |
| `.agents/skills/golang-security/` | `.agents/licenses/golang-security.LICENSE` | `samber/cc-skills-golang` @ `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` | MIT (`Copyright (c) 2026 Samuel Berthe`), `1070` bytes, SHA-256 `a6735e3815503be2fc1ae4813758cb3d0c24a5309df508309ce180cf5a4ead58` |

### Redistribution Requirements

- Within `golang-core`, `.agents/licenses/golang-security.LICENSE` is committed alongside `.agents/skills/golang-security/` to satisfy the MIT license notice and permission-notice preservation obligation for the repository as a whole.
- **Independent redistribution requirement:** Distributing or copying `.agents/skills/golang-security/` independently from this project (e.g., into another repository, archive, or package) **must** include its corresponding license file (`.agents/licenses/golang-security.LICENSE`) alongside the redistributed skill.
- When upgrading `golang-security` to a future upstream commit, re-verify the upstream `LICENSE` at the new pinned commit and update `.agents/licenses/golang-security.LICENSE` if upstream copyright or license text changes.

---

## CLI & Lockfile Integrity Verification (`skills@1.10.1`)

| Check | Command | Result |
| --- | --- | --- |
| Skill tracking status | `DISABLE_TELEMETRY=1 npx -y skills@1.10.1 list --json` | PASS — `"status": "tracked"`, `"source": "samber/cc-skills-golang"`, `"sourceType": "github"` |
| Frozen-lockfile dry-run | `DISABLE_TELEMETRY=1 npx -y skills@1.10.1 install -a codex --frozen-lockfile --dry-run` | PASS (exit `0`) — `1 skill already installed (use --force to reinstall)`; zero content drift |
| Project update check | `DISABLE_TELEMETRY=1 npx -y skills@1.10.1 update --project -y` | PASS (exit `0`) — `✓ All project skills are up to date`; lockfile and external `LICENSE` unchanged |
| Lockfile diff vs `50c4467` | `git diff skills-lock.json` | PASS — 0 lines changed (byte-identical) |

---

## Content Integrity Verification

All 14 original upstream skill files under `.agents/skills/golang-security/` remain byte-identical to baseline `b173526` and `50c4467`:

| Relative path (`.agents/skills/golang-security/`) | SHA-256 | Status |
| --- | --- | --- |
| `SKILL.md` | `8bcc0f7ff7d196aa498e0305b81c28f60c6e50a358626360f526c0cacc760bc4` | PASS |
| `evals/evals.json` | `88d584c25e5c8b9548ceac5e68d12f270a31dd9f9752554bfc9ed382eaee879f` | PASS |
| `references/architecture.md` | `0596335d458de12b3e74704119b8d6deb6fdb36e2ca2e628c4e7acd8587b3d70` | PASS |
| `references/checklist.md` | `4c73996ad4c4e70756f1319c261e01d10977d26c0050ebbee6e19ca513ed1fdb` | PASS |
| `references/cookies.md` | `c9e837265926da8bf2adfac6fa9198f57a2140c6e4a83a037b1345f00f35bf31` | PASS |
| `references/cryptography.md` | `5f9c2f1356189db66f948077467ac397b43b201f4f44b65669b24fdc86436fdb` | PASS |
| `references/filesystem.md` | `9b7fb420c288bdccb4af2c9ba052429916dc139f14dce2f5cea0d2d1961c1180` | PASS |
| `references/injection.md` | `041f2942b7e530ead2b098c5383abbe092469752a19fefe8840ecb0ca29f90a3` | PASS |
| `references/logging.md` | `86ba80ebcbf521822d388db0229fb0d82645baf41ac1eafa6294132718eab5a8` | PASS |
| `references/memory-safety.md` | `13d13a8207b28a7127fce6e291cf7bb6cbb4f0bf972ee9e951c060c887d236e8` | PASS |
| `references/network.md` | `7971416f2eb50ecd187dabd8121b619abdb38dea825f4f41379a6079dbb12dd0` | PASS |
| `references/secrets.md` | `81b1600445f73b24e68a916f3f38ddb80816ce63fc246c24af985d39d00a1249` | PASS |
| `references/third-party.md` | `7c17628923152a646870f10fac0ab679709fe7cc98031fd1b31cd94dafba0cd2` | PASS |
| `references/threat-modeling.md` | `e249413bd7ac9ed356d57333abada6dae2975242049dc55ef07a54bda1346326` | PASS |

External preserved license:

| Path | SHA-256 | Status |
| --- | --- | --- |
| `.agents/licenses/golang-security.LICENSE` | `a6735e3815503be2fc1ae4813758cb3d0c24a5309df508309ce180cf5a4ead58` | PASS (byte-identical to upstream `LICENSE`) |

---

## Isolated Full-Repository Checkout & Frozen-Lockfile Restoration Result

Verified in an isolated full repository clone with `.agents/licenses/golang-security.LICENSE` in place:

1. `skills@1.10.1 list --json` → `"status": "tracked"`.
2. `skills@1.10.1 install -a codex --frozen-lockfile` (with skill already present) → exit `0`, `1 skill already installed (use --force to reinstall)`, zero drift.
3. Deleted `.agents/skills/golang-security` and ran `skills@1.10.1 install -a codex --frozen-lockfile`:
   - Exit code: `0` (`◆ Restored golang-security`).
   - `.agents/licenses/golang-security.LICENSE`: preserved untouched (`a6735e3815503be2fc1ae4813758cb3d0c24a5309df508309ce180cf5a4ead58`).
   - `skills-lock.json`: byte-identical (`diff -u` empty).
   - `.agents/skills/golang-security/`: all 14 upstream files byte-identical (`diff -rq` empty).
   - Provider-specific copies or symlinks: `0` symlinks; `.claude/skills/`, `.cursor/`, `.kiro/`, `.codex/` absent.

---

## Exact Changed Files

### Final License Placement Correction (since `50c4467`)

- `R100 .agents/skills/golang-security/LICENSE -> .agents/licenses/golang-security.LICENSE`
- `M docs/project-skills-license-portability-remediation.md`

### Cumulative Changes (since initial baseline `b173526`)

- `M skills-lock.json`
- `A .agents/licenses/golang-security.LICENSE`
- `A docs/project-skills-license-portability-remediation.md`

Verified unchanged:

- Zero application source files.
- Zero changes to the 14 upstream files in `.agents/skills/golang-security/`.
- Zero unrelated skills, provider-specific copies/symlinks, Paseo, or Flowly changes.

---

## Remaining Notes

1. **Independent skill redistribution:** Because `LICENSE` is stored at `.agents/licenses/golang-security.LICENSE` (outside `.agents/skills/golang-security/`), anyone copying or distributing `.agents/skills/golang-security/` independently from `golang-core` must explicitly include `.agents/licenses/golang-security.LICENSE`.
2. **Network access for CLI restoration:** Restoring `.agents/skills/golang-security/` from `skills-lock.json` via `skills install --frozen-lockfile` fetches commit `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` from GitHub and requires network access to GitHub.
