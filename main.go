package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"gitarc/internal/gitengine"
	"gitarc/internal/mcp"
)

//go:embed web
var webFS embed.FS

const (
	cookieName            = "gitarc_session"
	contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; style-src-attr 'none'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
)

type App struct {
	host     string
	token    string
	mgr      *gitengine.Manager
	sessMu   sync.RWMutex
	sessions map[string]time.Time
}

func newApp(host string, mgr *gitengine.Manager) *App {
	return &App{
		host:     host,
		token:    randomHex(24),
		mgr:      mgr,
		sessions: make(map[string]time.Time),
	}
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (a *App) newSession() string {
	tok := randomHex(24)
	now := time.Now()
	a.sessMu.Lock()
	if len(a.sessions) >= 256 {
		for k, exp := range a.sessions {
			if now.After(exp) {
				delete(a.sessions, k)
			}
		}
		// Hâlâ doluysa en eski oturumu düşür (bellek DoS koruması)
		if len(a.sessions) >= 256 {
			var oldestKey string
			var oldestExp time.Time
			for k, exp := range a.sessions {
				if oldestKey == "" || exp.Before(oldestExp) {
					oldestKey, oldestExp = k, exp
				}
			}
			if oldestKey != "" {
				delete(a.sessions, oldestKey)
			}
		}
	}
	a.sessions[tok] = now.Add(12 * time.Hour)
	a.sessMu.Unlock()
	return tok
}

func (a *App) sessionValid(tok string) bool {
	if tok == "" {
		return false
	}
	a.sessMu.RLock()
	exp, ok := a.sessions[tok]
	a.sessMu.RUnlock()
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		a.sessMu.Lock()
		delete(a.sessions, tok)
		a.sessMu.Unlock()
		return false
	}
	return true
}

// noProjectAllowed: "proje yok" durumunda da çalışan uçlar.
var noProjectAllowed = map[string]bool{
	"/api/snapshot":               true,
	"/api/repo/add":               true,
	"/api/repo/switch":            true,
	"/api/repo/remove":            true,
	"/api/system/choose-folder":   true,
	"/api/system/update-check":    true,
	"/api/system/update-apply":    true,
	"/api/system/update-channel":  true,
	"/api/system/skills":          true,
	"/api/system/skills/install":  true,
	"/api/system/git-status-ping": true,
	"/api/system/activity":        true,
	"/api/system/activity/clear":  true,
	"/api/logs/clear":             true,
}

// repoBindingHeader: istemcinin (sekmenin) gösterdiği projenin kimliği. Sunucuda "etkin proje" tek ve geneldir; başka bir
// sekme projeyi değiştirdiyse eski sekmedeki bir işlem (dal sil, merge, commit...) sessizce ÖTEKİ projeye giderdi.
const repoBindingHeader = "X-GitArc-Repo"

// repoBindingExempt: projeyi değiştiren/seçen ya da projeden bağımsız uçlar bağlamadan muaftır (anlık görüntü ve yoklama
// da: sekme yeni etkin projeyi bunlarla öğrenir).
func repoBindingExempt(path string) bool {
	switch path {
	case "/api/snapshot", "/api/repo/switch", "/api/repo/add", "/api/repo/remove", "/api/dashboard", "/api/dashboard/refresh":
		return true
	}
	return strings.HasPrefix(path, "/api/system/")
}

