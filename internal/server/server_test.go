package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ojilon/RepoHub/internal/core"
	"github.com/ojilon/RepoHub/internal/gitcli"
)

const testCode = "424242"

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "repohub-home")
	if err != nil {
		panic(err)
	}
	os.Setenv("REPOHUB_HOME", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// newTestServer returns an httptest server + token.
func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	app, err := core.Open()
	if err != nil {
		t.Fatal(err)
	}
	srv := New(app, Options{PairingCode: testCode})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Pair.
	tok := pair(t, ts.URL)
	return ts, tok
}

func pair(t *testing.T, base string) string {
	t.Helper()
	// Wrong code first (auth hardening).
	res, err := http.Post(base+"/api/pair", "application/json", strings.NewReader(`{"code":"000000"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong code status = %d", res.StatusCode)
	}
	res, err = http.Post(base+"/api/pair", "application/json",
		strings.NewReader(fmt.Sprintf(`{"code":%q}`, testCode)))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Token == "" {
		t.Fatalf("pair response: %v %+v", err, out)
	}
	return out.Token
}

func get(t *testing.T, url, token string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, body
}

func postJSON(t *testing.T, url, token, payload string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, body
}

// makeRepo registers a small repository with content.
func makeRepo(t *testing.T, app *core.App, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git, err := gitcli.New("", dir)
	if err != nil {
		t.Fatal(err)
	}
	must(t, git.Run("init", "-b", "main"))
	must(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+name+"\n"), 0o644))
	must(t, git.Run("add", "."))
	must(t, git.Run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "init"))
	if _, err := app.Repos.Add(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAuthFlow(t *testing.T) {
	ts, tok := newTestServer(t)

	// Health is open.
	res, body := get(t, ts.URL+"/api/health", "")
	if res.StatusCode != 200 || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("health: %d %s", res.StatusCode, body)
	}

	// Everything else requires a token.
	res, _ = get(t, ts.URL+"/api/repos", "")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token status = %d", res.StatusCode)
	}
	res, _ = get(t, ts.URL+"/api/repos", "wrong-token")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad token status = %d", res.StatusCode)
	}

	// With token: empty list.
	res, body = get(t, ts.URL+"/api/repos", tok)
	if res.StatusCode != 200 {
		t.Fatalf("repos: %d %s", res.StatusCode, body)
	}
	if !strings.Contains(string(body), `"repos"`) {
		t.Fatalf("body = %s", body)
	}
}

func TestPRsOverAPI(t *testing.T) {
	ts, tok := newTestServer(t)
	app, _ := core.Open()
	dir := makeRepo(t, app, "api-prs")
	_ = dir

	// Create a branch to PR.
	git, _ := gitcli.New("", dir)
	must(t, git.Run("checkout", "-b", "feature"))
	must(t, os.WriteFile(filepath.Join(dir, "x.txt"), []byte("x"), 0o644))
	must(t, git.Run("add", "."))
	must(t, git.Run("-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "feat"))
	must(t, git.Run("checkout", "main"))

	res, body := postJSON(t, ts.URL+"/api/prs", tok,
		`{"repo":"api-prs","base":"main","head":"feature","title":"Add x","description":"test"}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", res.StatusCode, body)
	}
	var created struct {
		PR struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"pr"`
	}
	must(t, json.Unmarshal(body, &created))
	if created.PR.ID == 0 || created.PR.Status != "open" {
		t.Fatalf("pr = %+v", created.PR)
	}

	res, body = get(t, ts.URL+"/api/prs?repo=api-prs", tok)
	if res.StatusCode != 200 || !strings.Contains(string(body), "Add x") {
		t.Fatalf("list: %d %s", res.StatusCode, body)
	}
}

func TestTasksOverAPI(t *testing.T) {
	ts, tok := newTestServer(t)
	app, _ := core.Open()
	dir := makeRepo(t, app, "api-tasks")
	// Define a task.
	must(t, os.WriteFile(filepath.Join(dir, "repohub.toml"), []byte(`
[[task]]
name = "hello"
command = "echo task-ran-ok"
artifacts = []
`), 0o644))

	res, body := get(t, ts.URL+"/api/tasks?repo=api-tasks", tok)
	if res.StatusCode != 200 || !strings.Contains(string(body), `"hello"`) {
		t.Fatalf("list: %d %s", res.StatusCode, body)
	}

	res, body = postJSON(t, ts.URL+"/api/tasks/run", tok, `{"repo":"api-tasks","task":"hello"}`)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("run: %d %s", res.StatusCode, body)
	}
	var started struct {
		Run struct {
			ID string `json:"id"`
		} `json:"run"`
	}
	must(t, json.Unmarshal(body, &started))

	// Poll to completion.
	var state string
	for i := 0; i < 100; i++ {
		res, body = get(t, ts.URL+"/api/tasks/runs/"+started.Run.ID, tok)
		if res.StatusCode != 200 {
			t.Fatalf("status: %d %s", res.StatusCode, body)
		}
		var st struct {
			Run struct {
				State string `json:"state"`
			} `json:"run"`
		}
		must(t, json.Unmarshal(body, &st))
		state = st.Run.State
		if state == "success" || state == "failed" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if state != "success" {
		t.Fatalf("state = %s", state)
	}

	// Log endpoint.
	res, body = get(t, ts.URL+"/api/tasks/runs/"+started.Run.ID+"?log=1", tok)
	if res.StatusCode != 200 || !strings.Contains(string(body), "task-ran-ok") {
		t.Fatalf("log: %d %s", res.StatusCode, body)
	}
}

func TestArtifactsGuard(t *testing.T) {
	ts, tok := newTestServer(t)
	app, _ := core.Open()
	dir := makeRepo(t, app, "api-arts")
	must(t, os.MkdirAll(filepath.Join(dir, "out"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "out", "a.apk"), []byte("apk"), 0o644))

	res, body := get(t, ts.URL+"/api/artifacts?repo=api-arts", tok)
	if res.StatusCode != 200 || !strings.Contains(string(body), "a.apk") {
		t.Fatalf("list: %d %s", res.StatusCode, body)
	}

	// Download inside the repo: OK.
	inside := filepath.Join(dir, "out", "a.apk")
	res, body = get(t, ts.URL+"/api/artifacts/download?path="+inside, tok)
	if res.StatusCode != 200 || string(body) != "apk" {
		t.Fatalf("download: %d %q", res.StatusCode, body)
	}

	// Download outside any registered repo: forbidden.
	res, _ = get(t, ts.URL+"/api/artifacts/download?path=/etc/passwd", tok)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("outside status = %d", res.StatusCode)
	}
}

// TestGitSmartHTTP exercises `git http-backend` end to end: clone from the
// server, then push back into the working copy.
func TestGitSmartHTTP(t *testing.T) {
	ts, tok := newTestServer(t)
	app, _ := core.Open()
	dir := makeRepo(t, app, "api-git")

	// Clone over HTTP (token embedded as URL username).
	cloneURL := fmt.Sprintf("http://%s@%s/git/api-git.git", tok, strings.TrimPrefix(ts.URL, "http://"))
	dest := filepath.Join(t.TempDir(), "clone")
	out, err := exec.Command("git", "clone", "--quiet", cloneURL, dest).CombinedOutput()
	if err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dest, "README.md")); err != nil {
		t.Fatal("cloned repo missing README")
	}

	// Commit in the clone and push back (denyCurrentBranch=updateInstead
	// applies it to the clean working copy on the server side).
	must(t, os.WriteFile(filepath.Join(dest, "phone.txt"), []byte("from phone"), 0o644))
	cg, _ := gitcli.New("", dest)
	must(t, cg.Run("add", "."))
	must(t, cg.Run("-c", "user.email=p@p", "-c", "user.name=phone", "commit", "-m", "phone change"))
	out, err = exec.Command("git", "-C", dest, "push", "origin", "main").CombinedOutput()
	if err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	// The server-side working copy now has the commit (updateInstead).
	data, err := os.ReadFile(filepath.Join(dir, "phone.txt"))
	if err != nil || string(data) != "from phone" {
		t.Fatalf("server-side file: %q %v", data, err)
	}

	// Unauthenticated clone must fail.
	badURL := fmt.Sprintf("http://wrong-token@%s/git/api-git.git", strings.TrimPrefix(ts.URL, "http://"))
	out, err = exec.Command("git", "clone", "--quiet", badURL, filepath.Join(t.TempDir(), "nope")).CombinedOutput()
	if err == nil {
		t.Fatal("unauthenticated clone should fail")
	}
	_ = out
}

func TestCloneEndpoint(t *testing.T) {
	ts, tok := newTestServer(t)
	app, _ := core.Open()
	src := makeRepo(t, app, "clone-src")
	// Clone the local source through the API by file:// URL.
	res, body := postJSON(t, ts.URL+"/api/repos/clone", tok,
		fmt.Sprintf(`{"url":%q}`, "file://"+src))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("clone: %d %s", res.StatusCode, body)
	}
}
