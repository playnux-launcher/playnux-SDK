package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureManifest = `{"apiVersion":3,"apiMinorVersion":1,"id":"fixture-plugin","name":"Fixture Plugin","version":"0.2.0","kind":"utility","capabilities":["info"],"icon":"assets/icon.png","screens":[{"id":"main","title":"Fixture","page":"pages/main.html"}],"actions":[{"id":"fixture-plugin.run","type":"plugin"}]}`

func requireRealCore(t *testing.T) string {
	t.Helper()
	root, err := sdkRoot()
	if err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(filepath.Dir(root), "Playnux", "core")
	if _, err := os.Stat(filepath.Join(core, "go.mod")); err != nil {
		t.Skip("real Core checkout is not available next to the SDK")
	}
	return core
}

func fixturePluginSource(manifestVersion string) string {
	return `package main

import (
	"encoding/json"
	"os"

	pluginapi "github.com/playnux/core/plugins/api"
)

type fixturePlugin struct{ version string }

func (p fixturePlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:      pluginapi.SupportedAPIVersion,
		APIMinorVersion: pluginapi.SupportedAPIMinorVersion,
		ID:              "fixture-plugin",
		Name:            "Fixture Plugin",
		Version:         p.version,
		Kind:            pluginapi.KindUtility,
		Capabilities:    []pluginapi.Capability{pluginapi.CapabilityInfo},
		Icon:            "assets/icon.png",
		Screens:         []pluginapi.PluginScreen{{ID: "main", Title: "Fixture", Page: "pages/main.html"}},
		Actions:         []pluginapi.UIAction{{ID: "fixture-plugin.run", Type: "plugin"}},
	}
}

func NewPlugin() pluginapi.Plugin { return fixturePlugin{version: "` + manifestVersion + `"} }

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--manifest" {
		_ = json.NewEncoder(os.Stdout).Encode(NewPlugin().Manifest())
	}
}
`
}

func writeFixturePluginProject(t *testing.T, project, embeddedVersion, manifestVersion string) {
	t.Helper()
	writeTestFile(t, filepath.Join(project, "go.mod"), "module example.com/fixture\n\ngo 1.26.0\n\nrequire github.com/playnux/core v0.0.0\n\nreplace github.com/playnux/core => /does/not/exist\n")
	writeTestFile(t, filepath.Join(project, "main.go"), fixturePluginSource(embeddedVersion))
	manifest := strings.Replace(fixtureManifest, `"version":"0.2.0"`, `"version":"`+manifestVersion+`"`, 1)
	writeTestFile(t, filepath.Join(project, "plugin.json"), manifest+"\n")
	writeTestFile(t, filepath.Join(project, "README.md"), "fixture readme\n")
	writeTestFile(t, filepath.Join(project, "assets", "icon.png"), "png fixture")
	writeTestFile(t, filepath.Join(project, "pages", "main.html"), "<p>fixture</p>\n")
}

func buildFixtureSO(t *testing.T, core string) []byte {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), "module example.com/sofixture\n\ngo 1.26.0\n\nrequire github.com/playnux/core v0.0.0\n\nreplace github.com/playnux/core => "+core+"\n")
	writeTestFile(t, filepath.Join(dir, "main.go"), fixturePluginSource("0.2.0"))
	out := filepath.Join(dir, "plugin.so")
	cmd := exec.Command("go", "build", "-trimpath", "-tags", "gtk3,production", "-buildmode=plugin", "-o", out, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture plugin: %v: %s", err, output)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type testZipEntry struct {
	name string
	body []byte
	mode os.FileMode
}

