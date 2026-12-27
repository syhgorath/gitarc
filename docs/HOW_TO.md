# GitArc How-To Guide (Visual Workflows)

**[English](HOW_TO.md)** · **[Türkçe](HOW_TO.tr.md)** · **[Roadmap](../ROADMAP.md)** · **[Back to README](../README.md)**

Practical, step-by-step recipes for the most common daily Git & GitHub workflows in GitArc. You can also open the built-in interactive spotlight guide anytime by clicking **`?`** in the top bar.

---

## 1. Open Your Repository & Read the Canvas

![GitArc cockpit overview](screenshots/kokpit.svg)

1. Click **`➕ Project`** in the top bar and pick any local Git folder (or try `./gitarc -repo sim` for a safe demo).
2. Read the three parabolic layers at a glance:
   - **Center Spine (`main`)**: Default branch commits, merge nodes, and post-merge `main CI` health.
   - **Upper Rail (`Remote · PR`)**: Open GitHub Pull Requests, CI status, and merged green parabolas.
   - **Lower Rail (`Local`)**: Unpushed local branches, uncommitted **Working Tree** drafts, and dashed **`⬆ PR #N`** routes showing local fixes heading into an open PR.

---

## 2. Starting New Work: `+ New Branch` vs `✏️ Working Tree`

Choosing the right entry point saves clicks—and **both are 100% safe** (neither drops uncommitted files):

| Your situation | Use this button | What happens |
| :--- | :--- | :--- |
| **Before** editing files (clean start) | Top bar **`+ New Branch`** | Creates a fresh branch (`Local Only` or `Push & Open PR`) from the selected `main` commit. |
| **Already edited files** on `main` | Lower card **`✏️ Working Tree → 🚀 Commit & PR`** | Safely branches from your current work, commits with an auto-suggested message, and opens a PR in one step. |

> **What if I click `+ New Branch` while I have uncommitted files?**
> Nothing is lost. GitArc runs `git branch <name>` without touching your working directory. Your dirty files stay on `main` until you click **`🎯 Switch to Branch`** on the new branch card.

---

## 3. Fix a Failing CI Check in 3 Clicks (AI Bridge)

![Error Radar](screenshots/hata-radari.png)

When a PR's CI check turns red (even after a 20+ minute test run):

1. Open the **Error Radar** tab in the Bottom Dock.
2. On the failing CI card, click **`🤖 Copy AI Prompt`**.
   - GitArc copies the branch name, PR `#N`, failing workflow/step, run URL, and log excerpt with instructions to fix the existing branch (without opening a new PR).
3. Paste the prompt into your AI coding assistant (Antigravity, Cursor, Claude, etc.).
4. Once the fix is written locally, look at the lower companion card with the dashed **`⬆ PR #N`** route and click **`⬆ Push (Updates PR)`**.
   - GitArc automatically stages, commits with a suggested message, and pushes to the existing PR—re-triggering CI.

---

## 4. Resolve Merge Conflicts Without Touching Your Working Tree

![Conflict Resolution Studio](screenshots/cakisma-studyosu.svg)

1. Click **`⚡ Conflict Studio`** on the Radar conflict card or the branch's capsule.
2. Pick a strategy **per file** (`Keep Both`, `Use Main`, `Use Branch`, or edit manually in the right pane).
3. Click **Apply & Push**.
   - GitArc resolves the merge inside an **isolated temporary `git worktree`** (never touching your active working tree), runs `go vet ./...` if `go.mod` exists, and pushes cleanly without `--force`.

---

## 5. Publish Local Branches & Merge Multiple PRs (`🚦 Queue`)

![Publish, Merge Queue, and Fast Merge modal](screenshots/kuyruk.svg)