func isLoopbackListenHost(host string) bool {
	h := host
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		h = parsed
	}
	h = strings.Trim(strings.ToLower(strings.TrimSpace(h)), "[]")
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (a *App) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// DNS rebinding guard
		if r.Host != a.host {
			http.Error(w, "yasak host", http.StatusForbidden)
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil || !a.sessionValid(c.Value) {
			writeJSONError(w, http.StatusUnauthorized, "oturum yok ya da süresi doldu")
			return
		}
		// CSRF guard for mutating requests
		if r.Method == http.MethodPost {
			if r.Header.Get("X-Requested-With") != "gitarc" {
				writeJSONError(w, http.StatusForbidden, "eksik X-Requested-With başlığı")
				return
			}
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+a.host {
				writeJSONError(w, http.StatusForbidden, "yasak Origin")
				return
			}
		}
		// Proje bağlama: başlık varsa ve sunucudaki etkin projeyle uyuşmuyorsa işlem YAPILMAZ. Başlık yoksa (CLI, testler,
		// eski istemci) bağlama uygulanmaz.
		if want := r.Header.Get(repoBindingHeader); want != "" && !repoBindingExempt(r.URL.Path) {
			if active := a.mgr.ActiveRepoID(); want != active {
				writeJSON(w, http.StatusConflict, map[string]string{
					"error":        "Proje değişti: bu sekme başka bir projeyi gösteriyor, sunucuda farklı bir proje açık. İşlem yapılmadı; sayfa yenileniyor.",
					"code":         "repo_mismatch",
					"activeRepoId": active,
				})
				return
			}
		}
		// Açık proje yokken yalnızca proje ekleme/seçme ve salt okunur uçlar çalışır; diğerleri sahte bir depoya
		// işlem yapmasın diye reddedilir.
		if !noProjectAllowed[r.URL.Path] && a.mgr.NoProject() {
			writeJSONError(w, http.StatusConflict, "Önce bir proje ekleyin: açık bir Git deposu yok")
			return
		}
		next(w, r)
	}
}

func (a *App) root(static http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host {
			http.Error(w, "yasak host", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" {
			if subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) == 1 {
				http.SetCookie(w, &http.Cookie{
					Name:     cookieName,
					Value:    a.newSession(),
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
				})
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		// Issue a session cookie on initial root page navigation only for local non-team loopback UX.
		// Non-loopback (LAN/0.0.0.0) and Team Server deployments require ?t=<token>.
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && isLoopbackListenHost(a.host) && !a.mgr.IsTeamMode() {
			c, err := r.Cookie(cookieName)
			if err != nil || !a.sessionValid(c.Value) {
				http.SetCookie(w, &http.Cookie{
					Name:     cookieName,
					Value:    a.newSession(),
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
				})
			}
		}
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		// İlk açılışta gömülü index.html içindeki sabit "v0.10.0" metninin flaş yapmasını önle:
		// release ikilisindeki gerçek AppVersion değerini doğrudan ilk HTML yanıtına bas.
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			if raw, err := webFS.ReadFile("web/index.html"); err == nil {
				chip := gitengine.VersionChipText() // sürüm derlemesinde "v0.10.17", kaynaktan derlemede "dev · <sha>"
				body := strings.ReplaceAll(string(raw), ">v0.10.0</button>", ">"+chip+"</button>")
				body = strings.ReplaceAll(body, "Mevcut sürüm: v0.10.0", "Mevcut sürüm: "+chip)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte(body))
				return
			}
		}
		static.ServeHTTP(w, r)
	})
}

