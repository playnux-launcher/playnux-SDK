package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func copyDirAll(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			first := strings.Split(filepath.ToSlash(rel), "/")[0]
			if rel != "." && (first == ".git" || first == sdkDirName || first == ".cache" || first == "dist") {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return copyFile(path, filepath.Join(dst, rel), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	gitArgs := append([]string{"-c", "core.hooksPath=", "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)
	cmd := exec.Command("git", gitArgs...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	gitIn(t, dir, "init", "-b", "main")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-m", "initial")
}

func pinnedSchema(t *testing.T) coreSchema {
	t.Helper()
	root, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	var schema coreSchema
	data, err := os.ReadFile(filepath.Join(root, "contracts", "core.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

func fakeCore(t *testing.T, api int) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "core")
	schema := pinnedSchema(t)
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module github.com/playnux/core\n\ngo 1.26.0\n")
	var b strings.Builder
	b.WriteString("package api\n\n")
	b.WriteString("const SupportedAPIVersion = ")
	b.WriteString(itoa(api))
	b.WriteString("\nconst SupportedAPIMinorVersion = ")
	b.WriteString(itoa(schema.APIMinorVersion))
	b.WriteString("\n\nconst (\n")
	writeConstants := func(prefix, typ string, values []string) {
		for i, value := range values {
			b.WriteString("\t")
			b.WriteString(prefix)
			b.WriteString(itoa(i))
			b.WriteString(" ")
			b.WriteString(typ)
			b.WriteString(" = \"")
			b.WriteString(value)
			b.WriteString("\"\n")
		}
	}
	writeConstants("Kind", "Kind", schema.Kinds)
	writeConstants("Surface", "Surface", schema.Surfaces)
	writeConstants("Capability", "Capability", schema.Capabilities)
	writeConstants("Entity", "Entity", schema.Entities)
	writeConstants("ValueType", "ValueType", schema.ValueTypes)
	b.WriteString(")\n")
	writeTestFile(t, filepath.Join(dir, "plugins", "api", "manifest.go"), b.String())
	return dir
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

func writeMinimalSDK(t *testing.T, dir string, api int) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, "sdk.json"), `{"version":"test","coreApiVersion":`+itoa(api)+`,"coreApiMinorVersion":1,"goVersion":"1.27.2","coreRef":"main"}`+"\n")
	writeTestFile(t, filepath.Join(dir, "docs", "guide.md"), "guide\n")
	writeTestFile(t, filepath.Join(dir, "Makefile"), "test:\n\t@true\n")
}

func TestValidateManifestRejectsInvalidPackages(t *testing.T) {
	base := func(t *testing.T) string {
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "README.md"), "readme\n")
		return dir
	}
	cases := []struct {
		name     string
		manifest string
		setup    func(t *testing.T, dir string)
		want     string
	}{
		{"bad id", `{"id":"Bad ID","name":"X","version":"1.0.0","apiVersion":3,"kind":"metadata"}`, nil, "invalid id"},
		{"bad version", `{"id":"my-plugin","name":"X","version":"1.0","apiVersion":3,"kind":"metadata"}`, nil, "version must be SemVer"},
		{"supported API minor zero", `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":0,"kind":"unknown"}`, nil, "invalid kind"},
		{"supported API minor one", `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":1,"kind":"unknown"}`, nil, "invalid kind"},
		{"future API minor", `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":2,"kind":"metadata"}`, nil, "supports up to 3.1"},
		{"future API major", `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":4,"apiMinorVersion":0,"kind":"metadata"}`, nil, "supports up to 3.1"},
		{"theme no asset", `{"id":"my-theme","name":"X","version":"1.0.0","apiVersion":3,"kind":"theme"}`, nil, "theme needs entry or style"},
		{"theme path escape", `{"id":"my-theme","name":"X","version":"1.0.0","apiVersion":3,"kind":"theme","style":"../x.css"}`, nil, "invalid theme asset"},
		{"theme asset missing", `{"id":"my-theme","name":"X","version":"1.0.0","apiVersion":3,"kind":"theme","style":"theme.css"}`, nil, "theme asset missing"},
		{"readme missing", `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"kind":"metadata"}`, func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "README.md")); err != nil {
				t.Fatal(err)
			}
		}, "README.md is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := base(t)
			if tc.setup != nil {
				tc.setup(t, dir)
			}
			writeTestFile(t, filepath.Join(dir, "plugin.json"), tc.manifest)
			_, err := validateManifest(filepath.Join(dir, "plugin.json"), 3, 1)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestCheckProjectReportsNewerCoreAPI(t *testing.T) {
	sdk, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	if err := checkProject(project, fakeCore(t, 3), sdk); err != nil {
		t.Fatalf("expected API 3 to pass: %v", err)
	}
	err = checkProject(project, fakeCore(t, 4), sdk)
	if err == nil || !strings.Contains(err.Error(), "Core supports plugin API 4") || !strings.Contains(err.Error(), "make sdk-update SDK_REF=main") {
		t.Fatalf("expected update message, got %v", err)
	}
}

func TestStartTransformsSDKIntoDeveloperRepo(t *testing.T) {
	root, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	copyDirAll(t, root, project)
	core := fakeCore(t, 3)
	if err := start([]string{"--project", project, "--core", core}); err != nil {
		t.Fatal(err)
	}
	localSDK := filepath.Join(project, sdkDirName)
	for _, path := range []string{
		filepath.Join(localSDK, "sdk.json"),
		filepath.Join(localSDK, "Makefile"),
		filepath.Join(localSDK, "cmd", "playnux-sdk", "main.go"),
		filepath.Join(localSDK, "contracts", "tests", "go.mod"),
		filepath.Join(localSDK, "docs", "PLUGIN-GUIDE.md"),
		filepath.Join(localSDK, "templates", "plugins", "stores", "example-store", "plugin.json"),
		filepath.Join(project, "Makefile"),
		filepath.Join(project, ".gitignore"),
		filepath.Join(project, "playnux-sdk.json"),
		filepath.Join(project, ".github", "workflows", "playnux-sdk.yml"),
		filepath.Join(project, ".github", "workflows", "release.yml"),
		filepath.Join(project, "Playnux", "core", "plugins", "api", "manifest.go"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("missing expected path %s", path)
		}
	}
	for _, path := range []string{
		filepath.Join(localSDK, sdkDirName),
		filepath.Join(localSDK, "make-start"),
		filepath.Join(project, "cmd"),
		filepath.Join(project, "contracts"),
		filepath.Join(project, "docs"),
		filepath.Join(project, "templates"),
		filepath.Join(project, "make-start"),
		filepath.Join(project, "sdk.json"),
		filepath.Join(project, "go.mod"),
		filepath.Join(project, "README.md"),
		filepath.Join(project, ".github", "workflows", "sdk-self-test.yml"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("path should not exist after start: %s", path)
		}
	}
	for _, dir := range []string{"plugins", "themes"} {
		if info, err := os.Stat(filepath.Join(project, dir)); err != nil || !info.IsDir() {
			t.Errorf("missing directory %s", dir)
		}
	}
	if got := readTestFile(t, filepath.Join(project, "Makefile")); got != readTestFile(t, filepath.Join(root, "make-start", "Makefile")) {
		t.Error("root Makefile was not replaced by make-start/Makefile")
	}
	if got := readTestFile(t, filepath.Join(project, ".gitignore")); got != readTestFile(t, filepath.Join(root, "make-start", ".gitignore")) {
		t.Error("root .gitignore was not replaced by make-start/.gitignore")
	}
	state := readInstalled(localSDK)
	if state.SDKRef != "main" || state.CoreRef != "main" {
		t.Errorf("unexpected installed state: %#v", state)
	}
	err = start([]string{"--project", project, "--core", core})
	if err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("expected already-started error, got %v", err)
	}
}

func TestStartRefusesDirtyGitAndReplacesIgnore(t *testing.T) {
	requireGit(t)
	root, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	copyDirAll(t, root, project)
	initGitRepo(t, project)
	writeTestFile(t, filepath.Join(project, "README.md"), "changed\n")
	core := fakeCore(t, 3)
	err = start([]string{"--project", project, "--core", core})
	if err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("expected dirty git error, got %v", err)
	}
	if err := start([]string{"--project", project, "--core", core, "--force"}); err != nil {
		t.Fatal(err)
	}
	out := gitIn(t, project, "check-ignore", "-v", ".playnux-sdk/sdk.json", "Playnux/core/go.mod", "dist/x", "store.so")
	if !strings.Contains(out, ".playnux-sdk/") || !strings.Contains(out, "Playnux/") {
		t.Fatalf("unexpected ignore output: %s", out)
	}
	status := gitIn(t, project, "status", "--short", "--untracked-files=all")
	if strings.Contains(status, ".playnux-sdk") || strings.Contains(status, "Playnux/") {
		t.Fatalf("ignored paths appear in git status: %s", status)
	}
	for _, tracked := range []string{"playnux-sdk.json", ".github/workflows/playnux-sdk.yml", "Makefile", ".gitignore"} {
		if !strings.Contains(status, tracked) {
			t.Errorf("expected %s in git status: %s", tracked, status)
		}
	}
}

