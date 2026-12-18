package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitarc/internal/gitengine"
)

func TestValidateSafeGoTestArgsRejectsDangerousFlags(t *testing.T) {
	bad := []string{
		"go test -exec /bin/sh ./...",
		"go test -exec=/bin/sh ./...",
		"go test -toolexec /bin/sh ./...",
		"go test -o /tmp/x ./...",
		"go test -c ./...",
		"sh -c id",
		"go test ../../outside",
	}
	for _, cmd := range bad {
		if _, err := validateSafeGoTestArgs(cmd); err == nil {
			t.Errorf("expected dangerous command %q to be rejected", cmd)
		}
	}
	good := []string{
		"go test ./...",
		"go test -v -run TestFoo ./internal/gitengine",
		"go test -count=1 -race ./...",
	}
	for _, cmd := range good {
		if _, err := validateSafeGoTestArgs(cmd); err != nil {
			t.Errorf("expected safe command %q to pass, got %v", cmd, err)
		}
	}
}

func TestHandleRunLocalTestBlockedInTeamMode(t *testing.T) {
	mgr := gitengine.NewManager("")
	mgr.SetTeamMode(true)
	app := newApp("127.0.0.1:7432", mgr)
	tok := app.newSession()

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7432/api/test/run", bytes.NewBufferString(`{"cmd":"go test ./..."}`))
	req.Host = "127.0.0.1:7432"
	req.Header.Set("X-Requested-With", "gitarc")
	req.Header.Set("Origin", "http://127.0.0.1:7432")
	req.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
	w := httptest.NewRecorder()

	app.routes().ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 in team mode, got %d (%s)", w.Code, w.Body.String())
	}
}

func TestHandleDismissProposalRequiresPOST(t *testing.T) {
	mgr := gitengine.NewManager("")
	app := newApp("127.0.0.1:7432", mgr)
	tok := app.newSession()

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7432/api/proposal/dismiss", nil)
	req.Host = "127.0.0.1:7432"
	req.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
	w := httptest.NewRecorder()

	app.routes().ServeHTTP(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /api/proposal/dismiss, got %d", w.Code)
	}
}

func TestRootInjectsRuntimeAppVersionInIndexHTML(t *testing.T) {
	orig := gitengine.AppVersion
	gitengine.AppVersion = "0.10.99"
	t.Cleanup(func() { gitengine.AppVersion = orig })

	mgr := gitengine.NewManager("")
	app := newApp("127.0.0.1:7432", mgr)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7432/", nil)
	req.Host = "127.0.0.1:7432"
	w := httptest.NewRecorder()

	app.routes().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, ">v0.10.99</button>") {
		t.Fatalf("expected runtime AppVersion in index.html, got stale button text")
	}
}

func TestReleaseProgressEndpointReturnsJSON(t *testing.T) {
	mgr := gitengine.NewManager("")
	app := newApp("127.0.0.1:7432", mgr)
	tok := app.newSession()

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7432/api/release/progress", nil)
	req.Host = "127.0.0.1:7432"
	req.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
	w := httptest.NewRecorder()

	app.routes().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
	}
}