1. Click **`🚦 Queue`** in the top bar (the badge shows total unpushed local branches + open PRs).
2. **Tab ① (`Publish · Local → PR`)**: Pick one of three modes: **⚡ Serial Publish & Merge** (default, 1 PR/CI at a time), **📤 PR Only**, or **🚀 Open All → Queue**.
3. **Tab ② (`Merge Queue · PR → main`)**: Select and reorder open PRs and adjust **per-project dynamic limits** (`Fetch PRs` / `Plan batch`). GitArc simulates merging them **in order in memory** (`git merge-tree --write-tree`) without modifying any branch, showing exactly which PRs merge cleanly and where a cross-PR conflict would stop the queue. Confirm step-by-step or start a supervised queue run (handles `CANCELLED` runner cancellations with up to 1 auto-retry; stops on the first real conflict, CI failure, or external branch change).
4. **Tab ③ (`⚡ Fast Merge`)**: For already-green PRs, checks only required GitHub checks (ignores non-required red/`CANCELLED` checks as info), fails closed if rules are unreadable or 0 required checks exist, and merges with a `sha` lock without updating branches or waiting for CI.

---

## 6. Release Studio, Re-run Failed CI & Direct `main` Push

![Release Studio modal](screenshots/release.svg)

- **Release Studio (`🏷️ Release`)**: Create a Tag & GitHub Release, open a Release PR, or run your repo's `.gitarc.json` signing script. Enforces a `main` CI gate, auto-opens a `chore/changelog-<ver>` archive PR after publishing, tracks a **4-step live pipeline**, supports **Stop & Delete** (drafts only) / **Re-cut** on failed drafts, and includes a **1-click Release Setup Wizard** + AI prompt (`release-setup` skill).
- **Re-run Failed Jobs (`↻ Re-run Failed`)**: Available directly on Radar, `main CI`, PR CI, and Release CI failure cards (`gh run rerun <id> --failed`), right next to **`🤖 Copy AI Prompt`**.
- **Direct `main` Push (`⬆ Push main`)**: When local `main` is ahead of `origin/main`, both the top-right shortcut and the lower **`main (local)`** parabolic card let you inspect every unpushed commit's diff and push safely.

---

## 7. Multi-Repo Dashboard, Local Test Studio, Compare & Prune

![Multi-Repo Overview Dashboard](screenshots/dashboard.svg)

- **Dashboard (`📊 Dashboard`)**: Separate from the SVG canvas—view health, open/failing PRs, active queues, dirty files, and 7-day commits across all registered repositories without triggering API bombardment. Click `🔄 Refresh` on any card to update that repo alone.
- **Local Test Studio (`🧪 Test`)**: Run `quick`, `full` (CI equivalent), or `run` (live preview + Stop) on your active workspace or an isolated `git worktree` with live `::step::` streaming and a built-in setup wizard (`scripts/local-test.sh`).
- **Compare Branches (`🔀 Compare`)**: Read-only comparison of unique commits and true content diffs (`+/-`) between any two branches or environment rails.
- **Prune Report (`🧹 Prune`)**: Review prunable branches, worktree-locked leftovers (with copyable `git worktree remove` commands), and dirty protected branches before cleaning up.

![Local Test Studio](screenshots/local-test.svg)

![Branch and Channel Compare](screenshots/compare.svg)

![Prune and Leftover Report](screenshots/prune.svg)

---

## 8. Branch Protection, Forgotten Stashes & MCP

![Branch Protection modal](screenshots/koruma.svg)

- **Branch Protection (`🛡️ Protection`)**: Inspects your live GitHub ruleset/protection, compares it against **Basic**, **CI Required**, or **Strict** profiles, and shows the exact diff before applying.
- **Forgotten Stashes (Radar → `Stash`)**: Lists local `stash@{N}` entries. Click **`🔍 View Diff`** to inspect the full patch in the Diff Viewer before confirming **`🗑️ Drop`**.
- **AI / MCP (`🔌 MCP`)**: Copy ready-to-use MCP config for Antigravity, Claude Desktop, or Cursor. Read-only tools work immediately; mutating tools remain locked off by default unless explicitly enabled.

![MCP modal](screenshots/mcp.svg)