func TestUpdateAndSyncUseLocalRemotes(t *testing.T) {
	t.Setenv("OFFLINE", "")
	requireGit(t)
	root, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	repoBase := t.TempDir()
	sdkWork := filepath.Join(repoBase, "sdk-work")
	coreWork := filepath.Join(repoBase, "core-work")
	writeMinimalSDK(t, sdkWork, 3)
	writeTestFile(t, filepath.Join(sdkWork, "docs", "guide.md"), "old guide\n")
	core := fakeCore(t, 3)
	if err := os.Rename(core, coreWork); err != nil {
		t.Fatal(err)
	}
	initGitRepo(t, sdkWork)
	initGitRepo(t, coreWork)
	sdkBare := filepath.Join(repoBase, "sdk.git")
	coreBare := filepath.Join(repoBase, "core.git")
	gitIn(t, repoBase, "clone", "--bare", sdkWork, sdkBare)
	gitIn(t, repoBase, "clone", "--bare", coreWork, coreBare)
	gitIn(t, sdkWork, "remote", "add", "origin", sdkBare)
	gitIn(t, coreWork, "remote", "add", "origin", coreBare)
	oldSDK := gitIn(t, sdkWork, "rev-parse", "HEAD")
	oldCore := gitIn(t, coreWork, "rev-parse", "HEAD")

	project := filepath.Join(repoBase, "project")
	copyDirAll(t, root, filepath.Join(project, sdkDirName))
	writeTestFile(t, filepath.Join(project, "playnux-sdk.json"), "{\n  \"sdkRef\": \"main\",\n  \"coreRef\": \"main\"\n}\n")
	writeTestFile(t, filepath.Join(project, "plugins", "my-store", "plugin.json"), `{"id":"my-store"}`)
	gitIn(t, repoBase, "clone", coreBare, filepath.Join(project, "Playnux"))
	if err := writeInstalled(filepath.Join(project, sdkDirName), installedState{SDKRef: "main", SDKCommit: oldSDK, CoreRef: "main", CoreCommit: oldCore}); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PLAYNUX_SDK_URL", sdkBare)
	t.Setenv("PLAYNUX_CORE_URL", coreBare)

	writeTestFile(t, filepath.Join(sdkWork, "docs", "guide.md"), "new guide\n")
	gitIn(t, sdkWork, "add", "-A")
	gitIn(t, sdkWork, "commit", "-m", "sdk update")
	gitIn(t, sdkWork, "push", "origin", "main")
	writeTestFile(t, filepath.Join(coreWork, "core", "marker.txt"), "core update\n")
	gitIn(t, coreWork, "add", "-A")
	gitIn(t, coreWork, "commit", "-m", "core update")
	gitIn(t, coreWork, "push", "origin", "main")

	if err := update([]string{"--project", project, "--ref", "main", "--core-ref", "main"}); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(project, sdkDirName, "docs", "guide.md")); got != "new guide\n" {
		t.Errorf("SDK copy was not updated: %q", got)
	}
	if got := readTestFile(t, filepath.Join(project, "Playnux", "core", "marker.txt")); got != "core update\n" {
		t.Errorf("Core checkout was not updated: %q", got)
	}
	if got := readTestFile(t, filepath.Join(project, "plugins", "my-store", "plugin.json")); got != `{"id":"my-store"}` {
		t.Errorf("author file changed: %q", got)
	}
	state := readInstalled(filepath.Join(project, sdkDirName))
	if state.SDKCommit != gitIn(t, sdkWork, "rev-parse", "HEAD") || state.CoreCommit != gitIn(t, coreWork, "rev-parse", "HEAD") {
		t.Errorf("installed commits were not updated: %#v", state)
	}

	if err := syncProject(project, filepath.Join(project, "Playnux", "core"), filepath.Join(root, ".."), false); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(sdkWork, "docs", "guide.md"), "synced guide\n")
	gitIn(t, sdkWork, "add", "-A")
	gitIn(t, sdkWork, "commit", "-m", "sdk sync")
	gitIn(t, sdkWork, "push", "origin", "main")
	if err := syncProject(project, filepath.Join(project, "Playnux", "core"), filepath.Join(root, ".."), false); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(project, sdkDirName, "docs", "guide.md")); got != "synced guide\n" {
		t.Errorf("sync did not update SDK copy: %q", got)
	}
	before := readTestFile(t, filepath.Join(project, sdkDirName, "docs", "guide.md"))
	if err := syncProject(project, filepath.Join(project, "Playnux", "core"), filepath.Join(root, ".."), true); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(project, sdkDirName, "docs", "guide.md")); got != before {
		t.Errorf("offline sync changed SDK copy")
	}
	t.Setenv("PLAYNUX_SDK_URL", filepath.Join(repoBase, "missing-sdk"))
	t.Setenv("PLAYNUX_CORE_URL", filepath.Join(repoBase, "missing-core"))
	if err := syncProject(project, filepath.Join(project, "Playnux", "core"), filepath.Join(root, ".."), false); err != nil {
		t.Fatalf("network failure should only warn, got %v", err)
	}
}

