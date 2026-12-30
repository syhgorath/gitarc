# GitArc Roadmap

**[English](ROADMAP.md)** · **[README (EN)](README.md)** · **[README (TR)](README.tr.md)**

This roadmap tracks what is already shipped in GitArc and what is planned next. GitArc stays committed to its core rules throughout every milestone: **zero external Go dependencies**, **strict CSP**, **honest status reporting** (never faking green CI or unprotected state), **zero-touch working trees**, and **explicit confirmation** for mutating actions.

---

## Shipped (`v0.10.x` — Current)

- **Parabolic Git & PR Lifecycle Cockpit** with unlimited lanes, 2.5D multi-channel rails (`main` / `beta` / `develop` / `release/*`), base branch picker, light/dark themes, and EN/TR interface.
- **3-Tab Publish & Merge Queue (`🚦 Queue`):**
  - **① Publish (`Local → PR`):** 3 modes (`serial` 1-at-a-time CI-friendly pipeline, `pr_only`, `batch_queue`) with **topological + FIFO ordering** (stacked branches base-first; independent branches oldest commit first).
  - **② Merge Queue (`PR → main`):** in-memory `git merge-tree` sequential simulation, recursive `virtualBase` Conflict Studio, `CANCELLED` runner-cancellation detection + 1 auto-retry, and **per-project dynamic limits** (`PR fetch` / `Plan batch`).
  - **③ ⚡ Fast Merge:** evaluates only required checks from Rulesets / Branch Protection, fail-closed on missing/unreadable rules, merges with `sha` lock, stops on first 409/422.
- **📊 Multi-Repo Overview Dashboard:** fast local Git summary + cached GitHub metrics across all registered repos without API bombardment, with per-repo `🔄 Refresh`.
- **🧪 Local Test Studio (`🧪 Test`):** `quick` / `full` (CI equivalent) / `run` (long-running preview + Stop) in the active workspace or an isolated `git worktree`, live `::step::` streaming, auto-setup wizard, and `local-test-setup` AI skill.
- **🏷️ Release Studio:** Tag & GitHub Release, Release PR, `.gitarc.json` custom script, 1-click **Release Setup Wizard** + repo-aware AI prompt (`release-setup` skill), 4-step live pipeline, **Stop & Delete** rollback, **Re-cut** failed drafts, and Stable/Beta update channels.
- **🔀 Branch & Channel Compare** (UI + MCP `gitarc_compare_branches`), **🧹 Prune & Leftover Report Modal** (with worktree-locked reporting & copyable `git worktree remove`), **Conflict Resolution Studio** (with root + subdirectory `go.mod` `go vet ./...` verification), **Branch Protection Planner**, **Multi-Language Error Radar** (`Go`, `Python`/`pytest`, `Node`/`tap`, `Ansible`), and **📈 Activity Monitor** (bottom-dock live Go RAM/CPU/goroutine/command log stream with zero idle polling).
- **Tauri v2 Native Desktop App** (macOS `.dmg`, Windows `.msi`/`-setup.exe`, Linux `.deb`/`.AppImage`) with signed 1-click updates.
- **MCP Integration (28 Tools + Embedded Skills):** `gitarc -mcp` stdio server with 7 opt-in env-gated remote-writing tools, `prompts/list` skills (`ci-fix`, `release-setup`, `local-test-setup`, `gitarc-workflow`), and global skill installer for Claude / Gemini / Codex.

---

## Near-Term — Homelab, Docker & Distribution

- **Official `Dockerfile` & `docker-compose.yml`:**
  - **Single-user Homelab mode:** run GitArc on a home server (`-addr 0.0.0.0`) behind Tailscale, Cloudflare Tunnel, or a reverse proxy to keep dashboards and repos accessible from any device.
  - **Shared Team Control Tower (`-team`):** read/PR-monitoring tower with `?t=<token>` authentication; locks shared-`HEAD` mutations while keeping isolated worktree conflict resolution and remote PR operations available.
