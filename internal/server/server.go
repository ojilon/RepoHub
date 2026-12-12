// Package server is the phone scaffold: a token-authenticated HTTP server
// that lets a phone on the same LAN browse repositories, clone/pull/push
// over git smart-HTTP (via `git http-backend`), create/list local PRs and
// run/list tasks. It is intentionally thin — every endpoint delegates to
// the core packages. There is no phone UI; docs/api.md documents curl.
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/ojilon/RepoHub/internal/appdata"
	"github.com/ojilon/RepoHub/internal/core"
	"github.com/ojilon/RepoHub/internal/netstate"
	"github.com/ojilon/RepoHub/internal/repos"
	"github.com/ojilon/RepoHub/internal/tasks"
)

// Options configures the server.
type Options struct {
	// PairingCode overrides the generated6-digit code (tests); empty =
	// generate a random one.
	PairingCode string
	// OnPairing is called with the LAN URL and code (terminal banner).
	OnPairing func(lanURL, code string)
}

// Server holds runtime state.
type Server struct {
	app *core.App
	opt Options

	mu     sync.Mutex
	code   string
	tries  int
	token  string
	srv    *http.Server
	lanURL string
}

// ServerInfo is what the UI/terminal banner shows.
type ServerInfo struct {
	LanURL      string `json:"lanUrl"`
	PairingCode string `json:"pairingCode"`
}

// New creates a server over the shared core.
func New(app *core.App, opt Options) *Server {
	if opt.PairingCode == "" {
		opt.PairingCode = randomCode()
	}
	return &Server{app: app, opt: opt, code: opt.PairingCode}
}

// Handler builds the HTTP mux (exposed for tests via httptest).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/pair", s.handlePair)
	mux.HandleFunc("GET /api/repos", s.auth(s.handleRepos))
	mux.HandleFunc("POST /api/repos/clone", s.auth(s.handleClone))
	mux.HandleFunc("GET /api/prs", s.auth(s.handlePRList))
	mux.HandleFunc("POST /api/prs", s.auth(s.handlePRCreate))
	mux.HandleFunc("GET /api/tasks", s.auth(s.handleTaskList))
	mux.HandleFunc("POST /api/tasks/run", s.auth(s.handleTaskRun))
	mux.HandleFunc("GET /api/tasks/runs/", s.auth(s.handleTaskRunGet))
	mux.HandleFunc("GET /api/artifacts", s.auth(s.handleArtifacts))
	mux.HandleFunc("GET /api/artifacts/download", s.auth(s.handleArtifactDownload))
	mux.HandleFunc("GET /git/", s.authGit(s.handleGitHTTP))
	mux.HandleFunc("POST /git/", s.authGit(s.handleGitHTTP))
	return mux
}

// Start binds addr and serves in the background (non-blocking; used by
// the GUI). Use Serve for the CLI (blocking + banner + Ctrl-C).
func (s *Server) Start(addr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil {
		return nil // already running
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.lanURL = lanURLFor(ln.Addr())
	s.srv = &http.Server{Handler: s.Handler()}
	go func(srv *http.Server) { _ = srv.Serve(ln) }(s.srv)
	return nil
}

// Stop shuts the server down (idempotent).
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil {
		_ = s.srv.Close()
		s.srv = nil
	}
}

// Info returns the LAN URL + pairing code (valid after Start/Serve bind).
func (s *Server) Info() ServerInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ServerInfo{LanURL: s.lanURL, PairingCode: s.code}
}

func lanURLFor(addr net.Addr) string {
	lan, _ := netstate.LocalIPv4()
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return ""
	}
	if lan == "" || host == "0.0.0.0" || host == "::" {
		lan = "127.0.0.1"
	}
	return fmt.Sprintf("http://%s:%s", lan, port)
}

// Serve binds addr, prints the pairing banner and blocks until SIGINT.
func (s *Server) Serve(addr string) error {
	if err := s.Start(addr); err != nil {
		return err
	}
	info := s.Info()
	fmt.Println("RepoHub server listening on", addr)
	fmt.Printf("LAN URL:   %s\n", info.LanURL)
	fmt.Printf("Pairing code: %s\n", info.PairingCode)
	fmt.Printf("Pair with: curl -s -X POST %s/api/pair -H 'Content-Type: application/json' -d '{\"code\":\"%s\"}'\n", info.LanURL, info.PairingCode)

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	fmt.Println("\nshutting down...")
	s.Stop()
	return nil
}

