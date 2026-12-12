package server

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ojilon/RepoHub/internal/procattr"
)

// handleGitHTTP proxies git smart-HTTP to `git http-backend` (CGI), one
// invocation per request. URL shape: /git/<name>.git/<cgi-path> where
// <name> selects a registered repository and <cgi-path> is what git
// clients speak (info/refs, git-upload-pack, git-receive-pack).
func (s *Server) handleGitHTTP(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/git/")
	slash := strings.Index(trimmed, "/")
	if slash <= 0 {
		http.Error(w, `{"error":"expected /git/<name>.git/..."}`, http.StatusNotFound)
		return
	}
	name := strings.TrimSuffix(trimmed[:slash], ".git")
	cgiPath := trimmed[slash:] // e.g. "/info/refs" or "/git-upload-pack"

	repo, err := s.lookupRepo(name)
	if err != nil {
		http.Error(w, `{"error":"unknown repository"}`, http.StatusNotFound)
		return
	}

	// Phone push into a working copy: allow receive-pack, and let a push
	// to the checked-out branch update it in place when the tree is clean
	// (denied with a clear git error when dirty — matches the local-edit
	// guard).
	gitBin := s.app.Settings.GitPath()
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.Command(gitBin,
		"-c", "http.receivepack=true",
		"-c", "receive.denyCurrentBranch=updateInstead",
		"http-backend")

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}

	cmd.Dir = filepath.Dir(repo.Path)
	cmd.Env = gitCGIEnv(r, filepath.Dir(repo.Path), "/"+filepath.Base(repo.Path)+cgiPath, body)
	cmd.Stdin = bytes.NewReader(body)
	procattr.Set(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil && stdout.Len() == 0 {
		http.Error(w, fmt.Sprintf("git http-backend: %v: %s", err, stderr.String()), http.StatusInternalServerError)
		return
	}
	writeCGIResponse(w, stdout.Bytes())
}

// gitCGIEnv builds the CGI environment for git http-backend, inheriting
// the OS environment minus GIT_* (a stray GIT_DIR breaks http-backend,
// same lesson as gitcli).
func gitCGIEnv(r *http.Request, projectRoot, pathInfo string, body []byte) []string {
	env := stripGitEnv(os.Environ())
	add := func(k, v string) { env = append(env, k+"="+v) }
	add("GIT_PROJECT_ROOT", projectRoot)
	add("GIT_HTTP_EXPORT_ALL", "1")
	add("PATH_INFO", pathInfo)
	add("PATH_TRANSLATED", filepath.Join(projectRoot, pathInfo))
	add("REQUEST_METHOD", r.Method)
	add("QUERY_STRING", r.URL.RawQuery)
	add("CONTENT_LENGTH", strconv.Itoa(len(body)))
	if ct := r.Header.Get("Content-Type"); ct != "" {
		add("CONTENT_TYPE", ct)
	}
	if gp := r.Header.Get("Git-Protocol"); gp != "" {
		add("GIT_PROTOCOL", gp)
	}
	if ra := r.RemoteAddr; ra != "" {
		host := ra
		if h, _, err := splitHostPort(ra); err == nil {
			host = h
		}
		add("REMOTE_ADDR", host)
	}
	add("REMOTE_USER", "repohub")
	add("GATEWAY_INTERFACE", "CGI/1.1")
	add("SERVER_PROTOCOL", "HTTP/1.1")
	add("SERVER_SOFTWARE", "repohub")
	add("HTTPS", "")
	return env
}

func stripGitEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, e := range env {
		if strings.HasPrefix(e, "GIT_") {
			continue
		}
		out = append(out, e)
	}
	return out
}

func splitHostPort(hostport string) (string, string, error) {
	i := strings.LastIndex(hostport, ":")
	if i < 0 {
		return hostport, "", fmt.Errorf("no port")
	}
	return hostport[:i], hostport[i+1:], nil
}

// writeCGIResponse parses a CGI response (headers, blank line, body) and
// forwards it to the client.
func writeCGIResponse(w http.ResponseWriter, raw []byte) {
	headerEnd := bytes.Index(raw, []byte("\r\n\r\n"))
	sep := 4
	if headerEnd < 0 {
		headerEnd = bytes.Index(raw, []byte("\n\n"))
		sep = 2
	}
	if headerEnd < 0 {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
		return
	}
	status := http.StatusOK
	for _, line := range strings.Split(string(raw[:headerEnd]), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if strings.EqualFold(k, "Status") {
			code, _, _ := strings.Cut(v, " ")
			if n, err := strconv.Atoi(code); err == nil {
				status = n
			}
			continue
		}
		w.Header().Add(k, v)
	}
	w.WriteHeader(status)
	_, _ = w.Write(raw[headerEnd+sep:])
}
