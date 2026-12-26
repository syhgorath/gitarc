package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gitarc/internal/gitengine"
	"gitarc/internal/model"
)

func TestMCPServeStdioTools(t *testing.T) {
	mgr := gitengine.NewManager("sim")

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gitarc_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"gitarc_check_conflicts","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"gitarc_ci_failure_digest","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"gitarc_sync_main","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"gitarc_resolve_conflict","arguments":{"branchId":"br-open-421","strategy":"ours"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"gitarc_cleanup_candidates","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"gitarc_scan_secrets","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"gitarc_audit_log","arguments":{"limit":10}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := ServeStdio(strings.NewReader(input), &out, mgr); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 10 {
		t.Fatalf("expected 10 JSON-RPC responses (notification skipped), got %d:\n%s", len(lines), out.String())
	}

	// Verify initialize
	var r1 struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &r1); err != nil {
		t.Fatal(err)
	}
	if r1.Result.ServerInfo.Name != "gitarc" || r1.Result.ProtocolVersion == "" {
		t.Fatalf("unexpected initialize response: %s", lines[0])
	}

	// Verify tools/list
	var r2 struct {
		Result struct {
			Tools []toolDefinition `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &r2); err != nil {
		t.Fatal(err)
	}
	if len(r2.Result.Tools) != 28 {
		t.Fatalf("expected 28 MCP tools, got %d", len(r2.Result.Tools))
	}

	// Verify gitarc_status includes activeContext, openPRs, and openArcsHealth for AI assistance
	if !strings.Contains(lines[2], "activeContext") || !strings.Contains(lines[2], "openPRs") || !strings.Contains(lines[2], "openArcsHealth") {
		t.Fatalf("expected gitarc_status to contain activeContext, openPRs and openArcsHealth, got: %s", lines[2])
	}

	// Verify gitarc_check_conflicts mentions CHANGELOG.md and conflictHunks
	if !strings.Contains(lines[3], "CHANGELOG.md") || !strings.Contains(lines[3], "conflictHunks") {
		t.Fatalf("expected gitarc_check_conflicts output to mention CHANGELOG.md and conflictHunks, got: %s", lines[3])
	}

	// Verify gitarc_ci_failure_digest contains concise TestShellGoldCompare without noisy group headers
	if !strings.Contains(lines[4], "TestShellGoldCompare") || strings.Contains(lines[4], "##[group]") {
		t.Fatalf("expected clean CI failure digest, got: %s", lines[4])
	}

	// gitarc_resolve_conflict varsayılan KAPALI: izin yokken reddedilir ve nedenini söyler.
	if !strings.Contains(lines[6], `"isError":true`) || !strings.Contains(lines[6], envAllowResolve) {
		t.Fatalf("expected gitarc_resolve_conflict to be refused without %s, got: %s", envAllowResolve, lines[6])
	}

	// Verify gitarc_cleanup_candidates
	if !strings.Contains(lines[7], "candidates") || strings.Contains(lines[7], `"isError":true`) {
		t.Fatalf("expected clean candidates payload, got: %s", lines[7])
	}

	// Verify gitarc_scan_secrets
	if !strings.Contains(lines[8], "clean") || strings.Contains(lines[8], `"isError":true`) {
		t.Fatalf("expected scan secrets output, got: %s", lines[8])
	}

	// Verify gitarc_audit_log
	if !strings.Contains(lines[9], "logs") || strings.Contains(lines[9], `"isError":true`) {
		t.Fatalf("expected audit log output, got: %s", lines[9])
	}
}

func TestMCPServeStdioLiveModeAndSimulationToggle(t *testing.T) {
	// 1. Live mode: Pass a real git repo path
	liveMgr := gitengine.NewManager("../..")
	snap, err := liveMgr.Snapshot()
	if err != nil {
		t.Fatalf("live manager snapshot failed: %v", err)
	}
	if snap.Repo.Mode != "live" {
		t.Fatalf("expected mode=live for real git repo, got %q", snap.Repo.Mode)
	}

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"gitarc_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"gitarc_check_conflicts","arguments":{}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := ServeStdio(strings.NewReader(input), &out, liveMgr); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(lines))
	}

	if !strings.Contains(lines[0], `\"mode\": \"live\"`) {
		t.Fatalf("expected mode: live in status output, got: %s", lines[0])
	}
	if !strings.Contains(lines[0], `\"openPRCount\"`) {
		t.Fatalf("expected openPRCount in status output, got: %s", lines[0])
	}
	if !strings.Contains(lines[1], `\"mode\": \"live\"`) {
		t.Fatalf("expected mode: live in conflicts output, got: %s", lines[1])
	}

	// 2. Explicit simulation mode via GITARC_MODE=simulation
	t.Setenv("GITARC_MODE", "simulation")
	simMgr := gitengine.NewManager("")
	simSnap, err := simMgr.Snapshot()
	if err != nil {
		t.Fatalf("sim snapshot failed: %v", err)
	}
	if simSnap.Repo.Mode != "simulation" {
		t.Fatalf("expected mode=simulation when GITARC_MODE=simulation, got %q", simSnap.Repo.Mode)
	}
}