// ---------- auth ----------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "repohub"})
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tries++
	if s.tries > 5 {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; restart repohub serve for a new code")
		return
	}
	if req.Code != s.code {
		writeErr(w, http.StatusForbidden, "wrong pairing code")
		return
	}
	tok := randomToken()
	s.token = tok
	s.tries = 0
	writeJSON(w, http.StatusOK, map[string]string{"token": tok})
}

// tokenValid reports whether the request carries the issued token (via
// Authorization: Bearer, Basic password/username, or access_token query —
// git clients use Basic).
func (s *Server) tokenValid(r *http.Request) bool {
	s.mu.Lock()
	tok := s.token
	s.mu.Unlock()
	if tok == "" {
		return false
	}
	if ah := r.Header.Get("Authorization"); ah != "" {
		if strings.HasPrefix(ah, "Bearer ") {
			return constantTimeEq(strings.TrimPrefix(ah, "Bearer "), tok)
		}
		if strings.HasPrefix(ah, "Basic ") {
			if user, pass, ok := r.BasicAuth(); ok {
				return constantTimeEq(pass, tok) || constantTimeEq(user, tok)
			}
		}
	}
	if q := r.URL.Query().Get("access_token"); q != "" {
		return constantTimeEq(q, tok)
	}
	return false
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.tokenValid(r) {
			// The Basic challenge makes git clients resend the request
			// with the token embedded in the URL as credentials.
			if strings.HasPrefix(r.URL.Path, "/git/") {
				w.Header().Set("WWW-Authenticate", `Basic realm="repohub"`)
			}
			writeErr(w, http.StatusUnauthorized, "missing or invalid token (pair first: POST /api/pair)")
			return
		}
		next(w, r)
	}
}

// authGit allows either the API token or... only the token (git URL
// embeds it as the password: http://TOKEN@host/git/name.git).
func (s *Server) authGit(next http.HandlerFunc) http.HandlerFunc {
	return s.auth(next)
}

// ---------- API handlers ----------

func (s *Server) handleRepos(w http.ResponseWriter, r *http.Request) {
	list, err := s.app.Repos.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"repos": list})
}

func (s *Server) handleClone(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL   string `json:"url"`
		Path  string `json:"path"`  // optional destination (default: appdata/clones/<name>)
		Depth int    `json:"depth"` // optional shallow depth
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
		writeErr(w, http.StatusBadRequest, `{"error":"url required"}`)
		return
	}
	dest := req.Path
	if dest == "" {
		dir, err := appdataCloneDir()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		base := strings.TrimSuffix(filepath.Base(req.URL), ".git")
		dest = filepath.Join(dir, base)
	}
	git, err := s.app.GitRunner()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	args := []string{"clone"}
	if req.Depth > 0 {
		args = append(args, "--depth", strconv.Itoa(req.Depth))
	}
	args = append(args, req.URL, dest)
	if out, err := git.Output(args...); err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Sprintf("git clone: %v\n%s", err, out))
		return
	}
	repo, err := s.app.Repos.Add(dest)
	if err != nil && !strings.Contains(err.Error(), "already registered") {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"repo": repo, "path": dest})
}

func (s *Server) handlePRList(w http.ResponseWriter, r *http.Request) {
	repoName := r.URL.Query().Get("repo")
	repo, err := s.lookupRepo(repoName)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	status := r.URL.Query().Get("status")
	list, err := s.app.PRs.List(repo.ID, status)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prs": list})
}

func (s *Server) handlePRCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo        string `json:"repo"`
		Base        string `json:"base"`
		Head        string `json:"head"`
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	repo, err := s.lookupRepo(req.Repo)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if req.Title == "" || req.Base == "" || req.Head == "" {
		writeErr(w, http.StatusBadRequest, "repo, base, head and title are required")
		return
	}
	pr, err := s.app.PRs.Create(repo.Path, repo.ID, req.Base, req.Head, req.Title, req.Description)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"pr": pr})
}