func (a *App) routes() http.Handler {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embed web fs error: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", a.root(http.FileServer(http.FS(sub))))
	mux.HandleFunc("/api/snapshot", a.guard(a.handleSnapshot))
	mux.HandleFunc("/api/dashboard", a.guard(a.handleDashboard))
	mux.HandleFunc("/api/dashboard/refresh", a.guard(a.handleDashboardRefresh))
	mux.HandleFunc("/api/repo/switch", a.guard(a.handleSwitchRepo))
	mux.HandleFunc("/api/repo/add", a.guard(a.handleAddProject))
	mux.HandleFunc("/api/repo/remove", a.guard(a.handleRemoveProject))
	mux.HandleFunc("/api/repo/base-branch", a.guard(a.handleSetBaseBranch))
	mux.HandleFunc("/api/repo/channel", a.guard(a.handleCreateChannel))
	mux.HandleFunc("/api/branch/create", a.guard(a.handleCreateBranch))
	mux.HandleFunc("/api/branch/checkout", a.guard(a.handleCheckoutBranch))
	mux.HandleFunc("/api/branch/merge", a.guard(a.handleMergeBranch))
	mux.HandleFunc("/api/branch/promote", a.guard(a.handlePromoteBranch))
	mux.HandleFunc("/api/working-tree/commit", a.guard(a.handleCommitWorkingTree))
	mux.HandleFunc("/api/working-tree/diff-stat", a.guard(a.handleDiffStat))
	mux.HandleFunc("/api/diff", a.guard(a.handleGetDiff))
	mux.HandleFunc("/api/stash/drop", a.guard(a.handleDropStash))
	mux.HandleFunc("/api/working-tree/discard", a.guard(a.handleDiscardWorkingTree))
	mux.HandleFunc("/api/proposal/dismiss", a.guard(a.handleDismissProposal))
	mux.HandleFunc("/api/proposal/approve", a.guard(a.handleApproveProposal))
	mux.HandleFunc("/api/conflict/inspect", a.guard(a.handleInspectConflict))
	mux.HandleFunc("/api/branch/resolve", a.guard(a.handleResolveConflict))
	mux.HandleFunc("/api/branch/fix-ci", a.guard(a.handleFixCI))
	mux.HandleFunc("/api/ci/check", a.guard(a.handleCheckDetails))
	mux.HandleFunc("/api/ci/rerun", a.guard(a.handleRerunFailedCI))
	mux.HandleFunc("/api/branch/delete", a.guard(a.handleDeleteBranch))
	mux.HandleFunc("/api/branch/prune", a.guard(a.handlePruneGone))
	mux.HandleFunc("/api/branch/prune-gone", a.guard(a.handlePruneGone))
	mux.HandleFunc("/api/pr/edit", a.guard(a.handleEditPR))
	mux.HandleFunc("/api/commit/amend", a.guard(a.handleAmendCommit))
	mux.HandleFunc("/api/spine/sync", a.guard(a.handleSyncSpine))
	mux.HandleFunc("/api/sync-spine", a.guard(a.handleSyncSpine))
	mux.HandleFunc("/api/spine/push", a.guard(a.handlePushSpine))
	mux.HandleFunc("/api/logs/clear", a.guard(a.handleClearLogs))
	mux.HandleFunc("/api/system/update-check", a.guard(a.handleUpdateCheck))
	mux.HandleFunc("/api/system/update-apply", a.guard(a.handleUpdateApply))
	mux.HandleFunc("/api/system/update-channel", a.guard(a.handleUpdateChannel))
	mux.HandleFunc("/api/system/skills", a.guard(a.handleSkills))
	mux.HandleFunc("/api/system/skills/install", a.guard(a.handleSkillInstall))
	mux.HandleFunc("/api/repo/protect", a.guard(a.handleProtectBranch))
	mux.HandleFunc("/api/repo/protection/plan", a.guard(a.handleProtectionPlan))
	mux.HandleFunc("/api/queue/plan", a.guard(a.handleQueuePlan))
	mux.HandleFunc("/api/queue/limits", a.guard(a.handleSetQueueLimits))
	mux.HandleFunc("/api/publish/plan", a.guard(a.handlePublishPlan))
	mux.HandleFunc("/api/publish/run", a.guard(a.handlePublishRun))
	mux.HandleFunc("/api/release/plan", a.guard(a.handleReleasePlan))
	mux.HandleFunc("/api/release/apply", a.guard(a.handleReleaseApply))
	mux.HandleFunc("/api/release/config", a.guard(a.handleReleaseConfig))
	mux.HandleFunc("/api/release/setup/plan", a.guard(a.handleReleaseSetupPlan))
	mux.HandleFunc("/api/release/setup/apply", a.guard(a.handleReleaseSetupApply))
	mux.HandleFunc("/api/release/rollback/plan", a.guard(a.handleReleaseRollbackPlan))
	mux.HandleFunc("/api/release/rollback", a.guard(a.handleReleaseRollback))
	mux.HandleFunc("/api/release/progress", a.guard(a.handleReleaseProgress))
	mux.HandleFunc("/api/local-test/plan", a.guard(a.handleLocalTestPlan))
	mux.HandleFunc("/api/local-test/config", a.guard(a.handleLocalTestConfig))
	mux.HandleFunc("/api/local-test/setup/apply", a.guard(a.handleLocalTestSetupApply))
	mux.HandleFunc("/api/local-test/start", a.guard(a.handleLocalTestStart))
	mux.HandleFunc("/api/local-test/stop", a.guard(a.handleLocalTestStop))
	mux.HandleFunc("/api/local-test/progress", a.guard(a.handleLocalTestProgress))
	mux.HandleFunc("/api/branch/compare", a.guard(a.handleBranchCompare))
	mux.HandleFunc("/api/branch/update/plan", a.guard(a.handleBranchUpdatePlan))
	mux.HandleFunc("/api/branch/update", a.guard(a.handleBranchUpdate))
	mux.HandleFunc("/api/queue/step/plan", a.guard(a.handleQueueStepPlan))
	mux.HandleFunc("/api/queue/step", a.guard(a.handleQueueStep))
	mux.HandleFunc("/api/queue/run/plan", a.guard(a.handleQueueRunPlan))
	mux.HandleFunc("/api/queue/run/start", a.guard(a.handleQueueRunStart))
	mux.HandleFunc("/api/queue/run/stop", a.guard(a.handleQueueRunStop))
	mux.HandleFunc("/api/queue/run/status", a.guard(a.handleQueueRunStatus))
	mux.HandleFunc("/api/queue/fast-merge/plan", a.guard(a.handleFastMergePlan))
	mux.HandleFunc("/api/queue/fast-merge/run", a.guard(a.handleFastMergeRun))
	mux.HandleFunc("/api/system/choose-folder", a.guard(a.handleChooseFolder))
	mux.HandleFunc("/api/system/git-status-ping", a.guard(a.handleGitStatusPing))
	mux.HandleFunc("/api/system/activity", a.guard(a.handleSystemActivity))
	mux.HandleFunc("/api/system/activity/clear", a.guard(a.handleSystemActivityClear))
	mux.HandleFunc("/api/simulation/reset", a.guard(a.handleResetSimulation))
	mux.HandleFunc("/api/reset", a.guard(a.handleResetSimulation))
	mux.HandleFunc("/api/test/run", a.guard(a.handleRunLocalTest))
	mux.HandleFunc("/api/run-local", a.guard(a.handleRunLocalTest))
	return mux
}

