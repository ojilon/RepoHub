package deps

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func findManifest(manifests []Manifest, typ, path string) *Manifest {
	for i := range manifests {
		if manifests[i].Type == typ && manifests[i].Path == path {
			return &manifests[i]
		}
	}
	return nil
}

func depExists(deps []Dependency, name, version string) bool {
	for _, d := range deps {
		if d.Name == name && d.Version == version {
			return true
		}
	}
	return false
}

func TestGoMod(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", `module github.com/me/app

go 1.27.0

require (
	github.com/wailsapp/wails/v3 v3.0.0
	golang.org/x/sys v0.48.0 // indirect
)

require github.com/spf13/cobra v1.8.1
`)
	m := parseGoMod(root, "", "go.mod")
	if m.ProjectName != "github.com/me/app" {
		t.Fatalf("name = %q", m.ProjectName)
	}
	if !depExists(m.Dependencies, "github.com/wailsapp/wails/v3", "v3.0.0") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "golang.org/x/sys", "v0.48.0") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "github.com/spf13/cobra", "v1.8.1") {
		t.Fatalf("single-line require missed: %+v", m.Dependencies)
	}
	for _, d := range m.Dependencies {
		if d.Name == "golang.org/x/sys" && d.Scope != "indirect" {
			t.Fatalf("scope = %+v", d)
		}
	}
}

func TestPackageJSON(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "package.json", `{
  "name": "repohub-frontend",
  "dependencies": { "react": "^18.3.1", "react-dom": "^18.3.1" },
  "devDependencies": { "vite": "^5.4.0", "typescript": "^5.6.0" }
}`)
	m := parsePackageJSON(root, "", "package.json")
	if m.ProjectName != "repohub-frontend" {
		t.Fatalf("name = %q", m.ProjectName)
	}
	if !depExists(m.Dependencies, "react", "^18.3.1") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "vite", "^5.4.0") {
		t.Fatalf("dev deps = %+v", m.Dependencies)
	}
	for _, d := range m.Dependencies {
		if d.Name == "vite" && d.Scope != "dev" {
			t.Fatalf("scope = %+v", d)
		}
	}
}

func TestGradle(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, filepath.Join("app", "build.gradle"), `plugins {
    id 'com.android.application' version '8.2.0'
}
group = 'com.example'
dependencies {
    implementation 'androidx.core:core-ktx:1.12.0'
    testImplementation 'junit:junit:4.13.2'
    // comment should not match: implementation 'fake:fake:1.0'
}
`)
	m := parseGradle(root, "app", "build.gradle")
	if m.ProjectName != "com.example" {
		t.Fatalf("name = %q", m.ProjectName)
	}
	if !depExists(m.Dependencies, "androidx.core:core-ktx", "1.12.0") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "junit:junit", "4.13.2") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "com.android.application", "8.2.0") {
		t.Fatalf("plugin missed: %+v", m.Dependencies)
	}
	for _, d := range m.Dependencies {
		if d.Name == "androidx.core:core-ktx" && d.Scope != "implementation" {
			t.Fatalf("scope = %+v", d)
		}
	}
}

func TestGradleKts(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "build.gradle.kts", `plugins {
    id("org.jetbrains.kotlin.jvm") version "2.0.0"
}
dependencies {
    implementation("com.google.guava:guava:33.0.0-jre")
}
`)
	m := parseGradle(root, "", "build.gradle.kts")
	if !depExists(m.Dependencies, "com.google.guava:guava", "33.0.0-jre") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "org.jetbrains.kotlin.jvm", "2.0.0") {
		t.Fatalf("plugin = %+v", m.Dependencies)
	}
}

func TestCargo(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, filepath.Join("cli", "Cargo.toml"), `[package]
name = "repohub-cli"
version = "0.1.0"

[dependencies]
serde = { version = "1.0.200", features = ["derive"] }
clap = "4.5.4"

[dev-dependencies]
tempfile = "3.10.1"
`)
	m := parseCargo(root, "cli", "Cargo.toml")
	if m.ProjectName != "repohub-cli" {
		t.Fatalf("name = %q", m.ProjectName)
	}
	if !depExists(m.Dependencies, "serde", "1.0.200") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "clap", "4.5.4") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "tempfile", "3.10.1") {
		t.Fatalf("dev deps = %+v", m.Dependencies)
	}
}

func TestRequirementsTxt(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "requirements.txt", `# comment
flask==3.0.3
requests>=2.31.0
numpy
-r other.txt
`)
	m := parseRequirements(root, "", "requirements.txt")
	if !depExists(m.Dependencies, "flask", "==3.0.3") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "requests", ">=2.31.0") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	if !depExists(m.Dependencies, "numpy", "") {
		t.Fatalf("deps = %+v", m.Dependencies)
	}
	for _, d := range m.Dependencies {
		if d.Name == "other" {
			t.Fatalf("-r include should be skipped: %+v", m.Dependencies)
		}
	}
}

func TestScanFindsNestedAndSkipsJunk(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/app\n")
	writeFile(t, root, filepath.Join("web", "package.json"), `{"name":"web","dependencies":{"react":"18.0.0"}}`)
	writeFile(t, root, filepath.Join("app", "build.gradle"), `dependencies { implementation 'x:y:1.0' }`)
	writeFile(t, root, filepath.Join("node_modules", "junk", "package.json"), `{"name":"junk"}`)
	writeFile(t, root, filepath.Join("vendor", "x", "package.json"), `{"name":"vendored"}`)

	manifests, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifests) != 3 {
		t.Fatalf("manifests = %+v", manifests)
	}
	if findManifest(manifests, "gomod", "go.mod") == nil {
		t.Fatal("go.mod not found")
	}
	if findManifest(manifests, "npm", "web/package.json") == nil {
		t.Fatal("nested package.json not found")
	}
	if findManifest(manifests, "gradle", "app/build.gradle") == nil {
		t.Fatal("nested build.gradle not found")
	}
	for _, m := range manifests {
		if filepath.Base(m.Path) == "package.json" && (m.Path == "node_modules/junk/package.json" || m.Path == "vendor/x/package.json") {
			t.Fatalf("junk manifest included: %s", m.Path)
		}
	}
}