func TestSyncStopsWhenCoreAPINeedsNewerSDK(t *testing.T) {
	t.Setenv("OFFLINE", "")
	requireGit(t)
	root, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	repoBase := t.TempDir()
	sdkWork := filepath.Join(repoBase, "sdk-work")
	coreWork := filepath.Join(repoBase, "core-work")
	writeMinimalSDK(t, sdkWork, 3)
	core := fakeCore(t, 3)
	if err := os.Rename(core, coreWork); err != nil {
		t.Fatal(err)
	}
	initGitRepo(t, sdkWork)
	initGitRepo(t, coreWork)
	sdkBare := filepath.Join(repoBase, "sdk.git")
	coreBare := filepath.Join(repoBase, "core.git")
	gitIn(t, repoBase, "clone", "--bare", sdkWork, sdkBare)
	gitIn(t, repoBase, "clone", "--bare", coreWork, coreBare)
	gitIn(t, coreWork, "remote", "add", "origin", coreBare)

	project := filepath.Join(repoBase, "project")
	copyDirAll(t, root, filepath.Join(project, sdkDirName))
	writeTestFile(t, filepath.Join(project, "playnux-sdk.json"), "{\n  \"sdkRef\": \"main\",\n  \"coreRef\": \"main\"\n}\n")
	gitIn(t, repoBase, "clone", coreBare, filepath.Join(project, "Playnux"))
	if err := writeInstalled(filepath.Join(project, sdkDirName), installedState{SDKRef: "main", SDKCommit: gitIn(t, sdkWork, "rev-parse", "HEAD"), CoreRef: "main", CoreCommit: gitIn(t, coreWork, "rev-parse", "HEAD")}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAYNUX_SDK_URL", sdkBare)
	t.Setenv("PLAYNUX_CORE_URL", coreBare)

	if err := os.RemoveAll(filepath.Join(coreWork, "core")); err != nil {
		t.Fatal(err)
	}
	fake := fakeCore(t, 4)
	writeTestFile(t, filepath.Join(coreWork, "core", "plugins", "api", "manifest.go"), readTestFile(t, filepath.Join(fake, "plugins", "api", "manifest.go")))
	gitIn(t, coreWork, "add", "-A")
	gitIn(t, coreWork, "commit", "-m", "core API 4")
	gitIn(t, coreWork, "push", "origin", "main")

	err = syncProject(project, filepath.Join(project, "Playnux", "core"), filepath.Join(root, ".."), false)
	if err == nil || !strings.Contains(err.Error(), "plugin API 4.1") || !strings.Contains(err.Error(), "supports API 3.1") {
		t.Fatalf("expected API mismatch error, got %v", err)
	}
}

func TestTestRunsProjectModuleAndContracts(t *testing.T) {
	requireGit(t)
	root, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(filepath.Dir(root), "Playnux", "core")
	if _, err := os.Stat(filepath.Join(core, "go.mod")); err != nil {
		t.Skip("real Core checkout is not available next to the SDK")
	}
	project := t.TempDir()
	writeTestFile(t, filepath.Join(project, "plugins", "my-store", "go.mod"), "module example.com/my-store\n\ngo 1.26.0\n\nrequire github.com/playnux/core v0.0.0\n\nreplace github.com/playnux/core => /does/not/exist\n")
	writeTestFile(t, filepath.Join(project, "plugins", "my-store", "store_test.go"), `package store_test

import (
	"testing"

	api "github.com/playnux/core/plugins/api"
)

func TestCoreAvailable(t *testing.T) {
	if api.SupportedAPIVersion < 1 {
		t.Fatal("unexpected API version")
	}
}
`)
	before := readTestFile(t, filepath.Join(project, "plugins", "my-store", "go.mod"))
	if err := test([]string{"--project", project, "--core", core, "--offline"}); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(project, "plugins", "my-store", "go.mod")); got != before {
		t.Error("project go.mod was modified by the test run")
	}
}