func makeTestZip(t *testing.T, entries []testZipEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		mode := entry.mode
		if mode == 0 {
			mode = 0o644
		}
		header.SetMode(mode)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(entry.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func nativeManifestForTest(t *testing.T) releaseManifest {
	t.Helper()
	var m releaseManifest
	if err := json.Unmarshal([]byte(fixtureManifest), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestReleaseVerifiesBuiltPluginAndRejectsStaleManifest(t *testing.T) {
	requireGit(t)
	core := requireRealCore(t)
	project := t.TempDir()
	writeMinimalSDK(t, filepath.Join(project, sdkDirName), 3)
	writeFixturePluginProject(t, project, "0.2.0", "0.2.0")
	initGitRepo(t, project)

	if err := release([]string{"--project", project, "--core", core}); err != nil {
		t.Fatalf("valid release failed: %v", err)
	}
	dist := filepath.Join(project, "dist")
	archive := filepath.Join(dist, "fixture-plugin-0.2.0.zip")
	reader, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatalf("release did not produce a valid zip: %v", err)
	}
	names := map[string]bool{}
	for _, file := range reader.File {
		names[file.Name] = true
	}
	_ = reader.Close()
	for _, required := range []string{"plugin.json", "plugin.so", "README.md", "assets/icon.png", "pages/main.html"} {
		if !names[required] {
			t.Errorf("released zip is missing %s", required)
		}
	}
	var plan []releasePlanItem
	if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(dist, "release-plan.json"))), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan) != 1 || plan[0].PluginSHA256 == "" || plan[0].ManifestSHA256 == "" || plan[0].CoreAPIVersion != 3 {
		t.Fatalf("release plan lacks verified build metadata: %#v", plan)
	}
	var report releaseReport
	if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(dist, "release-report.json"))), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Packages) != 1 || report.Packages[0].Status != "released" || report.Packages[0].PluginSHA256 == "" {
		t.Fatalf("unexpected release report: %#v", report)
	}

	writeFixturePluginProject(t, project, "0.1.0", "0.2.1")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-m", "bump manifest without rebuilding binary")
	err = release([]string{"--project", project, "--core", core})
	if err == nil {
		t.Fatal("release accepted a .so whose Manifest() version differs from plugin.json")
	}
	for _, want := range []string{"version", "0.2.1", "0.1.0"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err.Error(), want)
		}
	}
	if _, err := os.Stat(filepath.Join(dist, "fixture-plugin-0.2.1.zip")); !os.IsNotExist(err) {
		t.Fatalf("failed release left a partial archive behind: %v", err)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatalf("failed release removed the previous valid archive: %v", err)
	}
	report = releaseReport{}
	if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(dist, "release-report.json"))), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Packages) != 1 || report.Packages[0].Status != "failed" || !strings.Contains(report.Packages[0].Error, "version") {
		t.Fatalf("release report does not record the failed comparison: %#v", report)
	}
}

func TestVerifyReleaseDetectsTamperedArchiveAndMissingPlan(t *testing.T) {
	requireGit(t)
	core := requireRealCore(t)
	project := t.TempDir()
	writeMinimalSDK(t, filepath.Join(project, sdkDirName), 3)
	writeFixturePluginProject(t, project, "0.2.0", "0.2.0")
	initGitRepo(t, project)

	if err := verifyRelease([]string{"--project", project, "--core", core}); err == nil || !strings.Contains(err.Error(), "release-plan.json") {
		t.Fatalf("missing plan error = %v", err)
	}
	if err := release([]string{"--project", project, "--core", core}); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := verifyRelease([]string{"--project", project, "--core", core}); err != nil {
		t.Fatalf("verify release: %v", err)
	}
	planPath := filepath.Join(project, "dist", "release-plan.json")
	planData, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(planData), `"goVersion"`) || !strings.Contains(string(planData), `"coreCommit"`) {
		t.Fatalf("release plan does not record the build matrix: %s", planData)
	}
	var plan []releasePlanItem
	if err := json.Unmarshal(planData, &plan); err != nil || len(plan) != 1 {
		t.Fatalf("release plan = %s (%v)", planData, err)
	}
	badPlan := append([]releasePlanItem{}, plan...)
	badPlan[0].CoreCommit = "deadbeef"
	badData, _ := json.MarshalIndent(badPlan, "", "  ")
	if err := os.WriteFile(planPath, badData, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyRelease([]string{"--project", project, "--core", core}); err == nil || !strings.Contains(err.Error(), "Core commit") {
		t.Fatalf("wrong core commit error = %v", err)
	}
	if err := os.WriteFile(planPath, planData, 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(project, "dist", "fixture-plugin-0.2.0.zip")
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, append(data, 'x'), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyRelease([]string{"--project", project, "--core", core}); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("tampered archive error = %v", err)
	}
}