- **Signed Desktop Distribution:**
  - Apple Developer notarization & macOS Gatekeeper clean launch.
  - Windows Authenticode code signing (reducing SmartScreen prompts).
  - Automated Homebrew Cask & Winget publishing polish.

---

## Mid-Term — Multi-Forge Support (`Forge` Interface)

Today GitHub operations live behind `runGH` and `collector_github.go`. Adding self-hosted and alternative platforms does **not** require changing the parabolic SVG canvas, queue engine, Conflict Studio, or local Git workflows.

- **Internal `Forge` Go Interface (Zero External Dependencies):**
  - Abstract PR/MR listing, CI status checks, branch protection/rulesets, merge actions, release metadata, and check re-runs using Go stdlib `net/http` + `encoding/json`.
  - Automatic forge detection from the `origin` remote URL (plus optional per-project override for self-hosted domains).
- **Gitea / Forgejo (First Target):**
  - Clean REST API matching GitArc's data model well—especially valuable for homelab and self-hosted teams.
  - Pull Requests, commit statuses / Forgejo Actions, branch protection, and releases.
- **GitLab (Cloud & Self-Hosted):**
  - Merge Requests, Pipeline/Job status & log excerpts, Protected Branches, and Releases.

---

## Long-Term (v2) — Distributed `GitArc Hub` + Local Clients

For teams and power users juggling many repositories and high PR volume, running a separate local poller on every laptop creates redundant GitHub API traffic and stops the merge queue whenever a laptop sleeps.

- **24/7 Central `GitArc Hub` (Docker / Homelab / Server):**
  - Holds a **single shared Forge/GitHub API cache** for all registered repositories, eliminating redundant per-client polling and rate-limit spikes.
  - Runs the **official Merge Queue** continuously on the server (even while developer laptops are closed).
  - Exposes an authenticated API for connected clients.
- **Local `GitArc Client` (Desktop / CLI):**
  - Keeps full local Git ergonomics: uncommitted working tree drafts, local commits, Conflict Studio worktrees, and Local Test Studio runs.
  - Reads PR/CI/queue state from the Hub and submits publish/queue jobs directly to it.
- **Authentication Models (Under Evaluation):**
  - **Bot / GitHub App token:** simplest for shared team queues with a single auditable queue identity.
  - **Per-user OAuth delegated sessions:** attributes PR creation and approvals directly to each developer.

---

## Workflow & UX Backlog

- **Session Sliding TTL & Auto-Refresh (`main.go`, `web/modules/api.js`):** extend valid `gitarc_session` lifetimes on active requests and retry once via `/` on `401` in local non-team loopback mode (preserving `-team` `?t=<token>` auth).
- **1-Click End-to-End Release Pipeline:** combine `Release PR (CHANGELOG)` → green CI → merge → `Tag & GitHub Release` into a single supervised flow without requiring a separate post-release `chore/changelog-*` archive PR.
- **Conflict Studio Bulk Smart Suggestions:** *"✨ Apply Smart Suggestions to All Files"* (`CHANGELOG` → `union`, `modify/delete` → explicit label, source code → `ours`).
- **Queue Row Inline `🔍 Diff` + Native Desktop Notifications:** inspect a queued PR's diff directly from the queue modal; emit native macOS/Windows/Linux notifications via Tauri when a queue stops, CI finishes, or a release draft is ready.
- **Release & Local Test Contract v1 (`docs/RELEASE_CONTRACT.md`):** add `command[]` (no shell parsing), configurable `timeoutSeconds`, `isolate: true` option, `secret`/`choice` parameter types, and structured `::warning::` / `::url::` / `::artifact::` stream markers.
- **Multi-Project Selector Summary Strip:** show compact open PR / red CI / conflict counts directly inside the top-bar repository dropdown.
- **Additional Regression Coverage:** long-lived branch re-PR after prior `MERGED` PR, parallel historical rail curve positioning, and `gh`-absent environments.

---

Want to help shape the roadmap or try an experimental build? Open an [issue or discussion on GitHub](https://github.com/syhgorath/gitarc/issues).
