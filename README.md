# GitArc — Parabolic Git & PR Lifecycle Cockpit

**[English](README.md)** · **[Türkçe](README.tr.md)** · **[How-To Guide](docs/HOW_TO.md)**

[![CI](https://github.com/syhgorath/gitarc/actions/workflows/ci.yml/badge.svg)](https://github.com/syhgorath/gitarc/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/syhgorath/gitarc)](https://github.com/syhgorath/gitarc/releases/latest)
[![Stars](https://img.shields.io/github/stars/syhgorath/gitarc?style=flat)](https://github.com/syhgorath/gitarc/stargazers)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Live Demo](https://img.shields.io/badge/live%20demo-open-3fb950)](https://syhgorath.github.io/gitarc/)

**GitArc** is a zero-dependency local cockpit that visualizes Git and GitHub lifecycles with a **parabolic rail topology** instead of flat `git log` trees. It unifies your local branches (`HEAD`, uncommitted files, `origin` divergence) with GitHub Remotes, Pull Requests, Reviews, and GitHub Actions CI on a single SVG canvas. It is an independent sibling project sharing the design and security DNA of [KeyLab (`sshpocket`)](https://github.com/syhgorath/keylab).

![GitArc cockpit: parabolic rails, KPI chips, and bottom dock](docs/screenshots/kokpit.svg)

> **Status: active beta.** GitArc is built and maintained independently; **signed 5-platform CLI binaries** and **native desktop installers** (macOS `.dmg`, Windows `.msi`/`-setup.exe`, Linux `.deb`/`.AppImage` with built-in signed updates) are published on [GitHub Releases](https://github.com/syhgorath/gitarc/releases). The UI supports **English (default) and Turkish** (`EN/TR` toggle in the top bar).
>
> **Try it safely:** open the [live demo](https://syhgorath.github.io/gitarc/) or run `./gitarc -repo sim` (touches no real repository). On real repos, mutating actions like push/merge always require your confirmation; `--force` push is never used. If something breaks, please [open an issue](https://github.com/syhgorath/gitarc/issues).

## Parabolic metaphor

| Region | Meaning |
| :--- | :--- |
| **Central rail (`main`)** | Commit nodes, tags, and `origin/main ↑ / ↓` sync delta |
| **Remote (upper hemisphere)** | Pushed branches with open Pull Requests and CI status |
| **Local (lower hemisphere)** | Unpushed local branches and dirty working tree (`wip/working-tree`), dashed purple arc |
| **Closed green arc** | Merged branches returning to `main` |
| **Colored arcs** | Red: CI failure · Orange: merge conflict · Amber pulse: CI running |
| **Dashed trace** | Short animated trace when a local branch is pushed and promoted to a remote PR |

Top-left `Remote (PR)` and bottom-left `Local` pills act as filters alongside the base-branch picker (`⚙ main`), `🗂 History`, and `⏳ Long-Lived` chips.

![Corner labels and chips: Remote / Local, base picker, History, Long-Lived](docs/screenshots/ust-cubuk-ve-cipler.png)

As branches crowd together, lane count scales without an artificial cap, spine nodes expand dynamically, and outer arcs nest cleanly over inner arcs.

## Highlights

### Publish & Merge Queue (unified 2-tab modal)
The single **`🚦 Queue`** button in the top bar (with a live pending-item badge) unifies both publishing local branches and merging open PRs under one 2-tab modal:

- **Tab ① — Publish (`Local → PR`):** Push multiple local branches (+ open missing PRs) with one confirmation and optionally kick off the merge queue immediately. Automatically opens when there are no open PRs yet.
- **Tab ② — Merge Queue (`PR → main`):** On a protected `main` ("branch must be up to date" + required CI), solves multi-PR merging in three tiers:

1. **Plan (read-only):** Simulates merging the selected PRs onto `main` in order in memory (`git merge-tree`); never touches your working tree, index, or refs. Shows which PR conflicts, where the queue stops, and estimated CI rounds.
2. **Step by step:** Computes the next action for the head PR (`update` / `merge` / `wait` / `blocked`) and applies a single step only after you confirm the plan fingerprint.
3. **Automatic run:** Once you approve the plan, the server runs in the background: update branch → wait for green CI → merge with `--match-head-commit` → advance to next. **Stops on the first problem** (conflict, red CI, review block, external push, timeout). Live runs are pinned to their own project so you can switch projects in the UI while the run continues in the background (marked with `⏳`). Never resumes automatically after restart.

Cards in an active run show `🚦 Queued 2/5` / `⏳ Processing · Waiting CI` (and keep `⏳ Merging… (Cancel)` while the queue finishes after CI turns green) plus a dashed amber target curve to the spine. Unknown CI is **never assumed green**; branch protection is never bypassed (no `--admin`).

![Publish and Merge Queue 2-tab modal](docs/screenshots/kuyruk.svg)

**Single PRs use the same engine:** `⏳ Merge when CI passes` starts a 1-PR server run (survives page reloads; second click stops it). Behind branches show `↻ Update & Merge`.

### Branch Protection (`main Protected`)
The `🛡️ main Protected` button distinguishes `Active`, `Unprotected`, and `Unknown`—unreadable protection is never shown as "unprotected". Plans **only strengthen** rules, preserve unmanaged fields on `PUT`, and require a plan fingerprint before applying. Rulesets are read in read-only mode.

![Branch protection modal: Current → Profile → Changes](docs/screenshots/koruma.svg)

### Local remnants & fresh local branches
Unpushed local branches sit on the lower rail (`Uncommitted · No PR`, `Committed · No PR`, `Unpushed · PR exists`). Merged branches that still have a local copy show `💻 Local` + `🧹`; clean merged green pills hide `🧹`.

### Error Radar & 2-column bottom dock
The streamlined 2-column bottom dock pairs **Branch & CI/CD** actions on the left with a wide **Radar & Logs** panel on the right. CI failures (PR, `main`, and `v*` release workflows), merge conflicts, Cross-PR file collisions, `origin: gone` remnants, forgotten `git stash` entries (with diff view & drop), rejected action errors, and missing environment prerequisites (`gh` CLI, `gh auth login`, `git >= 2.38`) appear as full-width cards with condensed logs, copyable commands, 1-click **`↻ Re-run Failed`** (`gh run rerun --failed`), and 1-click **`🤖 Copy AI Prompt`** (also available directly on `main CI` and PR CI detail cards).

![Error radar: CI failure card, steps, and live diff](docs/screenshots/hata-radari.png)

### Merged PR details & file-by-file diff
Selecting a merged branch shows the real GitHub PR title, body, author, and per-file `A`/`M`/`D` diff stats (`+added / -deleted`). Clicking any file opens the full diff viewer for the merge commit even after the branch is deleted.

![Merged PR details and changed files](docs/screenshots/birlesmis-pr-detay.svg)

### Post-merge `main` & release CI
The `main CI` badge in the top bar tracks workflows running on the spine tip (`origin/<defaultBranch>` and matching `v*` tag workflows like `Desktop Packages` / `Release Artifacts`) with per-check status, condensed failure logs, Error Radar alerts, and MCP `gitarc_ci_failure_digest` integration. Stale green from a previous commit is never shown for a fresh tip.

### Release Studio, live release tracking & 1-click signed updates
The `🏷️ Release` modal supports three modes: **Tag & GitHub Release**, **Release PR (CHANGELOG)**, and **Custom Script (`.gitarc.json`)** with local `ssh-ed25519` signing. It enforces a **`main` CI gate** (blocking publish while `main` tests are running or failing), automatically opens a **`chore/changelog-<ver>`** archive PR in an isolated worktree after publishing so the next release only contains fresh entries, and tracks the latest `v*` tag's Draft/Published + workflow status live in the Release Studio header, top bar, and Error Radar (with 1-click **`↻ Re-run Failed`**). Both the standalone CLI (`internal/selfupdate`) and the native Tauri v2 desktop app (`tauri-plugin-updater` with 1-click automatic restart) verify cryptographic signatures before installing updates.

![Release Studio modal](docs/screenshots/release.svg)

### Conflict Resolution Studio
Conflicting files render side-by-side: real 3-way `git merge-file` hunks on the left (**current**) and live preview on the right (**result**), with file-type-aware `★ RECOMMENDED` strategies (`union`, `ours`, `theirs`, or manual edit). Resolution runs in an isolated temporary `git worktree` and passes `go vet ./...` (when `go.mod` exists) before pushing—never touching your dirty working directory.

![Conflict Resolution Studio](docs/screenshots/cakisma-studyosu.svg)

### Interactive tour & Light/Dark theme
`?` launches a 5-step bilingual spotlight tour; `◐` switches between dark and light themes; `EN/TR` switches interface language; clicking the version pill at top-left opens **Version & Updates** while `🛡️ main Protected` opens **Branch Protection**.

![Light theme](docs/screenshots/acik-tema.svg)

### More capabilities
- **Base branch picker:** Auto-detects `origin/HEAD` (and remote symref); override per project with `⚙`.
- **Long-lived branch protection:** `develop`, `release/*`, `1.x` are protected from prune/delete.
- **Direct `main` push & unpushed spine parabola:** When local `main` is ahead of `origin/main` (`↑N > 0`), both a top-right **`⬆ Push main (↑N)`** shortcut and a lower-rail **`main (local)`** parabolic card appear with a clickable per-commit diff list (respects branch protection, `-team` mode, and `↓N > 0` guards; never force-pushes).
- **Zero-touch mega-repo scaling:** SHA-keyed `evalCache`, 40-branch window, inverted-index Cross-PR engine, `👤 My Branches`, folder/file path lens (`📂`).
- **Team server mode (`-team`):** Locks shared-`HEAD` mutations while keeping isolated worktree conflict resolution and remote PR operations available.
- **Multi-project & Serverless mode:** Manage multiple local repos (`~/.gitarc/projects.json`), or open `web/index.html` directly to run offline via `LocalFallbackEngine`.

## Quick start

### Desktop app (macOS / Windows / Linux)
Download the latest installer from [Releases](https://github.com/syhgorath/gitarc/releases) (`.dmg` for macOS, `.msi`/`.exe` for Windows, `.deb`/`.AppImage` for Linux) — **no Go, Node, Python, or Rust required**.

- **macOS (Homebrew Cask — recommended):**
  ```bash
  brew install --cask --no-quarantine syhgorath/tap/gitarc
  ```
  *(Or download `.dmg` from Releases; builds are not Apple-notarized yet, so if Gatekeeper prompts on first launch, right-click `GitArc.app` → **Open** or run `xattr -cr /Applications/GitArc.app`.)*
- **Linux (Debian / Ubuntu one-liner via `apt`):**
  ```bash
  curl -fsSL https://raw.githubusercontent.com/syhgorath/gitarc/main/scripts/install-linux.sh | sh
  ```
  *(Or install `.deb` with `sudo apt install ./GitArc_*.deb`, or run `chmod +x GitArc_*.AppImage && ./GitArc_*.AppImage`.)*
- **Windows:** Run `GitArc_*_x64-setup.exe` or `.msi` from [Releases](https://github.com/syhgorath/gitarc/releases) *(official Winget manifests are generated with every release)*. If SmartScreen prompts *"Windows protected your PC"*, click **More info → Run anyway**. GitArc automatically detects standard Git for Windows and GitHub CLI install paths even if `PATH` hasn't refreshed.
- **Prerequisites:**
  - **`git` 2.38+ (required):** Core local Git operations, zero-touch conflict radar (`git merge-tree --write-tree`), and isolated worktree resolution.
  - **[`gh` CLI](https://cli.github.com/) (`gh auth login`) — optional, recommended:** All local Git features work without `gh`, but installing and signing into `gh` unlocks GitHub PRs, CI tracking, `↻ Re-run Failed`, Merge Queue, Branch Protection, and Releases. GitArc notifies you gently in Error Radar if anything is missing.

### Build from source (CLI / MCP / Team Server)

```bash
git clone https://github.com/syhgorath/gitarc.git && cd gitarc && go build -o gitarc .
```

Or try the zero-install [live demo](https://syhgorath.github.io/gitarc/) right in your browser.

Requirements: Go (version in `go.mod`; `GOTOOLCHAIN` auto-fetches if needed) and **`git` 2.38 or newer** (conflict/queue planning uses `git merge-tree --write-tree`). For GitHub features (PR, CI, branch protection), install and authenticate [`gh` CLI](https://cli.github.com/); without `gh`, all local Git features still work.

```bash
# Build and open the current Git repository in live mode
go build -o gitarc .
./gitarc

# Open in demo simulation mode (touches no real repo)
./gitarc -repo sim

# Open a specific local repository
./gitarc -repo /path/to/repo
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-addr` | `127.0.0.1:7432` | Local listen address |
| `-repo` | `.` | Repository path (`sim` for demo mode) |
| `-demo` | `false` | Start with a sample playground repo |
| `-open` | `true` | Auto-open default browser |
| `-team` | `false` | Shared team-server protection |
| `-mcp` | `false` | Run as stdio MCP JSON-RPC 2.0 server |

## MCP integration (AI agents)

The `🔌 MCP` modal generates a ready-to-paste config using the running binary path, with checkboxes for opt-in remote-writing tools (`env`):

![MCP modal: configuration and tool groups](docs/screenshots/mcp.svg)

`./gitarc -mcp -repo .` starts a zero-dependency `stdio` JSON-RPC 2.0 server (Claude Code, Cursor, Antigravity, etc.):

| Tool | Purpose |
| :--- | :--- |
| `gitarc_status` | Cockpit status. Defaults to compact summary (`detail=compact`: active branch, dirty files, `unfinished` unpushed work, `recentErrors`, diagnostics, open PRs, queue run). Pass `branch=<name>` for full single-branch details or `detail=full` for the full snapshot |
| `gitarc_check_conflicts` | Read-only `git merge-tree` conflict & Cross-PR collision report |
| `gitarc_ci_failure_digest` | Condensed CI failure summary (both open PRs and `main` / tag workflows), check statuses, and log excerpt |
| `gitarc_sync_main` | Fast-forward `origin/main` without touching dirty files |
| `gitarc_queue_plan` | Read-only in-memory sequential merge queue simulation |
| `gitarc_update_branch_plan` / `gitarc_update_branch` | Plan & apply base-into-PR merge + push (**opt-in:** `GITARC_MCP_ALLOW_UPDATE=1` + plan `fingerprint`) |
| `gitarc_queue_step_plan` / `gitarc_queue_step` | Plan & apply a single queue step (**opt-in:** `GITARC_MCP_ALLOW_QUEUE=1` + plan `fingerprint`) |
| `gitarc_queue_run_plan` / `gitarc_queue_run` | Plan & start background auto-merge queue (**opt-in:** `GITARC_MCP_ALLOW_QUEUE_RUN=1` + plan `fingerprint`) |
| `gitarc_queue_run_status` / `gitarc_queue_run_stop` | Inspect or stop an active queue run (stop is always allowed) |
| `gitarc_fast_merge_plan` / `gitarc_fast_merge_run` | Plan & run fast merge using required checks only (no branch update, no CI wait, stops on first 409/422, remote-only optional delete; **opt-in:** `GITARC_MCP_ALLOW_FAST_MERGE=1` + plan `fingerprint`) |
| `gitarc_conflict_plan` / `gitarc_resolve_conflict` | Read-only conflict inspection & isolated worktree resolution (**opt-in:** `GITARC_MCP_ALLOW_RESOLVE=1` + plan `fingerprint`) |
| `gitarc_propose_commit` | Sends a Commit & PR Proposal Card to the UI for human review (never commits directly) |
| `gitarc_cleanup_candidates` | Lists prunable merged/gone branches with proof (read-only) |
| `gitarc_release_plan` / `gitarc_release_apply` | Plan & publish a release by channel (main = stable `v1.2.3`, other channels = pre-release `v1.2.3-beta.1`) (**opt-in:** `GITARC_MCP_ALLOW_RELEASE=1` + plan `fingerprint`) |
| `gitarc_scan_secrets` | Scans paths for API keys, private keys, `.env`, and user home path leaks |
| `gitarc_audit_log` | Project-scoped cockpit & MCP audit logs (`repoId="all"` for all projects) |
| `gitarc_protection_status` / `gitarc_protection_plan` / `gitarc_protection_apply` | Inspect, plan, and strengthen branch protection (**opt-in:** `GITARC_MCP_ALLOW_PROTECTION=1` + plan `fingerprint`) |

## Security model

- Binds strictly to `127.0.0.1` with `Host` validation (DNS rebinding guard).
- `HttpOnly; SameSite=Strict` session cookie + `X-Requested-With: gitarc` and `Origin` checks on `POST` (CSRF).
- Project binding header (`X-GitArc-Repo`) prevents stale tabs from mutating another active project (`409 repo_mismatch`).
- Strict `Content-Security-Policy` (`style-src-attr 'none'`): zero inline `style` attributes in the UI.
- Input validation on branch names/IDs; secret patterns and `git add -A` blocked by default (configurable via `.gitarc`).
- Conflict detection and resolution never touch uncommitted files in your active working tree.

## Development & testing

```bash
go vet ./...
go test -count=1 -race -cover ./...
go build -o gitarc .
for f in web/*.js web/modules/*.js; do node --check "$f"; done
```

- Pure Go standard library (`go.mod` has zero external dependencies); `web/` is embedded via `//go:embed web`.
- Native desktop shell lives in `desktop/` (Tauri v2 + Go sidecar): build locally with `npm --prefix desktop run build` (requires Rust + Node; core Go binary stays 100% zero-dependency).
- Tests use real temporary Git repositories, a fake `gh` stub, and local bare remotes—no network access, never touches `~/.gitarc`.
- Frontend pure logic is tested with Node's built-in test runner (`tests/js/*.test.mjs`, also executed by `go test`).

More docs: [README.tr.md](README.tr.md) (Turkish), [HANDOVER.md](HANDOVER.md) (architecture & engineering guide), [AGENTS.md](AGENTS.md) (workspace rules), [CHANGELOG.md](CHANGELOG.md), [docs/PLAN.md](docs/PLAN.md).

## Related projects

- **[KeyLab (`keylab`)](https://github.com/syhgorath/keylab):** Modular macOS SSH launcher carried on a USB drive with Keychain-backed passphrases and zero secrets on disk.
- **[Linux Hardening (`linux-hardening`)](https://github.com/syhgorath/linux-hardening):** Ansible-based Linux server hardening suite (Ubuntu 26.04 first, extensible).
- **[Utility (`utility`)](https://github.com/syhgorath/utility):** Ready-to-use `sshpocket` / KeyLab server setup modules for Docker, Nginx, MariaDB, and Redis.

## License

GitArc is released under the [MIT License](LICENSE). Provided as-is, without warranty.

## Support

GitArc is free and open source. If you find it useful, you can support development via [GitHub Sponsors](https://github.com/sponsors/syhgorath)—stars, bug reports, and contributions are just as appreciated.
