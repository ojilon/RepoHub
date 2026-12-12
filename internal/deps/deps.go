// Package deps detects dependency manifests in a repository and reads the
// declared versions: go.mod, package.json, build.gradle(.kts), Cargo.toml
// and requirements.txt. Detection is local file parsing only — no network,
// no tool execution — so it works fully offline.
package deps

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// Dependency is one declared dependency.
type Dependency struct {
	Name    string `json:"name"`
	Version string `json:"version"` // "" when the manifest declares none
	Scope   string `json:"scope"`   // runtime | dev | test | build | plugin | indirect
}

// Manifest is one detected manifest file and its dependencies.
type Manifest struct {
	Type         string       `json:"type"` // gomod | npm | gradle | cargo | pypi
	Path         string       `json:"path"` // relative to repo root
	ProjectName  string       `json:"projectName"`
	Dependencies []Dependency `json:"dependencies"`
	Error        string       `json:"error,omitempty"` // parse failure, deps may be partial
}

// skipDirs are never descended into while looking for manifests.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "build": true,
	"dist": true, "target": true, ".venv": true, "venv": true,
	"__pycache__": true, ".gradle": true, ".idea": true, ".vscode": true,
}

// maxManifestDepth limits how deep manifests are searched (gradle
// subprojects like app/build.gradle sit one or two levels down).
const maxManifestDepth = 4

// Scan finds and parses all known manifests under root.
func Scan(root string) ([]Manifest, error) {
	var out []Manifest
	err := walk(root, "", 0, &out)
	return out, err
}

func walk(root, rel string, depth int, out *[]Manifest) error {
	if depth > maxManifestDepth {
		return nil
	}
	dir := filepath.Join(root, rel)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil // unreadable: skip
	}
	for _, e := range entries {
		if e.IsDir() {
			if skipDirs[e.Name()] || (strings.HasPrefix(e.Name(), ".") && e.Name() != ".") {
				continue
			}
			child := rel
			if child == "" {
				child = e.Name()
			} else {
				child = filepath.Join(rel, e.Name())
			}
			if err := walk(root, child, depth+1, out); err != nil {
				return err
			}
			continue
		}
		if m, ok := detect(root, rel, e.Name()); ok {
			*out = append(*out, m)
		}
	}
	return nil
}

// detectors maps manifest file names to parsers.
var detectorByFile = map[string]func(root, rel, name string) Manifest{
	"go.mod":           parseGoMod,
	"package.json":     parsePackageJSON,
	"build.gradle":     parseGradle,
	"build.gradle.kts": parseGradle,
	"Cargo.toml":       parseCargo,
	"requirements.txt": parseRequirements,
	"pubspec.yaml":     nil, // reserved: not implemented (see docs/extending.md)
}

func detect(root, rel, name string) (Manifest, bool) {
	fn, ok := detectorByFile[name]
	if !ok || fn == nil {
		return Manifest{}, false
	}
	return fn(root, rel, name), true
}

func readLines(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
}

func relPath(root, rel, name string) string {
	p := filepath.Join(rel, name)
	return filepath.ToSlash(p)
}

// --- go.mod ---

var (
	gomodModuleRe = regexp.MustCompile(`^module\s+(\S+)`)
	gomodReqRe    = regexp.MustCompile(`^\s*(\S+)\s+(v[^\s/]+)(\s*//\s*indirect)?\s*$`)
)

func parseGoMod(root, rel, name string) Manifest {
	m := Manifest{Type: "gomod", Path: relPath(root, rel, name)}
	lines := readLines(filepath.Join(root, rel, name))
	inRequire := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if mm := gomodModuleRe.FindStringSubmatch(trimmed); mm != nil {
			m.ProjectName = mm[1]
			continue
		}
		if strings.HasPrefix(trimmed, "require (") || trimmed == "require (" {
			inRequire = true
			continue
		}
		if inRequire {
			if trimmed == ")" {
				inRequire = false
				continue
			}
			if mm := gomodReqRe.FindStringSubmatch(line); mm != nil {
				scope := "runtime"
				if mm[3] != "" {
					scope = "indirect"
				}
				m.Dependencies = append(m.Dependencies, Dependency{
					Name: mm[1], Version: mm[2], Scope: scope,
				})
			}
			continue
		}
		// single-line require
		if strings.HasPrefix(trimmed, "require ") {
			if mm := gomodReqRe.FindStringSubmatch(strings.TrimPrefix(trimmed, "require ")); mm != nil {
				m.Dependencies = append(m.Dependencies, Dependency{
					Name: mm[1], Version: mm[2], Scope: "runtime",
				})
			}
		}
	}
	return m
}

// --- package.json ---