func TestReleaseOnlyNewVersionsAndSigns(t *testing.T) {
	requireGit(t)
	project := t.TempDir()
	writeMinimalSDK(t, filepath.Join(project, sdkDirName), 3)
	themeDir := filepath.Join(project, "themes", "my-theme")
	writeTestFile(t, filepath.Join(themeDir, "plugin.json"), `{"id":"my-theme","name":"My Theme","version":"1.0.0","apiVersion":3,"kind":"theme","entry":"index.html","surface":"app"}`)
	writeTestFile(t, filepath.Join(themeDir, "README.md"), "theme readme\n")
	writeTestFile(t, filepath.Join(themeDir, "index.html"), "<main>theme</main>\n")
	initGitRepo(t, project)
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAYNUX_SIGNING_KEY", base64.StdEncoding.EncodeToString(der))

	if err := release([]string{"--project", project, "--key-id", "test-key"}); err != nil {
		t.Fatal(err)
	}
	dist := filepath.Join(project, "dist")
	archive := filepath.Join(dist, "my-theme-1.0.0.zip")
	sum := readTestFile(t, archive+".sha256")
	wantSum, err := fileSHA256(archive)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sum, wantSum+"  my-theme-1.0.0.zip") {
		t.Fatalf("unexpected sha256 file: %q", sum)
	}
	if _, err := zip.OpenReader(archive); err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	sigRaw := readTestFile(t, filepath.Join(dist, "my-theme-1.0.0.signature.json"))
	var sig map[string]string
	if err := json.Unmarshal([]byte(sigRaw), &sig); err != nil {
		t.Fatal(err)
	}
	if sig["keyId"] != "test-key" || sig["sha256"] != wantSum {
		t.Fatalf("unexpected signature metadata: %#v", sig)
	}
	signature, err := base64.StdEncoding.DecodeString(sig["signature"])
	if err != nil {
		t.Fatal(err)
	}
	payload := "playnux-package-v1\nmy-theme\n1.0.0\n" + wantSum
	if !ed25519.Verify(pub, []byte(payload), signature) {
		t.Fatal("package signature is invalid")
	}
	var plan []releasePlanItem
	if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(dist, "release-plan.json"))), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan) != 1 || plan[0].Tag != "my-theme-v1.0.0" {
		t.Fatalf("unexpected release plan: %#v", plan)
	}
	gitIn(t, project, "tag", "my-theme-v1.0.0")
	if err := release([]string{"--project", project}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(dist, "release-plan.json"))), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan) != 0 {
		t.Fatalf("tagged version must be skipped, got %#v", plan)
	}
	writeTestFile(t, filepath.Join(themeDir, "plugin.json"), `{"id":"my-theme","name":"My Theme","version":"1.0.1","apiVersion":3,"kind":"theme","entry":"index.html","surface":"app"}`)
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-m", "bump theme")
	if err := release([]string{"--project", project}); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(dist, "release-plan.json"))), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan) != 1 || plan[0].Version != "1.0.1" {
		t.Fatalf("expected only the new version, got %#v", plan)
	}
	changelog := readTestFile(t, filepath.Join(dist, "my-theme-1.0.1.changelog.md"))
	if !strings.Contains(changelog, "## my-theme 1.0.1") || !strings.Contains(changelog, "bump theme") {
		t.Fatalf("unexpected changelog: %q", changelog)
	}
}

