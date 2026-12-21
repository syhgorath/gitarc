package gitengine

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// docs/examples/release/* örnekleri RELEASE_CONTRACT.md (v0) ile gerçekten çalışmalı:
// gerçek .gitarc.json okunur, gerçek ApplyRelease betiği koşturur, çıktı gerçek ayrıştırıcıdan geçer.
// npm/python/twine yerine PATH'e sahte komutlar konur (ağ yok); çağrılar bir günlüğe yazılır.
func TestReleaseExamplesRunThroughRealApplyRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("örnek betikler sh gerektirir")
	}
	cases := []struct {
		name       string
		dir        string
		extraFiles map[string]string
		dryNever   []string // DRY_RUN=true iken günlükte ASLA geçmemesi gerekenler
		realMust   []string // gerçek koşuda günlükte geçmesi gerekenler
		dryMust    []string
	}{
		{
			name:       "npm",
			dir:        "npm",
			extraFiles: map[string]string{"package.json": "{\"name\":\"x\",\"version\":\"0.0.1\"}\n"},
			dryNever:   []string{"npm publish --tag"},
			dryMust:    []string{"npm version 1.2.3", "npm test", "npm publish --dry-run"},
			realMust:   []string{"npm publish --tag latest"},
		},
		{
			name:       "python",
			dir:        "python",
			extraFiles: map[string]string{"pyproject.toml": "[project]\nname = \"x\"\nversion = \"0.0.1\"\n"},
			dryNever:   []string{"twine upload"},
			dryMust:    []string{"python3 -m build", "twine check"},
			realMust:   []string{"twine upload --repository testpypi"},
		},
	}
	for _, tc := range cases {
		for _, dry := range []bool{true, false} {
			name := tc.name + "/real"
			if dry {
				name = tc.name + "/dry"
			}
			t.Run(name, func(t *testing.T) {
				isoHome(t)
				bin := t.TempDir()
				callLog := filepath.Join(t.TempDir(), "calls.log")
				for _, tool := range []string{"npm", "python3", "twine"} {
					shim := "#!/bin/sh\necho \"" + tool + " $*\" >> \"" + callLog + "\"\n"
					if err := os.WriteFile(filepath.Join(bin, tool), []byte(shim), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

				dir, run := newTempRepo(t)
				src := filepath.Join("..", "..", "docs", "examples", "release", tc.dir)
				for _, rel := range []string{".gitarc.json", "scripts/release.sh"} {
					data, err := os.ReadFile(filepath.Join(src, rel))
					if err != nil {
						t.Fatal(err)
					}
					dst := filepath.Join(dir, rel)
					if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(dst, data, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				for rel, body := range tc.extraFiles {
					if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				run("add", "-A")
				run("commit", "-m", "chore: release örneği")

				// Örnek yapılandırma gerçek okuyucudan geçmeli (geçersiz anahtarlar sessizce atılır).
				cfg := loadReleaseConfig(dir)
				if cfg.Mode != "run_script" || cfg.Script != "./scripts/release.sh" || len(cfg.Params) != 2 {
					t.Fatalf("örnek .gitarc.json beklenen gibi okunmadı: %+v", cfg)
				}

				mgr := NewManager(dir)
				plan, err := mgr.ReleasePlan("v1.2.3", "run_script")
				if err != nil || !plan.Ready {
					t.Fatalf("plan hazır değil: %+v %v", plan, err)
				}
				params := map[string]string{"DRY_RUN": "false"}
				if dry {
					params["DRY_RUN"] = "true"
				}
				res, err := mgr.ApplyRelease("v1.2.3", "run_script", "notlar", plan.Fingerprint, params)
				if err != nil {
					t.Fatalf("ApplyRelease: %v", err)
				}
				if res.DryRun != dry {
					t.Fatalf("DryRun=%v bekleniyordu %v", res.DryRun, dry)
				}
				if len(res.ParsedSteps) < 3 {
					t.Fatalf("::step:: satırları ayrıştırılmadı: %+v", res.ParsedSteps)
				}
				raw, _ := os.ReadFile(callLog)
				calls := string(raw)
				must, never := tc.realMust, []string(nil)
				if dry {
					must, never = tc.dryMust, tc.dryNever
				}
				for _, s := range must {
					if !strings.Contains(calls, s) {
						t.Fatalf("%q çağrılmadı; çağrılar:\n%s", s, calls)
					}
				}
				for _, s := range never {
					if strings.Contains(calls, s) {
						t.Fatalf("deneme modunda %q çağrıldı; çağrılar:\n%s", s, calls)
					}
				}
				tags, _, _ := runCmd(t.Context(), dir, "git", "tag", "--list", "v1.2.3")
				hasTag := strings.TrimSpace(tags) == "v1.2.3"
				if dry && hasTag {
					t.Fatal("deneme modunda etiket oluşmamalı")
				}
				if !dry && !hasTag {
					t.Fatal("gerçek koşuda betik etiketi oluşturmalı")
				}
			})
		}
	}
}