func TestReleaseRequiresCleanCheckout(t *testing.T) {
	requireGit(t)
	core := requireRealCore(t)
	project := t.TempDir()
	writeMinimalSDK(t, filepath.Join(project, sdkDirName), 3)
	writeFixturePluginProject(t, project, "0.2.0", "0.2.0")
	initGitRepo(t, project)
	writeTestFile(t, filepath.Join(project, "main.go"), fixturePluginSource("0.2.0")+"\n// dirty\n")
	err := release([]string{"--project", project, "--core", core})
	if err == nil || !strings.Contains(err.Error(), "clean git checkout") {
		t.Fatalf("dirty release error = %v", err)
	}
}

func TestValidatePackageArchiveRejectsBadPackages(t *testing.T) {
	core := requireRealCore(t)
	so := buildFixtureSO(t, core)
	manifest := nativeManifestForTest(t)
	baseEntries := func() []testZipEntry {
		return []testZipEntry{
			{name: "plugin.json", body: []byte(fixtureManifest)},
			{name: "README.md", body: []byte("readme\n")},
			{name: "plugin.so", body: so},
			{name: "assets/icon.png", body: []byte("png")},
			{name: "pages/main.html", body: []byte("<p>ok</p>")},
		}
	}
	writeArchive := func(t *testing.T, entries []testZipEntry) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "package.zip")
		if err := os.WriteFile(path, makeTestZip(t, entries), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	expected := []byte(fixtureManifest)
	if path := writeArchive(t, baseEntries()); true {
		if _, err := validatePackageArchive(path, expected, manifest); err != nil {
			t.Fatalf("valid archive rejected: %v", err)
		}
	}

	cases := []struct {
		name     string
		manifest releaseManifest
		entries  []testZipEntry
		raw      []byte
		want     string
	}{
		{
			name:     "missing readme",
			manifest: manifest,
			entries:  withoutEntry(baseEntries(), "README.md"),
			want:     "README.md missing",
		},
		{
			name:     "missing declared icon",
			manifest: manifest,
			entries:  withoutEntry(baseEntries(), "assets/icon.png"),
			want:     "missing declared icon",
		},
		{
			name:     "missing declared page",
			manifest: manifest,
			entries:  withoutEntry(baseEntries(), "pages/main.html"),
			want:     "missing screen page",
		},
		{
			name:     "internal manifest version differs",
			manifest: manifest,
			entries:  withEntry(baseEntries(), "plugin.json", []byte(strings.Replace(fixtureManifest, `"version":"0.2.0"`, `"version":"0.1.0"`, 1))),
			want:     "version",
		},
		{
			name:     "unsafe path",
			manifest: manifest,
			entries:  append(baseEntries(), testZipEntry{name: "../escape.txt", body: []byte("nope")}),
			want:     "unsafe path",
		},
		{
			name:     "duplicate file",
			manifest: manifest,
			entries:  append(baseEntries(), testZipEntry{name: "README.md", body: []byte("again")}),
			want:     "duplicate file",
		},
		{
			name:     "symbolic link",
			manifest: manifest,
			entries:  append(baseEntries(), testZipEntry{name: "assets/link.png", body: []byte("icon.png"), mode: os.ModeSymlink | 0o777}),
			want:     "symbolic link",
		},
		{
			name:     "unexpected library",
			manifest: manifest,
			entries:  append(baseEntries(), testZipEntry{name: "assets/extra.so", body: []byte("nope")}),
			want:     "unexpected library",
		},
		{
			name:     "nested manifest",
			manifest: manifest,
			entries:  append(baseEntries(), testZipEntry{name: "nested/plugin.json", body: []byte("{}")}),
			want:     "nested plugin.json",
		},
		{
			name:     "missing binary",
			manifest: manifest,
			entries:  withoutEntry(baseEntries(), "plugin.so"),
			want:     "no plugin.so",
		},
		{
			name:     "not a go plugin",
			manifest: manifest,
			entries:  withEntry(baseEntries(), "plugin.so", []byte("not elf")),
			want:     "not an ELF library",
		},
		{
			name:     "theme ships code",
			manifest: releaseManifest{ID: "fixture-theme", Version: "1.0.0", Kind: "theme", Entry: "index.html"},
			entries: []testZipEntry{
				{name: "plugin.json", body: []byte(`{"apiVersion":3,"id":"fixture-theme","name":"Fixture","version":"1.0.0","kind":"theme","entry":"index.html"}`)},
				{name: "README.md", body: []byte("readme\n")},
				{name: "index.html", body: []byte("<main></main>")},
				{name: "plugin.so", body: []byte("nope")},
			},
			raw:  []byte(`{"apiVersion":3,"id":"fixture-theme","name":"Fixture","version":"1.0.0","kind":"theme","entry":"index.html"}`),
			want: "ships code",
		},
		{
			name:     "theme missing entry",
			manifest: releaseManifest{ID: "fixture-theme", Version: "1.0.0", Kind: "theme", Entry: "index.html"},
			entries: []testZipEntry{
				{name: "plugin.json", body: []byte(`{"apiVersion":3,"id":"fixture-theme","name":"Fixture","version":"1.0.0","kind":"theme","entry":"index.html"}`)},
				{name: "README.md", body: []byte("readme\n")},
			},
			raw:  []byte(`{"apiVersion":3,"id":"fixture-theme","name":"Fixture","version":"1.0.0","kind":"theme","entry":"index.html"}`),
			want: "missing declared entry",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeArchive(t, tc.entries)
			expected := tc.raw
			if expected == nil {
				expected = []byte(fixtureManifest)
			}
			_, err := validatePackageArchive(path, expected, tc.manifest)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validatePackageArchive error = %v, want substring %q", err, tc.want)
			}
		})
	}

	t.Run("corrupt zip", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bad.zip")
		if err := os.WriteFile(path, []byte("not a zip"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := validatePackageArchive(path, expected, manifest)
		if err == nil || !strings.Contains(err.Error(), "invalid zip") {
			t.Fatalf("corrupt zip error = %v", err)
		}
	})
}