func parsePackageJSON(root, rel, name string) Manifest {
	m := Manifest{Type: "npm", Path: relPath(root, rel, name)}
	data, err := os.ReadFile(filepath.Join(root, rel, name))
	if err != nil {
		m.Error = err.Error()
		return m
	}
	// Strict JSON (the npm ecosystem tolerates no comments in practice;
	// lenient parsing is a documented extension point in docs/extending.md).
	var pkg struct {
		Name            string            `json:"name"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		m.Error = fmt.Sprintf("parse: %v", err)
		return m
	}
	m.ProjectName = pkg.Name
	for n, v := range pkg.Dependencies {
		m.Dependencies = append(m.Dependencies, Dependency{Name: n, Version: v, Scope: "runtime"})
	}
	for n, v := range pkg.DevDependencies {
		m.Dependencies = append(m.Dependencies, Dependency{Name: n, Version: v, Scope: "dev"})
	}
	sortDeps(m.Dependencies)
	return m
}

// --- gradle ---

var (
	gradleDepRe    = regexp.MustCompile(`(?i)^\s*(implementation|api|compileOnly|runtimeOnly|testImplementation|androidTestImplementation|kapt|ksp|classpath|annotationProcessor)\s*[\( ]\s*['"]([^'"\s]+):([^'"\s]+):([^'"\s]+)['"]`)
	gradleKtsDepRe = regexp.MustCompile(`(?i)^\s*(implementation|api|compileOnly|runtimeOnly|testImplementation|androidTestImplementation|kapt|ksp|classpath|annotationProcessor)\s*\(?\s*["']([^'"\s]+):([^'"\s]+):([^'"\s]+)["']`)
	gradlePluginRe = regexp.MustCompile(`^\s*(?:id|alias)\s*\(?\s*["']([a-zA-Z0-9._-]+)["']\s*\)?\s*(?:version\s*\(?\s*["']([^"']+)["']\s*\)?)?`)
	gradleGroupRe  = regexp.MustCompile(`^\s*group\s*=\s*['"]([^'"]+)['"]`)
	gradleNameRe   = regexp.MustCompile(`^\s*(?:rootProject\.)?name\s*=\s*['"]([^'"]+)['"]`)
)

func parseGradle(root, rel, name string) Manifest {
	m := Manifest{Type: "gradle", Path: relPath(root, rel, name)}
	kts := strings.HasSuffix(name, ".kts")
	depRe := gradleDepRe
	if kts {
		depRe = gradleKtsDepRe
	}
	var group string
	for _, line := range readLines(filepath.Join(root, rel, name)) {
		if mm := gradleGroupRe.FindStringSubmatch(line); mm != nil {
			group = mm[1]
		}
		if mm := gradleNameRe.FindStringSubmatch(line); mm != nil {
			m.ProjectName = mm[1]
		}
		if mm := depRe.FindStringSubmatch(line); mm != nil {
			m.Dependencies = append(m.Dependencies, Dependency{
				Name:    mm[2] + ":" + mm[3],
				Version: mm[4],
				Scope:   strings.ToLower(mm[1]),
			})
			continue
		}
		if mm := gradlePluginRe.FindStringSubmatch(line); mm != nil {
			// plugins {} entries sit at low indentation; the regex cannot
			// match comment lines because it anchors on id/alias.
			indent := len(line) - len(strings.TrimLeft(line, " \t"))
			if indent <= 4 {
				ver := ""
				if len(mm) > 2 {
					ver = mm[2]
				}
				m.Dependencies = append(m.Dependencies, Dependency{
					Name: mm[1], Version: ver, Scope: "plugin",
				})
			}
		}
	}
	if m.ProjectName == "" && group != "" {
		m.ProjectName = group
	}
	sortDeps(m.Dependencies)
	return m
}

// --- Cargo.toml ---

func parseCargo(root, rel, name string) Manifest {
	m := Manifest{Type: "cargo", Path: relPath(root, rel, name)}
	var doc map[string]any
	if _, err := toml.DecodeFile(filepath.Join(root, rel, name), &doc); err != nil {
		m.Error = fmt.Sprintf("parse: %v", err)
		return m
	}
	if pkg, ok := doc["package"].(map[string]any); ok {
		if n, ok := pkg["name"].(string); ok {
			m.ProjectName = n
		}
	}
	for _, section := range []struct {
		key   string
		scope string
	}{
		{"dependencies", "runtime"},
		{"dev-dependencies", "dev"},
		{"build-dependencies", "build"},
	} {
		deps, ok := doc[section.key].(map[string]any)
		if !ok {
			continue
		}
		for n, raw := range deps {
			ver := ""
			switch v := raw.(type) {
			case string:
				ver = v
			case map[string]any:
				if s, ok := v["version"].(string); ok {
					ver = s
				} else if ok, _ := v["workspace"].(bool); ok {
					ver = "(workspace)"
				}
			}
			m.Dependencies = append(m.Dependencies, Dependency{
				Name: n, Version: ver, Scope: section.scope,
			})
		}
	}
	sortDeps(m.Dependencies)
	return m
}

// --- requirements.txt ---

var reqLineRe = regexp.MustCompile(`^\s*([A-Za-z0-9._-]+)\s*((?:[=<>!~]=?|===)\s*[^#\s]+)?\s*(?:#.*)?$`)

func parseRequirements(root, rel, name string) Manifest {
	m := Manifest{Type: "pypi", Path: relPath(root, rel, name)}
	for _, line := range readLines(filepath.Join(root, rel, name)) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") ||
			strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "--") {
			continue
		}
		if mm := reqLineRe.FindStringSubmatch(trimmed); mm != nil {
			ver := strings.TrimSpace(mm[2])
			m.Dependencies = append(m.Dependencies, Dependency{
				Name: mm[1], Version: ver, Scope: "runtime",
			})
		}
	}
	sortDeps(m.Dependencies)
	return m
}

func sortDeps(deps []Dependency) {
	for i := 1; i < len(deps); i++ {
		for j := i; j > 0 && deps[j].Name < deps[j-1].Name; j-- {
			deps[j], deps[j-1] = deps[j-1], deps[j]
		}
	}
}
