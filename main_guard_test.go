package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitarc/internal/gitengine"
)

func TestSessionValid(t *testing.T) {
	app := newApp("127.0.0.1:7432", gitengine.NewManager(""))
	if app.sessionValid("") {
		t.Fatal("empty token must be invalid")
	}
	if app.sessionValid("unknown") {
		t.Fatal("unknown token must be invalid")
	}
	tok := app.newSession()
	if !app.sessionValid(tok) {
		t.Fatal("fresh token must be valid")
	}
	app.sessMu.Lock()
	app.sessions[tok] = time.Now().Add(-time.Minute)
	app.sessMu.Unlock()
	if app.sessionValid(tok) {
		t.Fatal("expired token must be invalid")
	}
	app.sessMu.RLock()
	_, still := app.sessions[tok]
	app.sessMu.RUnlock()
	if still {
		t.Fatal("expired token must be evicted")
	}
}

func TestDecodePOST(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}

	rec := httptest.NewRecorder()
	if decodePOST(rec, httptest.NewRequest(http.MethodGet, "/x", nil), &dst) || rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET must be rejected with 405, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	if decodePOST(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("{bad")), &dst) || rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON must give 400, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	if !decodePOST(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"name":"ok"}`)), &dst) || dst.Name != "ok" {
		t.Fatalf("valid JSON must decode, got %+v", dst)
	}

	// Bodies over 1 MB are rejected.
	big := `{"name":"` + strings.Repeat("a", 1<<20+10) + `"}`
	rec = httptest.NewRecorder()
	if decodePOST(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(big)), &dst) {
		t.Fatal("oversized body must be rejected")
	}
}

func TestGuardRejectsForeignOriginAndBadToken(t *testing.T) {
	host := "127.0.0.1:7432"
	app := newApp(host, gitengine.NewManager(""))
	h := app.routes()

	// Wrong ?t= token must not issue a session cookie.
	req := httptest.NewRequest(http.MethodGet, "http://"+host+"/?t=wrong", nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("wrong token must not set a cookie")
	}

	// Valid session but foreign Origin on POST is forbidden.
	req = httptest.NewRequest(http.MethodGet, "http://"+host+"/", nil)
	req.Host = host
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}
	if !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie must be HttpOnly+SameSite=Strict: %+v", cookies[0])
	}

	post := httptest.NewRequest(http.MethodPost, "http://"+host+"/api/logs/clear", bytes.NewBufferString(`{}`))
	post.Host = host
	post.Header.Set("X-Requested-With", "gitarc")
	post.Header.Set("Origin", "http://evil.example")
	post.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, post)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign Origin must be 403, got %d", rec.Code)
	}
}

func TestAPIEndpointsInSimulation(t *testing.T) {
	host := "127.0.0.1:7432"
	app := newApp(host, gitengine.NewManager(""))
	h := app.routes()

	root := httptest.NewRequest(http.MethodGet, "http://"+host+"/", nil)
	root.Host = host
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, root)
	cookie := rr.Result().Cookies()[0]

	post := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://"+host+path, bytes.NewBufferString(body))
		r.Host = host
		r.Header.Set("X-Requested-With", "gitarc")
		r.Header.Set("Origin", "http://"+host)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	for _, p := range []string{"/api/logs/clear", "/api/spine/sync", "/api/simulation/reset", "/api/system/update-check"} {
		if rec := post(p, `{}`); rec.Code != http.StatusOK {
			t.Errorf("%s: expected 200, got %d: %s", p, rec.Code, rec.Body.String())
		}
	}
	// Invalid branch names must be rejected, never reach git.
	if rec := post("/api/branch/create", `{"name":"bad name; rm -rf /","hemisphere":"lower"}`); rec.Code == http.StatusOK {
		t.Errorf("invalid branch name must not succeed")
	}
	// Malformed JSON gives 400.
	if rec := post("/api/branch/create", `{`); rec.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON: expected 400, got %d", rec.Code)
	}
}

func TestValidateSafeGoTestArgs(t *testing.T) {
	valid := []string{
		"go test ./...",
		"go test .",
		"go test -v -race ./internal/mcp",
		"go test -count=1 -run TestFoo ./internal/gitengine/...",
	}
	for _, cmd := range valid {
		if _, err := validateSafeGoTestArgs(cmd); err != nil {
			t.Errorf("expected valid command %q, got error: %v", cmd, err)
		}
	}
	invalid := []string{
		"go test ../../../../tmp/...",
		"go test /tmp/evil_test.go",
		"go test ../other",
		"go test ./a/../b",
		"go test ...",
		`go test C:\evil`,
	}
	for _, cmd := range invalid {
		if _, err := validateSafeGoTestArgs(cmd); err == nil {
			t.Errorf("expected invalid command %q to be rejected", cmd)
		}
	}
}

func TestRootCookieRequiresTokenOnNonLoopbackAndTeamMode(t *testing.T) {
	cases := []struct {
		name     string
		host     string
		teamMode bool
		wantAuto bool
	}{
		{"loopback non-team", "127.0.0.1:7432", false, true},
		{"ipv6 loopback non-team", "[::1]:7432", false, true},
		{"localhost non-team", "localhost:7432", false, true},
		{"lan ip non-team", "192.168.1.5:7432", false, false},
		{"all interfaces non-team", "0.0.0.0:7432", false, false},
		{"loopback team mode", "127.0.0.1:7432", true, false},
	}
	for _, tc := range cases {
		mgr := gitengine.NewManager("")
		mgr.SetTeamMode(tc.teamMode)
		app := newApp(tc.host, mgr)
		h := app.routes()

		req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/", nil)
		req.Host = tc.host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		hasCookie := len(rec.Result().Cookies()) > 0
		if hasCookie != tc.wantAuto {
			t.Errorf("%s: auto cookie=%v want %v", tc.name, hasCookie, tc.wantAuto)
		}

		// Explicit valid ?t= token must always issue a cookie.
		treq := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/?t="+app.token, nil)
		treq.Host = tc.host
		trec := httptest.NewRecorder()
		h.ServeHTTP(trec, treq)
		if len(trec.Result().Cookies()) == 0 {
			t.Errorf("%s: valid ?t= token must issue session cookie", tc.name)
		}
	}
}

func TestLogsClearEnforcesRepoBindingAndDiffStatRequiresGET(t *testing.T) {
	host := "127.0.0.1:7432"
	app := newApp(host, gitengine.NewManager(""))
	h := app.routes()

	root := httptest.NewRequest(http.MethodGet, "http://"+host+"/", nil)
	root.Host = host
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, root)
	cookie := rr.Result().Cookies()[0]

	post := httptest.NewRequest(http.MethodPost, "http://"+host+"/api/logs/clear", bytes.NewBufferString(`{}`))
	post.Host = host
	post.Header.Set("X-Requested-With", "gitarc")
	post.Header.Set("Origin", "http://"+host)
	post.Header.Set(repoBindingHeader, "wrong-repo-id")
	post.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, post)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "repo_mismatch") {
		t.Fatalf("/api/logs/clear must reject mismatched repo header with 409 repo_mismatch, got %d: %s", rec.Code, rec.Body.String())
	}

	diffDel := httptest.NewRequest(http.MethodDelete, "http://"+host+"/api/working-tree/diff-stat", nil)
	diffDel.Host = host
	diffDel.Header.Set("X-Requested-With", "gitarc")
	diffDel.Header.Set("Origin", "http://"+host)
	diffDel.AddCookie(cookie)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, diffDel)
	if rec2.Code != http.StatusMethodNotAllowed {
		t.Fatalf("/api/working-tree/diff-stat DELETE must be 405, got %d", rec2.Code)
	}
}