func decodePOST(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(dst); err != nil {
		writeJSONError(w, http.StatusBadRequest, "geçersiz JSON gövdesi")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	}
	if cmd != nil {
		_ = cmd.Start()
	}
}

func main() {
	ensureDesktopPATH()
	// Alt komutlar bayrak çözümlemesinden ÖNCE: `gitarc version` (kendini güncelleme sürümü bununla doğrular) ve `gitarc update`.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "-version", "--version":
			fmt.Println(versionLine())
			return
		case "update":
			os.Exit(runUpdateCLI(os.Args[2:], os.Stdin, os.Stdout, os.Stderr, nil))
		}
	}
	addr := flag.String("addr", "127.0.0.1:7432", "dinlenecek yerel adres (örn. 127.0.0.1:7432 veya 127.0.0.1:0)")
	repoPath := flag.String("repo", ".", "doğrudan açılacak yerel git deposu yolu")
	demoMode := flag.Bool("demo", false, "örnek GitArc playground deposuyla başlat")
	openUI := flag.Bool("open", true, "başlatınca varsayılan tarayıcıda aç")
	mcpMode := flag.Bool("mcp", false, "stdio üzerinden MCP JSON-RPC 2.0 sunucusu olarak çalıştır")
	teamMode := flag.Bool("team", false, "paylaşılan ekip sunucusu modu (sunucudaki HEAD dalı korur)")
	flag.Parse()

	targetRepo := *repoPath
	if *demoMode || *repoPath == "demo" || *repoPath == "playground" {
		playgroundPath, err := gitengine.EnsurePlaygroundRepo("", false)
		if err != nil {
			log.Fatalf("playground hazırlanamadı: %v", err)
		}
		targetRepo = playgroundPath
	}

	mgr := gitengine.NewManager(targetRepo)
	if *teamMode {
		mgr.SetTeamMode(true)
	}

	if *mcpMode {
		if err := mcp.ServeStdio(os.Stdin, os.Stdout, mgr); err != nil {
			log.Fatalf("mcp sunucu hatası: %v", err)
		}
		return
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		// Port meşgulse rastgele boş port seç
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatalf("sunucu dinlenemedi: %v", err)
		}
	}

	host := ln.Addr().String()
	app := newApp(host, mgr)
	srv := &http.Server{
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	url := fmt.Sprintf("http://%s/?t=%s", host, app.token)
	if !isLoopbackListenHost(host) || *teamMode {
		fmt.Printf("GitArc Kokpit hazır (token gerekli): %s\n", url)
	} else {
		fmt.Printf("GitArc Kokpit hazır: http://%s/\n", host)
	}
	if *openUI {
		openBrowser(url)
	}

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("sunucu hatası: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
