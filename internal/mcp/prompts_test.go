package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"gitarc/internal/gitengine"
)

func TestMCPPromptsListAndGetI18nFix(t *testing.T) {
	mgr := gitengine.NewManager("sim")
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"prompts/get","params":{"name":"` + i18nFixPromptName + `"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"yok-boyle-bir-sey"}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := ServeStdio(strings.NewReader(input), &out, mgr); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("3 yanıt beklenirdi, %d geldi:\n%s", len(lines), out.String())
	}

	var list struct {
		Result struct {
			Prompts []promptDefinition `json:"prompts"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &list); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, p := range list.Result.Prompts {
		names[p.Name] = true
	}
	for _, want := range []string{"gitarc-workflow", "ci-fix", "local-test-setup", "release-setup", i18nFixPromptName} {
		if !names[want] {
			t.Errorf("prompts/list içinde %q yok: %v", want, names)
		}
	}

	var got struct {
		Result struct {
			Messages []struct {
				Role    string `json:"role"`
				Content struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Result.Messages) != 1 || got.Result.Messages[0].Role != "user" {
		t.Fatalf("tek 'user' mesajı beklenirdi: %s", lines[1])
	}
	txt := got.Result.Messages[0].Content.Text
	for _, must := range []string{"AGENTS.md", "i18n.js", "AppVersion", "CHANGELOG.md", "push/merge yapma"} {
		if !strings.Contains(txt, must) {
			t.Errorf("prompt metni %q içermiyor", must)
		}
	}

	if !strings.Contains(lines[2], `"error"`) {
		t.Errorf("bilinmeyen prompt hata dönmeli: %s", lines[2])
	}
}