func withoutEntry(entries []testZipEntry, name string) []testZipEntry {
	out := make([]testZipEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.name != name {
			out = append(out, entry)
		}
	}
	return out
}

func withEntry(entries []testZipEntry, name string, body []byte) []testZipEntry {
	out := make([]testZipEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.name == name {
			entry.body = body
		}
		out = append(out, entry)
	}
	return out
}

func TestValidateManifestRejectsMissingPagesAndBadMenu(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "README.md"), "readme\n")
	cases := []struct {
		name     string
		manifest string
		want     string
	}{
		{
			name:     "missing screen page",
			manifest: `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":1,"kind":"utility","screens":[{"id":"main","title":"Main","page":"pages/main.html"}]}`,
			want:     "screen page missing",
		},
		{
			name:     "screen without page",
			manifest: `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":1,"kind":"utility","screens":[{"id":"main","title":"Main"}]}`,
			want:     "needs an HTML page",
		},
		{
			name:     "property tab without page",
			manifest: `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":1,"kind":"utility","propertyTabs":[{"id":"tab","title":"Tab"}]}`,
			want:     "needs an HTML page",
		},
		{
			name:     "unsafe menu location",
			manifest: `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":1,"kind":"utility","menuActions":[{"id":"open","label":"Open","location":"installed_plugin","screenId":"main"}]}`,
			want:     "invalid location",
		},
		{
			name:     "menu without target",
			manifest: `{"id":"my-plugin","name":"X","version":"1.0.0","apiVersion":3,"apiMinorVersion":1,"kind":"utility","menuActions":[{"id":"open","label":"Open","location":"app"}]}`,
			want:     "needs screenId or actionId",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, "plugin.json")
			writeTestFile(t, path, tc.manifest)
			_, err := validateManifest(path, 3, 1)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validateManifest error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