func TestMCPProposeCommit(t *testing.T) {
	t.Setenv("GITARC_MODE", "simulation")
	mgr := gitengine.NewManager("")

	// 1. Temiz bir dal ve dosya ile öneri oluşturma
	reqProposal := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gitarc_propose_commit","arguments":{"branch_name":"feat/safe-ai-flow","message":"feat: ai flow test","files":["CHANGELOG.md"]}}}` + "\n"
	var out bytes.Buffer
	if err := ServeStdio(strings.NewReader(reqProposal), &out, mgr); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}
	respStr := out.String()
	if !strings.Contains(respStr, "proposed") || !strings.Contains(respStr, "feat/safe-ai-flow") {
		t.Fatalf("expected proposed status in response, got: %s", respStr)
	}

	snap, err := mgr.Snapshot()
	if err != nil {
		t.Fatalf("snapshot failed: %v", err)
	}
	if snap.PendingProposal == nil {
		t.Fatalf("expected pendingProposal in snapshot, got nil")
	}
	if snap.PendingProposal.BranchName != "feat/safe-ai-flow" {
		t.Errorf("expected branchName feat/safe-ai-flow, got %s", snap.PendingProposal.BranchName)
	}

	// 2. Gizli dosya içeren öneri reddedilmeli
	reqSecret := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"gitarc_propose_commit","arguments":{"branch_name":"feat/secret-leak","message":"feat: leak","files":[".mcp.json"]}}}` + "\n"
	out.Reset()
	if err := ServeStdio(strings.NewReader(reqSecret), &out, mgr); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}
	if !strings.Contains(out.String(), "GÜVENLİK ENGELİ") {
		t.Fatalf("expected GÜVENLİK ENGELİ for secret file .mcp.json, got: %s", out.String())
	}

	// 3. Dismiss öneriyi temizlemeli
	dismissSnap, errDismiss := mgr.DismissProposal()
	if errDismiss != nil {
		t.Fatalf("dismiss failed: %v", errDismiss)
	}
	if dismissSnap.PendingProposal != nil {
		t.Fatalf("expected pendingProposal to be nil after dismiss")
	}

	// 4. files boş olduğunda HATA dönmeli (Kural 1)
	reqEmptyFiles := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gitarc_propose_commit","arguments":{"branch_name":"feat/empty-files","message":"feat: empty","files":[]}}}` + "\n"
	out.Reset()
	if err := ServeStdio(strings.NewReader(reqEmptyFiles), &out, mgr); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}
	if !strings.Contains(out.String(), "files parametresi zorunludur") {
		t.Fatalf("expected error for empty files, got: %s", out.String())
	}

	// 5. Co-Authored-By içeren çok satırlı mesaj tam olarak korunmalı (Kural 4)
	reqCoAuthor := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"gitarc_propose_commit","arguments":{"branch_name":"feat/co-author-check","message":"feat: add co-author\n\nCo-Authored-By: Claude <noreply@anthropic.com>","files":["CHANGELOG.md"]}}}` + "\n"
	out.Reset()
	if err := ServeStdio(strings.NewReader(reqCoAuthor), &out, mgr); err != nil {
		t.Fatalf("ServeStdio error: %v", err)
	}
	if !strings.Contains(out.String(), "Co-Authored-By: Claude") {
		t.Fatalf("expected message to preserve Co-Authored-By line, got: %s", out.String())
	}

	// 6. Dosya sayısı eşleşmesi doğrulanmalı (Kural 3)
	snapCoAuth, _ := mgr.Snapshot()
	if snapCoAuth.PendingProposal == nil || !snapCoAuth.PendingProposal.CountCheckMatch {
		t.Fatalf("expected countCheckMatch to be true, got: %+v", snapCoAuth.PendingProposal)
	}
	if !strings.Contains(snapCoAuth.PendingProposal.ShieldResult, "Güvenlik Kalkanı") {
		t.Errorf("expected shieldResult to contain Güvenlik Kalkanı, got: %s", snapCoAuth.PendingProposal.ShieldResult)
	}
}


func TestToolsRefuseToServeDemoDataWhenThereIsNoRepo(t *testing.T) {
	empty := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(empty); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	mgr := gitengine.NewManager(empty)
	res := callTool(toolCallParams{Name: "gitarc_status"}, mgr)
	if !res.IsError || len(res.Content) == 0 || !strings.Contains(res.Content[0].Text, "Git deposu yok") {
		t.Fatalf("without a repo the tools must say so instead of returning fake data: %+v", res)
	}
}

func TestBuildCIDigestIncludesFailingMainCI(t *testing.T) {
	snap := model.CockpitSnapshot{
		Repo: model.RepoMeta{
			Name:          "GitArc",
			Mode:          "live",
			DefaultBranch: "main",
			MainCI: &model.MainCIStatus{
				State:    "FAILURE",
				Branch:   "main",
				SHA:      "abcdef1",
				Workflow: "Go Vet & Test",
				URL:      "https://github.com/acme/gitarc/actions/runs/98765",
				Checks: []model.CICheckStep{
					{Name: "Go Vet & Test", Status: "COMPLETED", Conclusion: "FAILURE"},
				},
				Extracts: []model.CIFailExtract{
					{Kind: "test_fail", Symbol: "TestMainBroken", Message: "boom"},
				},
				RawLog: "--- FAIL: TestMainBroken (0.05s)",
			},
		},
	}

	payload := buildCIDigestPayload(snap)
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	txt := string(raw)
	if !strings.Contains(txt, `"isMain":true`) || !strings.Contains(txt, "TestMainBroken") || !strings.Contains(txt, `"mainCIState":"FAILURE"`) {
		t.Fatalf("expected main CI failure in digest payload, got: %s", txt)
	}

	// Passing main CI must NOT appear in failures list.
	snap.Repo.MainCI.State = "SUCCESS"
	okPayload := buildCIDigestPayload(snap)
	okRaw, _ := json.Marshal(okPayload)
	if strings.Contains(string(okRaw), `"isMain":true`) {
		t.Fatalf("passing main CI must not be reported as a failure: %s", string(okRaw))
	}
}

func TestMCPScanSecretsParityUnreadableDirLargeAndTokens(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=tester@example.com",
			"GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=tester@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "init")

	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(`{"secretPatterns":["local_secret.dat"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "local_secret.dat"), []byte("ok\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "id_ed25519"), []byte("dummy\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "ec.pem"), []byte("-----"+"BEGIN "+"EC PRIVATE "+"KEY-----\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "large_tok.txt"), []byte(strings.Repeat("x", 600*1024)+"\n"+"AK"+"IA"+"IOSFODNN7EXAMPLE"+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "ghp.txt"), []byte("gh"+"p_"+strings.Repeat("k", 28)+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "sk.txt"), []byte("sk"+"-proj-"+strings.Repeat("m", 24)+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "clean.txt"), []byte("totally safe text\n"), 0o644)

	mgr := gitengine.NewManager(dir)

	// Clean single file must pass.
	cleanRes := callTool(toolCallParams{
		Name:      "gitarc_scan_secrets",
		Arguments: map[string]any{"paths": []any{"clean.txt"}},
	}, mgr)
	if cleanRes.IsError || !strings.Contains(cleanRes.Content[0].Text, `"clean": true`) {
		t.Fatalf("clean.txt must be clean, got: %+v", cleanRes)
	}

	// Secret rules, tokens, past-512KB, missing file, and directory must all report clean:false.
	for _, p := range []string{"local_secret.dat", "id_ed25519", "ec.pem", "large_tok.txt", "ghp.txt", "sk.txt", "missing.txt", "subdir"} {
		res := callTool(toolCallParams{
			Name:      "gitarc_scan_secrets",
			Arguments: map[string]any{"paths": []any{p}},
		}, mgr)
		if res.IsError {
			t.Fatalf("unexpected tool error for %q: %+v", p, res)
		}
		if !strings.Contains(res.Content[0].Text, `"clean": false`) {
			t.Errorf("expected clean:false for %q, got: %s", p, res.Content[0].Text)
		}
	}
}

func TestCapabilitiesWriteGatesAcceptsTrue(t *testing.T) {
	t.Setenv("GITARC_MCP_ALLOW_QUEUE", "true")
	t.Setenv("GITARC_MCP_ALLOW_RELEASE", "TRUE")
	mgr := gitengine.NewManager("sim")
	snap, err := mgr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	payload := buildCapabilitiesPayload(snap)
	gates, ok := payload["writeGates"].(map[string]bool)
	if !ok {
		t.Fatalf("expected writeGates map, got %T", payload["writeGates"])
	}
	if !gates["queueStep"] || !gates["releaseApply"] {
		t.Fatalf("expected true/TRUE env gates to report enabled, got %+v", gates)
	}
}

func TestMCPCompareBranchesTool(t *testing.T) {
	// 1. Live temp repo: main vs beta (commit + file diff) and validation errors.
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=tester@example.com",
			"GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=tester@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "base.txt")
	run("commit", "-m", "init main")
	run("checkout", "-b", "beta")
	if err := os.WriteFile(filepath.Join(dir, "beta.txt"), []byte("world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "beta.txt")
	run("commit", "-m", "feat: add beta file")
	run("checkout", "main")

	liveMgr := gitengine.NewManager(dir)
	res := callTool(toolCallParams{
		Name:      "gitarc_compare_branches",
		Arguments: map[string]any{"base": "main", "head": "beta"},
	}, liveMgr)
	if res.IsError {
		t.Fatalf("unexpected error: %+v", res)
	}
	var payload struct {
		Mode    string              `json:"mode"`
		Compare model.BranchCompare `json:"compare"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, res.Content[0].Text)
	}
	if payload.Mode != "live" || payload.Compare.Ahead != 1 || len(payload.Compare.AheadCommits) != 1 || len(payload.Compare.Files) != 1 {
		t.Fatalf("unexpected compare payload: %+v", payload)
	}
	if payload.Compare.Identical {
		t.Fatalf("expected identical=false, got true")
	}

	// Missing arg and nonexistent branch must return tool error.
	if bad := callTool(toolCallParams{Name: "gitarc_compare_branches", Arguments: map[string]any{"base": "main"}}, liveMgr); !bad.IsError {
		t.Fatalf("expected error when head is missing, got %+v", bad)
	}
	if missing := callTool(toolCallParams{Name: "gitarc_compare_branches", Arguments: map[string]any{"base": "main", "head": "no-such-branch"}}, liveMgr); !missing.IsError {
		t.Fatalf("expected error for nonexistent branch, got %+v", missing)
	}
	if same := callTool(toolCallParams{Name: "gitarc_compare_branches", Arguments: map[string]any{"base": "main", "head": "main"}}, liveMgr); same.IsError || !strings.Contains(same.Content[0].Text, `"identical": true`) {
		t.Fatalf("expected identical:true when comparing live main with itself, got %+v", same)
	}

	// 2. Simulation mode parity.
	simMgr := gitengine.NewManager("sim")
	snap, err := simMgr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	other := ""
	for _, b := range snap.Branches {
		if b.State == "open" && b.Name != snap.Repo.DefaultBranch && b.ID != "local-wip-working-tree" && b.ID != "local-spine-unpushed" {
			other = b.Name
			break
		}
	}
	if other == "" {
		t.Fatal("expected an open branch in simulation mode")
	}
	simRes := callTool(toolCallParams{
		Name:      "gitarc_compare_branches",
		Arguments: map[string]any{"base": snap.Repo.DefaultBranch, "head": other},
	}, simMgr)
	if simRes.IsError {
		t.Fatalf("unexpected sim error for %q vs %q: %+v", snap.Repo.DefaultBranch, other, simRes)
	}
}