func TestWritePackageZipIncludesManifestIcon(t *testing.T) {
	pkgDir := t.TempDir()
	writeTestFile(t, filepath.Join(pkgDir, "plugin.json"), `{"id":"my-store","name":"My Store","version":"1.0.0","apiVersion":3,"kind":"store","icon":"assets/icon.png"}`)
	writeTestFile(t, filepath.Join(pkgDir, "README.md"), "store readme\n")
	wantIcon := []byte("png fixture")
	writeTestFile(t, filepath.Join(pkgDir, "assets", "icon.png"), string(wantIcon))
	archivePath := filepath.Join(t.TempDir(), "my-store.zip")
	manifest := releaseManifest{ID: "my-store", Name: "My Store", Version: "1.0.0", APIVersion: 3, Kind: "store", Icon: "assets/icon.png"}

	if err := writePackageZip(archivePath, pkgDir, manifest, ""); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, file := range archive.File {
		if file.Name != manifest.Icon {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(wantIcon) {
			t.Fatalf("icon contents = %q, want %q", got, wantIcon)
		}
		return
	}
	t.Fatalf("package archive does not contain manifest icon %q", manifest.Icon)
}

func TestMakeModuleOverridesIncludesSDKContractModule(t *testing.T) {
	project := t.TempDir()
	sdk := filepath.Join(project, sdkDirName)
	module := filepath.Join(sdk, "contracts", "tests")
	core := filepath.Join(project, "current-core")
	writeTestFile(t, filepath.Join(module, "go.mod"), "module example.test/contracts\n\ngo 1.27.2\n\nrequire github.com/playnux/core v0.0.0\n\nreplace github.com/playnux/core => ../stale-core\n")
	writeTestFile(t, filepath.Join(core, "go.mod"), "module github.com/playnux/core\n\ngo 1.27.2\n")

	modFiles, cleanup, err := makeModuleOverrides(project, sdk, core, []string{module})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	modFile := modFiles[module]
	if modFile == "" {
		t.Fatal("SDK contract module did not receive a temporary Core replacement")
	}
	data, err := os.ReadFile(modFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "replace github.com/playnux/core => "+core) {
		t.Fatalf("temporary module does not target current Core %s:\n%s", core, data)
	}
}
