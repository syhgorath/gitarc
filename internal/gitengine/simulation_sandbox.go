package gitengine

import (
	"gitarc/internal/model"
)

func buildSandboxSimulation() simWorkspace {
	nodes := []model.CommitNode{
		{SHA: "19a4c01", ShortSHA: "19a4c01", Subject: "chore(release): prepare v4.0.14 signed archive", Author: "ziya", RelativeTime: "6 gün önce", SpineIndex: 0, Tag: "v4.0.14"},
		{SHA: "2f81d12", ShortSHA: "2f81d12", Subject: "refactor(runner): unify sudo askpass gate", Author: "ziya", RelativeTime: "5 gün önce", SpineIndex: 1},
		{SHA: "3c19e44", ShortSHA: "3c19e44", Subject: "Merge PR #412 feat/vault-idle-lock", Author: "ziya", RelativeTime: "4 gün önce", SpineIndex: 2, IsMerge: true},
		{SHA: "4b70a89", ShortSHA: "4b70a89", Subject: "docs(standard): document catalog items contract", Author: "ziya", RelativeTime: "3 gün önce", SpineIndex: 3, Tag: "v4.0.15"},
		{SHA: "5e02b11", ShortSHA: "5e02b11", Subject: "Merge PR #415 fix/usb-exfat-update", Author: "ziya", RelativeTime: "2 gün önce", SpineIndex: 4, IsMerge: true},
		{SHA: "6d44f08", ShortSHA: "6d44f08", Subject: "feat(components): verify index_signers timestamp", Author: "ziya", RelativeTime: "1 gün önce", SpineIndex: 5},
		{SHA: "7a91c33", ShortSHA: "7a91c33", Subject: "Merge PR #418 feat/utility-items-catalog", Author: "ziya", RelativeTime: "18 saat önce", SpineIndex: 6, IsMerge: true, Tag: "v4.0.16"},
		{SHA: "8e35d02", ShortSHA: "8e35d02", Subject: "chore(lock): bump utility 0.2.0 sha256", Author: "ziya", RelativeTime: "6 saat önce", SpineIndex: 7},
		{SHA: "9f10b77", ShortSHA: "9f10b77", Subject: "test(csp): enforce style-src-attr none", Author: "ziya", RelativeTime: "2 saat önce", SpineIndex: 8, IsHEAD: true},
	}

	ciFailLog := `2026-11-16T07:12:04.112Z ##[group]Run cd go && go vet ./... && go test ./... -short
2026-11-16T07:12:05.840Z === RUN   TestShellGoldManifestParity
2026-11-16T07:12:05.912Z --- PASS: TestShellGoldManifestParity (0.07s)
2026-11-16T07:12:06.103Z === RUN   TestShellGoldCompare
2026-11-16T07:12:06.489Z     compare_test.go:118: golden output mismatch on key 'hardening_pve_apply': got "true", want "false"
2026-11-16T07:12:06.520Z --- FAIL: TestShellGoldCompare (0.42s)
2026-11-16T07:12:06.521Z === RUN   TestShellGoldPanicBoundary
2026-11-16T07:12:06.529Z panic: runtime error: index out of range [3] with length 3
2026-11-16T07:12:06.530Z goroutine 42 [running]:
2026-11-16T07:12:06.531Z keylab/internal/shellgold.ParseDiffRow(...)
2026-11-16T07:12:06.531Z 	go/internal/shellgold/compare.go:94 +0x1b4
2026-11-16T07:12:06.532Z FAIL	keylab/internal/shellgold	0.614s
2026-11-16T07:12:06.540Z ##[error]Process completed with exit code 1.`

	changelogPreview := `<<<<<< HEAD (main @ 8e35d02)
## [4.0.16] - 2026-11-15
- utility 0.2.0 imzalı kilit özeti güncellendi (components.lock)
- WebKit misafir mod önbellek temizliği eklendi
======
## [Unreleased] - feat/terminal-audit-export
- terminal-audit.log CSV ve JSON dışa aktarma uçları eklendi
- components.lock imzalı doğrulama satırı eklendi
>>>>>> origin/feat/terminal-audit-export

[git merge-tree --write-tree] Otomatik Union Birleştirme Hazır:
✓ main (4.0.16) + feature ([Unreleased]) kronolojik sırada birleştirilir; hiçbir satır kaybolmaz.`

	branches := []model.BranchArc{
		// Merged full parabolic arches
		{
			ID:              "br-merged-412",
			Name:            "feat/vault-idle-lock",
			Hemisphere:      "upper",
			State:           "merged",
			StartSpineIndex: 0,
			EndSpineIndex:   2,
			BaseSHA:         "19a4c01",
			MergeSHA:        "3c19e44",
			HasRemote:       true,
			RemoteRef:       "origin/feat/vault-idle-lock",
			OriginGone:      false,
			PR: &model.PRStatus{
				Number:      412,
				Title:       "feat(vault): idle timeout lock & PBKDF2 hardening",
				Author:      "ziya",
				ReviewState: "MERGED",
				CI:          &model.CIStatus{State: "SUCCESS", Workflow: "ci.yml", Duration: "1m 24s"},
			},
			HasLocal:      false,
			LastCommitMsg: "vault: auto-lock after KEYLAB_VAULT_IDLE_MIN",
			ChangedFiles:  []string{"go/internal/vault/vault.go"},
		},
		{
			ID:              "br-merged-415",
			Name:            "fix/usb-exfat-update",
			Hemisphere:      "upper",
			State:           "merged",
			StartSpineIndex: 3,
			EndSpineIndex:   4,
			BaseSHA:         "4b70a89",
			MergeSHA:        "5e02b11",
			HasRemote:       false,
			RemoteRef:       "origin/fix/usb-exfat-update",
			OriginGone:      true,
			PR: &model.PRStatus{
				Number:      415,
				Title:       "fix(selfupdate): atomic app replacement on exFAT USB drives",
				Author:      "ziya",
				ReviewState: "MERGED",
				CI:          &model.CIStatus{State: "SUCCESS", Workflow: "ci.yml", Duration: "1m 11s"},
			},
			HasLocal:      true,
			LocalSHA:      "5e02b11",
			LastCommitMsg: "selfupdate: avoid cross-device rename on FAT/exFAT",
			ChangedFiles:  []string{"go/internal/selfupdate/update.go"},
		},
		{
			ID:              "br-merged-418",
			Name:            "feat/utility-items-catalog",
			Hemisphere:      "upper",
			State:           "merged",
			StartSpineIndex: 1,
			EndSpineIndex:   6,
			BaseSHA:         "2f81d12",
			MergeSHA:        "7a91c33",
			HasRemote:       false,
			RemoteRef:       "origin/feat/utility-items-catalog",
			OriginGone:      true,
			PR: &model.PRStatus{
				Number:      418,
				Title:       "feat(manifest): item_var & scoped requires cache",
				Author:      "ziya",
				ReviewState: "MERGED",
				CI:          &model.CIStatus{State: "SUCCESS", Workflow: "ci.yml", Duration: "2m 03s"},
			},
			HasLocal:      true,
			LocalSHA:      "7a91c33",
			LastCommitMsg: "manifest: scope prerequisite cache by item:mode",
			ChangedFiles:  []string{"go/internal/manifest/items.go"},
		},

		// Open Upper Hemisphere (Remote / PR / CI)
		{
			ID:              "br-open-421",
			Name:            "feat/terminal-audit-export",
			Hemisphere:      "upper",
			State:           "open",
			StartSpineIndex: 4,
			EndSpineIndex:   7,
			BaseSHA:         "5e02b11",
			HasRemote:       true,
			RemoteRef:       "origin/feat/terminal-audit-export",
			PR: &model.PRStatus{
				Number:      421,
				Title:       "feat(report): export terminal-audit.log with formula guard",
				Author:      "ziya",
				ReviewState: "APPROVED",
				CI:          &model.CIStatus{State: "SUCCESS", Workflow: "ci.yml", Duration: "1m 38s"},
			},
			HasLocal:         true,
			LocalSHA:         "c18e420",
			Author:           "ziya",
			IsHEAD:           false,
			AheadMain:        3,
			BehindMain:       2,
			RemoteAhead:      0,
			RemoteBehind:     0,
			UncommittedCount: 0,
			LastCommitMsg:    "report: mask token columns in terminal audit CSV",
			ChangedFiles:     []string{"CHANGELOG.md", "components.lock", "go/internal/report/audit.go"},
			Conflict: &model.ConflictDetail{
				HasConflict:       true,
				Files:             []string{"CHANGELOG.md", "components.lock"},
				IsChangelogOrLock: true,
				Strategy:          "union-changelog",
				PreviewUnified:    changelogPreview,
			},
		},
		{
			ID:              "br-open-422",
			Name:            "fix/shellgold-diff-parser",
			Hemisphere:      "upper",
			State:           "open",
			StartSpineIndex: 5,
			EndSpineIndex:   8,
			BaseSHA:         "6d44f08",
			HasRemote:       true,
			RemoteRef:       "origin/fix/shellgold-diff-parser",
			PR: &model.PRStatus{
				Number:      422,
				Title:       "fix(shellgold): parse 3-column golden output diff",
				Author:      "ziya",
				ReviewState: "CHANGES_REQUESTED",
				CI: &model.CIStatus{
					State:      "FAILURE",
					Workflow:   "Go Vet & ShellGold CI",
					RunID:      "118402914",
					Duration:   "0m 49s",
					FailedStep: "Run go test ./internal/shellgold",
					RawLog:     ciFailLog,
				},
			},
			HasLocal:         true,
			LocalSHA:         "d42b991",
			Author:           "ziya",
			IsHEAD:           true,
			AheadMain:        2,
			BehindMain:       1,
			RemoteAhead:      1,
			RemoteBehind:     0,
			UncommittedCount: 2,
			LastCommitMsg:    "shellgold: guard empty column split in compare.go",
			ChangedFiles:     []string{"CHANGELOG.md", "go/internal/shellgold/compare.go", "go/internal/shellgold/compare_test.go"},
		},
		{
			ID:              "br-open-424",
			Name:            "chore/hardening-0.14-lock",
			Hemisphere:      "upper",
			State:           "open",
			StartSpineIndex: 7,
			EndSpineIndex:   9,
			BaseSHA:         "8e35d02",
			HasRemote:       true,
			RemoteRef:       "origin/chore/hardening-0.14-lock",
			PR: &model.PRStatus{
				Number:      424,
				Title:       "chore(lock): upgrade linux-hardening 0.13.0 -> 0.14.0",
				Author:      "dependabot[bot]",
				ReviewState: "REVIEW_REQUIRED",
				CI: &model.CIStatus{
					State:    "RUNNING",
					Workflow: "Verify Component Signatures",
					Duration: "0m 27s",
				},
			},
			HasLocal:         true,
			LocalSHA:         "e99a014",
			Author:           "dependabot[bot]",
			IsHEAD:           false,
			AheadMain:        1,
			BehindMain:       0,
			UncommittedCount: 0,
			LastCommitMsg:    "components.lock: update sha256 for linux-hardening 0.14.0",
			ChangedFiles:     []string{"components.lock", "VERSION"},
		},

		// Open Lower Hemisphere (Local / Unpushed)
		{
			ID:               "br-local-wip",
			Name:             "wip/keychain-probe",
			Hemisphere:       "lower",
			State:            "open",
			StartSpineIndex:  6,
			EndSpineIndex:    8,
			BaseSHA:          "7a91c33",
			HasRemote:        false,
			HasLocal:         true,
			LocalSHA:         "f03c812",
			Author:           "ziya",
			IsHEAD:           false,
			AheadMain:        3,
			BehindMain:       1,
			UncommittedCount: 4,
			LastCommitMsg:    "wip(doctor): probe macOS Keychain ACL before ssh-add",
			ChangedFiles:     []string{"go/internal/doctor/keychain.go", "go/main.go"},
		},
		{
			ID:               "br-local-exp",
			Name:             "exp/parabolic-export",
			Hemisphere:       "lower",
			State:            "open",
			StartSpineIndex:  7,
			EndSpineIndex:    9,
			BaseSHA:          "8e35d02",
			HasRemote:        false,
			HasLocal:         true,
			LocalSHA:         "a17c504",
			Author:           "ziya",
			IsHEAD:           false,
			AheadMain:        2,
			BehindMain:       0,
			UncommittedCount: 1,
			LastCommitMsg:    "exp(report): export SVG fleet dependency arc",
			ChangedFiles:     []string{"go/web/js/reports.js"},
		},
		{
			ID:               "local-wip-working-tree",
			Name:             "wip/working-tree",
			Hemisphere:       "lower",
			State:            "open",
			StartSpineIndex:  8,
			EndSpineIndex:    8,
			BaseSHA:          "9f10b77",
			HasRemote:        false,
			HasLocal:         true,
			LocalSHA:         "9f10b77",
			Author:           "ziya",
			IsHEAD:           false,
			AheadMain:        0,
			BehindMain:       0,
			UncommittedCount: 2,
			LastCommitMsg:    "wip: draft changes on main",
			ChangedFiles:     []string{"README.md", "web/app.js"},
		},
		{
			ID:               "local-wip-fix-shellgold-diff-parser",
			Name:             "fix/shellgold-diff-parser (yerel)",
			ParentBranch:     "fix/shellgold-diff-parser",
			Hemisphere:       "lower",
			State:            "open",
			StartSpineIndex:  5,
			EndSpineIndex:    8,
			BaseSHA:          "6d44f08",
			HasRemote:        false,
			HasLocal:         true,
			LocalSHA:         "d42b991",
			Author:           "ziya",
			IsHEAD:           false,
			AheadMain:        0,
			BehindMain:       0,
			UncommittedCount: 2,
			LastCommitMsg:    "fix(shellgold): handle empty column split in compare.go",
			ChangedFiles:     []string{"go/internal/shellgold/compare.go"},
		},
	}

	return simWorkspace{
		repo: model.RepoMeta{
			ID:                "sim-sandbox",
			Name:              "GitArc Sandbox (Temel Demo)",
			Path:              "(Bellek İçi Sanal Depo)",
			DefaultBranch:     "main",
			RemoteName:        "origin",
			Ahead:             2,
			Behind:            1,
			DirtyCount:        2,
			Mode:              "simulation",
			VersionTag:        "v4.0.16",
			CurrentUser:       "ziya",
			BranchProtected:   false,
			ProtectionSummary: "Korumasız (Doğrudan push/force-push açık)",
			AppVersion:        AppVersion,
			SourceBuild:       IsSourceBuild(),
			BuildRev:          BuildRevision(),
		},
		nodes:    nodes,
		branches: branches,
	}
}