func (s *Server) handleTaskList(w http.ResponseWriter, r *http.Request) {
	repoName := r.URL.Query().Get("repo")
	repo, err := s.lookupRepo(repoName)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	defs, err := tasks.LoadDefs(repo.Path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	runs := s.app.Tasks.List()
	writeJSON(w, http.StatusOK, map[string]any{"tasks": defs, "runs": runs})
}

func (s *Server) handleTaskRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo string `json:"repo"`
		Task string `json:"task"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	repo, err := s.lookupRepo(req.Repo)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	defs, err := tasks.LoadDefs(repo.Path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var def *tasks.Def
	for i := range defs {
		if defs[i].Name == req.Task {
			def = &defs[i]
			break
		}
	}
	if def == nil {
		writeErr(w, http.StatusNotFound, fmt.Sprintf("task %q not defined in %s", req.Task, repo.Name))
		return
	}
	run, err := s.app.Tasks.Start(repo.Path, *def)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

func (s *Server) handleTaskRunGet(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/tasks/runs/")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "run id required")
		return
	}
	run, err := s.app.Tasks.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if r.URL.Query().Get("log") == "1" {
		log, err := s.app.Tasks.Log(id, 256<<10)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, log)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (s *Server) handleArtifacts(w http.ResponseWriter, r *http.Request) {
	repoName := r.URL.Query().Get("repo")
	repo, err := s.lookupRepo(repoName)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	// Reuse task artifact discovery: list files from completed runs plus a
	// generic out/ and build/ glob for repos without runs yet.
	seen := map[string]tasks.Artifact{}
	for _, run := range s.app.Tasks.List() {
		if run.RepoPath != repo.Path {
			continue
		}
		for _, a := range run.Artifacts {
			seen[a.Path] = a
		}
	}
	for _, pat := range []string{"out/*", "build/*", "dist/*", "*.apk", "*.jar"} {
		for _, a := range globRepo(repo.Path, pat) {
			seen[a.Path] = a
		}
	}
	list := make([]tasks.Artifact, 0, len(seen))
	for _, a := range seen {
		list = append(list, a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"artifacts": list})
}

func (s *Server) handleArtifactDownload(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeErr(w, http.StatusBadRequest, "path required")
		return
	}
	clean := filepath.Clean(path)
	// The path must live inside a registered repository (no arbitrary reads).
	repo, err := s.app.Repos.GetByPath(clean)
	if err != nil {
		// Maybe a file inside a repo: check its parent chain against the list.
		list, lerr := s.app.Repos.List()
		if lerr != nil {
			writeErr(w, http.StatusNotFound, "not a registered repository")
			return
		}
		found := false
		for i := range list {
			if isInside(list[i].Path, clean) {
				repo = &list[i]
				found = true
				break
			}
		}
		if !found {
			writeErr(w, http.StatusForbidden, "path is not inside a registered repository")
			return
		}
	}
	_ = repo
	fi, err := os.Stat(clean)
	if err != nil || fi.IsDir() {
		writeErr(w, http.StatusNotFound, "file not found")
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filepath.Base(clean)+"\"")
	http.ServeFile(w, r, clean)
}

func (s *Server) lookupRepo(name string) (*repos.Repo, error) {
	list, err := s.app.Repos.List()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if strings.EqualFold(list[i].Name, name) {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("repository %q not registered", name)
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func randomCode() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	n := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
	return fmt.Sprintf("%06d", n%1000000)
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func constantTimeEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

func isInside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func appdataCloneDir() (string, error) {
	// Clones land next to the app database, in clones/.
	dir, err := appdata.Dir()
	if err != nil {
		return "", err
	}
	base := filepath.Join(dir, "clones")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	return base, nil
}

func globRepo(repoPath, pat string) []tasks.Artifact {
	full := filepath.Join(repoPath, pat)
	matches, err := filepath.Glob(full)
	if err != nil {
		return nil
	}
	var out []tasks.Artifact
	for _, m := range matches {
		fi, err := os.Stat(m)
		if err != nil || fi.IsDir() {
			continue
		}
		out = append(out, tasks.Artifact{Path: m, Size: fi.Size()})
	}
	return out
}
