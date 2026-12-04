# PSS Pilot — License Preservation & Portable Lockfile Remediation

**Date:** 2026-12-04  
**Repository:** `golang-core` (`master`)  
**Baseline commit:** `b17352699b79d103da9c5fca171ecad0d5ac5475` (`b173526`)  
**Reference:** PSS commit `2daccde`, `docs/reports/license-portability-audit.md`  
**CLI:** `skills@1.10.1` (`DISABLE_TELEMETRY=1 npx -y skills@1.10.1`)

## Verdict

**CONDITIONAL GO**

The `golang-security` v1.2.2 installation is now normalized to a portable, GitHub-sourced `skills-lock.json` pinned to immutable upstream commit `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf`, all 14 original skill files remain byte-identical, isolated `--frozen-lockfile` restoration passes byte-identically, and the complete upstream MIT `LICENSE` is preserved alongside the redistributed skill at `.agents/skills/golang-security/LICENSE`.

**Condition / operational caveat:** Because `skills@1.10.1` hashes every file under `.agents/skills/golang-security/` when verifying against `computedHash`, preserving `LICENSE` inside `.agents/skills/golang-security/` causes `skills list` to report `"status": "modified"` and causes in-place `skills install --frozen-lockfile` (or future `skills update`) to treat the directory as drifted and restore the 14 upstream files without `LICENSE`. See [Remaining Limitations](#remaining-limitations).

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

### After (normalized via `skills@1.10.1`)

Command executed:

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

- Temporary/machine-specific path (`../../../../../tmp/golang-security-uat03-install-20261204/repo`) removed.
- `sourceType` changed from `local` to `github`; `source` set to `samber/cc-skills-golang`.
- `commit` pinned to `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` and `skillPath` set to `skills/golang-security/SKILL.md`.
- `computedHash` (`050d04076da4c392e80620b26688de64aab74da46f486f1fc784fa8a2f3b0444`) is unchanged and CLI-generated (not fabricated).
- Lockfile schema remains official version `2`.

---

## Upstream Provenance

| Attribute | Verified Value |
| --- | --- |
| Repository | `https://github.com/samber/cc-skills-golang` |
| Pinned commit | `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` (`HEAD` at time of verification, signed/verified by GitHub, 2026-12-01T12:56:25Z) |
| Upstream skill path | `skills/golang-security/` |
| Upstream skill tree SHA | `07087f49965f376cfccc21c763cb5b1504023c8b` (matches UAT-03 static audit tree SHA) |
| Skill name & version | `golang-security` — `metadata.version: "1.2.2"` (preserved; no upgrade) |
| Upstream license | MIT License — `Copyright (c) 2026 Samuel Berthe` |
| Upstream `LICENSE` path | Repository root `LICENSE` at `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` |

---

## License Preservation

The complete upstream MIT `LICENSE` was fetched from `https://raw.githubusercontent.com/samber/cc-skills-golang/545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf/LICENSE` and saved verbatim alongside the redistributed skill at `.agents/skills/golang-security/LICENSE`.

| Check | Result |
| --- | --- |
| Destination | `.agents/skills/golang-security/LICENSE` |
| Size | `1070` bytes |
| Copyright notice | `Copyright (c) 2026 Samuel Berthe` (MIT License, complete text) |
| SHA-256 | `a6735e3815503be2fc1ae4813758cb3d0c24a5309df508309ce180cf5a4ead58` (matches UAT-03 audit & upstream) |

### Impact of Adding `LICENSE` on `skills@1.10.1` Behavior

Verified against both scratch workspaces and the actual repository:

| Operation | Behavior with `.agents/skills/golang-security/LICENSE` present |
| --- | --- |
| `skills-lock.json` `computedHash` | Remains `050d04076da4c392e80620b26688de64aab74da46f486f1fc784fa8a2f3b0444` (upstream 14-file hash). Local directory hash differs because of the added `LICENSE` file. |
| `skills list --json` | Reports `sourceType: "github"`, `source: "samber/cc-skills-golang"`, and `"status": "modified"` (due to local `LICENSE`). |
| `skills install -a codex --frozen-lockfile --dry-run` | Exits `0`; warns `golang-security does not match skills-lock.json; would restore the locked version` from `samber/cc-skills-golang/skills/golang-security#545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf`. |
| `skills install -a codex --frozen-lockfile` (in-place) | Exits `0` without modifying `skills-lock.json`, but detects hash drift and re-downloads the locked 14-file tree — **removing** `.agents/skills/golang-security/LICENSE`. |
| `skills update --project -y` | Exits `0`; reports `✓ All project skills are up to date`; leaves `skills-lock.json` and `.agents/skills/golang-security/LICENSE` untouched while upstream is unchanged. |

---

## Content Integrity Verification

After running `skills@1.10.1 add samber/cc-skills-golang --skill golang-security -a codex -y`, `git diff .agents/skills/golang-security/` was empty (0 byte changes across all 14 files).

| Relative path (`.agents/skills/golang-security/`) | SHA-256 | Matches Baseline `b173526` |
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
| `LICENSE` *(added)* | `a6735e3815503be2fc1ae4813758cb3d0c24a5309df508309ce180cf5a4ead58` | NEW (verbatim upstream MIT) |

---

## Isolated Frozen-Lockfile Restoration Result

Tested in a clean, isolated git workspace containing **only** the remediated `skills-lock.json`:

```sh
DISABLE_TELEMETRY=1 npx -y skills@1.10.1 install -a codex --frozen-lockfile
```

| Verification | Result |
| --- | --- |
| Exit code | `0` (`◆ Restored golang-security`) |
| Lockfile mutated? | No (`diff -u` confirmed byte-identical) |
| Restored file count | 14 files under `.agents/skills/golang-security/` |
| Content match vs repo (excluding `LICENSE`) | PASS (`diff -rq --exclude=LICENSE` confirmed 14/14 files byte-identical) |
| Provider-specific copies or symlinks created | None (`.claude`, `.cursor`, `.kiro`, `.codex` absent) |
| `LICENSE` restored by CLI? | No — upstream stores `LICENSE` at repo root, not inside `skills/golang-security/` |

---

## Exact Changed Files

Only files within the authorized scope were modified or added:

- `M skills-lock.json`
- `A .agents/skills/golang-security/LICENSE`
- `A docs/project-skills-license-portability-remediation.md`

Verified unchanged:

- Zero application source files (`cmd/`, `internal/`, `pkg/`, `admin/`, `go.mod`, `go.sum`, etc.).
- Zero unrelated skills under `.agents/skills/`.
- Zero provider-specific directories, copies, or symlinks (`.claude/skills/` remains empty; `.cursor`, `.kiro`, `.codex` absent).
- Zero Paseo, Flowly, or daemon configuration changes.

---

## Remaining Limitations

1. **CLI hash drift with co-located `LICENSE`:** `skills@1.10.1` includes all files inside `.agents/skills/golang-security/` when computing the local directory hash, while upstream `samber/cc-skills-golang` places `LICENSE` at the repository root rather than inside `skills/golang-security/`. Consequently:
   - `skills list --json` reports `"status": "modified"`.
   - Running `skills install --frozen-lockfile` (or `skills update` when a new upstream version is published) inside a checked-out repo will overwrite `.agents/skills/golang-security/` and remove `LICENSE`. After any such CLI restore/update, restore `.agents/skills/golang-security/LICENSE` via `git checkout -- .agents/skills/golang-security/LICENSE` (or re-verify against the new upstream commit's `LICENSE`).
2. **Isolated restore omits `LICENSE`:** Restoring solely from `skills-lock.json` in a fresh directory without checking out `.agents/skills/golang-security/LICENSE` from Git reproduces the 14 skill files only; MIT license compliance for redistributed copies relies on the Git-tracked `.agents/skills/golang-security/LICENSE` file.
3. **Network dependency for restoration:** `skills install --frozen-lockfile` fetches from GitHub (`samber/cc-skills-golang` at commit `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf`) and requires GitHub network access.
