package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	maxPackageArchiveSize   = 128 << 20
	maxPackageExtractedSize = 128 << 20
)

type packageReport struct {
	ArchiveSHA256  string   `json:"archiveSha256,omitempty"`
	PluginSHA256   string   `json:"pluginSha256,omitempty"`
	ManifestSHA256 string   `json:"manifestSha256,omitempty"`
	Files          []string `json:"files,omitempty"`
	TotalBytes     uint64   `json:"totalBytes,omitempty"`
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func shortHash(hash string) string {
	if hash == "" {
		return "-"
	}
	if len(hash) > 12 {
		return hash[:12]
	}
	return hash
}

func safeArchiveName(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, '\\') || strings.ContainsRune(name, ':') {
		return "", fmt.Errorf("unsafe path in archive: %q", name)
	}
	if strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("unsafe path in archive: %q", name)
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(name)))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(filepath.FromSlash(name)) {
		return "", fmt.Errorf("unsafe path in archive: %q", name)
	}
	return clean, nil
}

// validatePackageArchive verifies the final ZIP before release: safe paths,
// no duplicates or links, declared assets present, internal plugin.json equal
// to the source manifest, and a Go plugin binary for native packages.
func validatePackageArchive(archivePath string, expectedManifest []byte, m releaseManifest) (packageReport, error) {
	info, err := os.Stat(archivePath)
	if err != nil {
		return packageReport{}, err
	}
	if info.Size() > maxPackageArchiveSize {
		return packageReport{}, fmt.Errorf("%s: package exceeds %d bytes", archivePath, maxPackageArchiveSize)
	}
	archiveBytes, err := os.ReadFile(archivePath)
	if err != nil {
		return packageReport{}, err
	}
	report := packageReport{ArchiveSHA256: sha256Hex(archiveBytes)}
	reader, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		return report, fmt.Errorf("invalid zip %s: %w", archivePath, err)
	}
	seen := map[string]bool{}
	contents := map[string][]byte{}
	var total uint64
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			trimmed := strings.TrimSuffix(file.Name, "/")
			if trimmed != "" {
				if _, err := safeArchiveName(trimmed); err != nil {
					return report, fmt.Errorf("%s: %w", archivePath, err)
				}
			}
			continue
		}
		clean, err := safeArchiveName(file.Name)
		if err != nil {
			return report, fmt.Errorf("%s: %w", archivePath, err)
		}
		if seen[clean] {
			return report, fmt.Errorf("%s: duplicate file in archive: %q", archivePath, file.Name)
		}
		seen[clean] = true
		mode := file.Mode()
		if mode&os.ModeSymlink != 0 {
			return report, fmt.Errorf("%s: symbolic link in archive: %q", archivePath, file.Name)
		}
		if mode&os.ModeType != 0 {
			return report, fmt.Errorf("%s: unsupported file type in archive: %q", archivePath, file.Name)
		}
		if clean != "plugin.json" && strings.EqualFold(filepath.Base(clean), "plugin.json") {
			return report, fmt.Errorf("%s: unexpected nested plugin.json: %q", archivePath, file.Name)
		}
		if strings.EqualFold(filepath.Ext(clean), ".so") {
			if m.Kind == "theme" {
				return report, fmt.Errorf("%s: theme %s ships code: %q", archivePath, m.ID, file.Name)
			}
			if clean != "plugin.so" {
				return report, fmt.Errorf("%s: unexpected library in archive: %q", archivePath, file.Name)
			}
		}
		if file.UncompressedSize64 > maxPackageExtractedSize || total+file.UncompressedSize64 > maxPackageExtractedSize {
			return report, fmt.Errorf("%s: extracted content exceeds %d bytes", archivePath, maxPackageExtractedSize)
		}
		source, err := file.Open()
		if err != nil {
			return report, fmt.Errorf("%s: open %q: %w", archivePath, file.Name, err)
		}
		data, err := io.ReadAll(io.LimitReader(source, int64(file.UncompressedSize64)+1))
		_ = source.Close()
		if err != nil {
			return report, fmt.Errorf("%s: read %q: %w", archivePath, file.Name, err)
		}
		if uint64(len(data)) != file.UncompressedSize64 {
			return report, fmt.Errorf("%s: size declared in the zip does not match for %q", archivePath, file.Name)
		}
		total += uint64(len(data))
		contents[clean] = data
		report.Files = append(report.Files, clean)
	}
	sort.Strings(report.Files)
	report.TotalBytes = total

	internalManifest, ok := contents["plugin.json"]
	if !ok {
		return report, fmt.Errorf("%s: plugin.json missing", archivePath)
	}
	report.ManifestSHA256 = sha256Hex(internalManifest)
	if _, ok := contents["README.md"]; !ok {
		return report, fmt.Errorf("%s: README.md missing", archivePath)
	}
	if err := compareManifestJSON(expectedManifest, internalManifest, "plugin.json in archive"); err != nil {
		return report, fmt.Errorf("%s: %w", archivePath, err)
	}
	if m.Kind == "theme" {
		for _, asset := range []struct{ label, name string }{
			{"entry", m.Entry},
			{"style", m.Style},
			{"icon", m.Icon},
		} {
			if asset.name == "" {
				continue
			}
			if _, ok := contents[asset.name]; !ok {
				return report, fmt.Errorf("%s: theme %s is missing declared %s %s", archivePath, m.ID, asset.label, asset.name)
			}
		}
		return report, nil
	}
	soData, ok := contents["plugin.so"]
	if !ok {
		return report, fmt.Errorf("%s: package for %s has no plugin.so", archivePath, m.ID)
	}
	if err := validateGoPluginBinary(soData, m.ID); err != nil {
		return report, err
	}
	report.PluginSHA256 = sha256Hex(soData)
	if m.Icon != "" {
		if _, ok := contents[m.Icon]; !ok {
			return report, fmt.Errorf("%s: package for %s is missing declared icon %s", archivePath, m.ID, m.Icon)
		}
	}
	for _, screen := range m.Screens {
		if screen.Page == "" {
			continue
		}
		if _, ok := contents[screen.Page]; !ok {
			return report, fmt.Errorf("%s: package for %s is missing screen page %s", archivePath, m.ID, screen.Page)
		}
	}
	for _, tab := range m.PropertyTabs {
		if tab.Page == "" {
			continue
		}
		if _, ok := contents[tab.Page]; !ok {
			return report, fmt.Errorf("%s: package for %s is missing property tab page %s", archivePath, m.ID, tab.Page)
		}
	}
	return report, nil
}

func validateGoPluginBinary(data []byte, id string) error {
	file, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("plugin %s: plugin.so is not an ELF library: %w", id, err)
	}
	defer file.Close()
	if file.Type != elf.ET_DYN {
		return fmt.Errorf("plugin %s: plugin.so is not a shared library (ELF type %s)", id, file.Type)
	}
	if file.Section(".go.module") == nil {
		return fmt.Errorf("plugin %s: plugin.so is not a Go plugin (missing .go.module)", id)
	}
	return nil
}

// compareManifestJSON compares the external plugin.json with the manifest
// returned by Manifest() (or the plugin.json inside an archive). Lists such as
// actions are compared as sets because their order is not part of the contract.
func compareManifestJSON(expected, actual []byte, actualLabel string) error {
	var want, got map[string]any
	if err := json.Unmarshal(expected, &want); err != nil {
		return fmt.Errorf("invalid plugin.json: %w", err)
	}
	if err := json.Unmarshal(actual, &got); err != nil {
		return fmt.Errorf("invalid %s JSON: %w", actualLabel, err)
	}
	scalars := []string{"apiVersion", "apiMinorVersion", "id", "name", "version", "description", "icon", "kind", "entry", "style", "surface"}
	for _, key := range scalars {
		w, wok := want[key]
		g, gok := got[key]
		if !wok {
			w = zeroManifestValue(key)
		}
		if !gok {
			g = zeroManifestValue(key)
		}
		if !equalJSONValue(w, g) {
			return fmt.Errorf("manifest mismatch: %s: plugin.json declares %s, %s declares %s", key, formatManifestValue(w), actualLabel, formatManifestValue(g))
		}
	}
	listKeys := []string{"capabilities", "settings", "actions", "screens", "propertyTabs", "menuActions", "slots", "fields"}
	for _, key := range listKeys {
		wantList, err := canonicalList(want[key])
		if err != nil {
			return fmt.Errorf("plugin.json field %s: %w", key, err)
		}
		gotList, err := canonicalList(got[key])
		if err != nil {
			return fmt.Errorf("%s field %s: %w", actualLabel, key, err)
		}
		if !equalStrings(wantList, gotList) {
			return fmt.Errorf("manifest mismatch: %s: plugin.json declares %s, %s declares %s", key, formatCanonicalList(wantList), actualLabel, formatCanonicalList(gotList))
		}
	}
	wantTranslations, err := canonicalMapValue(want["translations"])
	if err != nil {
		return fmt.Errorf("plugin.json field translations: %w", err)
	}
	gotTranslations, err := canonicalMapValue(got["translations"])
	if err != nil {
		return fmt.Errorf("%s field translations: %w", actualLabel, err)
	}
	if wantTranslations != gotTranslations {
		return fmt.Errorf("manifest mismatch: translations differ between plugin.json and %s", actualLabel)
	}
	return nil
}

func zeroManifestValue(key string) any {
	switch key {
	case "apiVersion", "apiMinorVersion":
		return float64(0)
	default:
		return ""
	}
}

func equalJSONValue(a, b any) bool {
	left, errA := json.Marshal(a)
	right, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(left, right)
}

func formatManifestValue(value any) string {
	switch v := value.(type) {
	case string:
		return fmt.Sprintf("%q", v)
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(data)
	}
}

func canonicalList(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("expected a list, got %T", value)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		data, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		out = append(out, string(data))
	}
	sort.Strings(out)
	return out, nil
}

func formatCanonicalList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	trimmed := make([]string, 0, len(items))
	for _, item := range items {
		if len(item) > 160 {
			item = item[:157] + "..."
		}
		trimmed = append(trimmed, item)
	}
	return "[" + strings.Join(trimmed, ", ") + "]"
}

func canonicalMapValue(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	if _, ok := value.(map[string]any); !ok {
		return "", fmt.Errorf("expected an object, got %T", value)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

const manifestVerifierSource = `package main

import (
	"encoding/json"
	"fmt"
	"os"
	"plugin"

	pluginapi "github.com/playnux/core/plugins/api"
)

func main() {
	opened, err := plugin.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "open error:", err)
		os.Exit(1)
	}
	var manifest pluginapi.Manifest
	if symbol, err := opened.Lookup("NewPlugin"); err == nil {
		factory, ok := symbol.(func() pluginapi.Plugin)
		if !ok {
			fmt.Fprintf(os.Stderr, "NewPlugin has type %T, expected func() pluginapi.Plugin\n", symbol)
			os.Exit(1)
		}
		manifest = factory().Manifest()
	} else if symbol, err := opened.Lookup("Plugin"); err == nil {
		switch value := symbol.(type) {
		case pluginapi.Plugin:
			manifest = value.Manifest()
		case *pluginapi.Plugin:
			if value == nil || *value == nil {
				fmt.Fprintln(os.Stderr, "Plugin is nil")
				os.Exit(1)
			}
			manifest = (*value).Manifest()
		default:
			fmt.Fprintf(os.Stderr, "Plugin has type %T, expected pluginapi.Plugin\n", symbol)
			os.Exit(1)
		}
	} else {
		fmt.Fprintln(os.Stderr, "plugin does not export NewPlugin or Plugin")
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(manifest); err != nil {
		fmt.Fprintln(os.Stderr, "encode manifest:", err)
		os.Exit(1)
	}
}
`

// verifyPluginBinary builds a tiny helper with the same module configuration
// and build flags as the plugin, opens the built .so, calls Manifest() and
// compares it with plugin.json. This catches stale embedded versions before
// packaging without relying on a differently built helper.
func verifyPluginBinary(moduleDir, modFile, soPath string, expectedManifest []byte) error {
	sourceDir, err := os.MkdirTemp(moduleDir, "playnux_verify_")
	if err != nil {
		return fmt.Errorf("create manifest verifier folder: %w", err)
	}
	defer os.RemoveAll(sourceDir)
	if err := os.WriteFile(filepath.Join(sourceDir, "main.go"), []byte(manifestVerifierSource), 0o600); err != nil {
		return fmt.Errorf("write manifest verifier: %w", err)
	}
	binDir, err := os.MkdirTemp("", "playnux-verify-bin-")
	if err != nil {
		return fmt.Errorf("create manifest verifier output folder: %w", err)
	}
	defer os.RemoveAll(binDir)
	bin := filepath.Join(binDir, "verify-manifest")
	args := []string{"build", "-trimpath", "-tags", "gtk3,production"}
	if modFile != "" {
		args = append(args, "-modfile="+modFile)
	}
	args = append(args, "-o", bin, "./"+filepath.Base(sourceDir))
	cmd := exec.Command("go", args...)
	cmd.Dir = moduleDir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build manifest verifier: %s: %w", strings.TrimSpace(string(out)), err)
	}
	run := exec.Command(bin, soPath)
	var stdout, stderr bytes.Buffer
	run.Stdout, run.Stderr = &stdout, &stderr
	if err := run.Run(); err != nil {
		return fmt.Errorf("load plugin binary to verify Manifest(): %s: %w", strings.TrimSpace(stderr.String()), err)
	}
	return compareManifestJSON(expectedManifest, stdout.Bytes(), "Manifest()")
}

type builtPluginBinary struct {
	ID               string
	SOPath           string
	ExpectedManifest []byte
}

const multiManifestVerifierSource = `package main

import (
	"encoding/json"
	"fmt"
	"os"
	"plugin"

	pluginapi "github.com/playnux/core/plugins/api"
)

type result struct {
	Path     string               ` + "`json:\"path\"`" + `
	Manifest pluginapi.Manifest ` + "`json:\"manifest\"`" + `
}

func manifestFor(path string) (manifest pluginapi.Manifest, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panicked while loading: %v", recovered)
		}
	}()
	opened, err := plugin.Open(path)
	if err != nil {
		return manifest, fmt.Errorf("open error: %w", err)
	}
	if symbol, err := opened.Lookup("NewPlugin"); err == nil {
		factory, ok := symbol.(func() pluginapi.Plugin)
		if !ok {
			return manifest, fmt.Errorf("NewPlugin has type %T, expected func() pluginapi.Plugin", symbol)
		}
		return factory().Manifest(), nil
	} else if symbol, err := opened.Lookup("Plugin"); err == nil {
		switch value := symbol.(type) {
		case pluginapi.Plugin:
			return value.Manifest(), nil
		case *pluginapi.Plugin:
			if value == nil || *value == nil {
				return manifest, fmt.Errorf("Plugin is nil")
			}
			return (*value).Manifest(), nil
		default:
			return manifest, fmt.Errorf("Plugin has type %T, expected pluginapi.Plugin", symbol)
		}
	}
	return manifest, fmt.Errorf("plugin does not export NewPlugin or Plugin")
}

func main() {
	results := make([]result, 0, len(os.Args)-1)
	for _, path := range os.Args[1:] {
		manifest, err := manifestFor(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, path+": "+err.Error())
			os.Exit(1)
		}
		results = append(results, result{Path: path, Manifest: manifest})
	}
	if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
		fmt.Fprintln(os.Stderr, "encode manifests:", err)
		os.Exit(1)
	}
}
`

// verifyPluginsTogether opens every built plugin binary in one helper process.
// Go deduplicates packages by import path across loaded plugins, so this
// catches shared mutable/embedded state where one plugin changes the Manifest()
// reported by another (for example a shared version table).
func verifyPluginsTogether(core string, binaries []builtPluginBinary) error {
	if len(binaries) == 0 {
		return nil
	}
	moduleDir, err := os.MkdirTemp("", "playnux-verify-together-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(moduleDir)
	absCore, err := filepath.Abs(core)
	if err != nil {
		return err
	}
	goMod := fmt.Sprintf("module playnux-verify-together\n\ngo 1.21\n\nrequire github.com/playnux/core v0.0.0\n\nreplace github.com/playnux/core => %s\n", absCore)
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte(goMod), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "main.go"), []byte(multiManifestVerifierSource), 0o600); err != nil {
		return err
	}
	bin := filepath.Join(moduleDir, "verify-together")
	build := exec.Command("go", "build", "-trimpath", "-tags", "gtk3,production", "-o", bin, ".")
	build.Dir = moduleDir
	build.Env = append(os.Environ(), "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build multi-plugin manifest verifier: %s: %w", strings.TrimSpace(string(out)), err)
	}
	paths := make([]string, 0, len(binaries))
	byPath := make(map[string]builtPluginBinary, len(binaries))
	for _, item := range binaries {
		paths = append(paths, item.SOPath)
		byPath[item.SOPath] = item
	}
	run := exec.Command(bin, paths...)
	var stdout, stderr bytes.Buffer
	run.Stdout, run.Stderr = &stdout, &stderr
	if err := run.Run(); err != nil {
		return fmt.Errorf("load plugin binaries together to verify Manifest(): %s: %w", strings.TrimSpace(stderr.String()), err)
	}
	var results []struct {
		Path     string          `json:"path"`
		Manifest json.RawMessage `json:"manifest"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		return fmt.Errorf("parse multi-plugin verifier output: %w", err)
	}
	if len(results) != len(binaries) {
		return fmt.Errorf("multi-plugin verifier returned %d manifests, expected %d", len(results), len(binaries))
	}
	for _, result := range results {
		item, ok := byPath[result.Path]
		if !ok {
			return fmt.Errorf("multi-plugin verifier returned an unknown binary %s", result.Path)
		}
		if err := compareManifestJSON(item.ExpectedManifest, result.Manifest, "Manifest() of "+item.ID+" loaded together with the other plugins"); err != nil {
			return err
		}
	}
	fmt.Printf("✓ verified %d plugin binaries loaded together in one process\n", len(binaries))
	return nil
}

func verify(args []string) error {
	set, projectArg, coreArg := projectFlags("verify")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, core, sdk, err := resolveProject(*projectArg, *coreArg)
	if err != nil {
		return err
	}
	if samePath(project, sdk) {
		return fmt.Errorf("verify requires a developer project with packages; pass --project /path/to/project")
	}
	if err := checkProject(project, core, sdk); err != nil {
		return err
	}
	return verifyProjectPackages(project, core)
}

// verifyProjectPackages builds every package in a temporary folder and
// validates the final ZIP against plugin.json and Manifest().
func verifyProjectPackages(project, core string) error {
	apiVersion := readCoreAPI(core)
	apiMinorVersion := readCoreAPIMinorVersion(core)
	if apiVersion == 0 {
		return fmt.Errorf("Core source not found at %s; pass CORE_DIR=/path/to/Playnux/core", core)
	}
	packages, err := findReleasePackages(project)
	if err != nil {
		return err
	}
	if len(packages) == 0 {
		fmt.Println("No packages to verify.")
		return nil
	}
	built := []builtPluginBinary{}
	for _, manifestPath := range packages {
		m, err := readReleaseManifest(manifestPath, apiVersion, apiMinorVersion)
		if err != nil {
			return err
		}
		pkgDir := filepath.Dir(manifestPath)
		expectedManifest, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		stage, err := os.MkdirTemp("", "playnux-verify-stage-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
		zipPath := filepath.Join(stage, "package.zip")
		soPath := ""
		if m.Kind != "theme" {
			soPath, err = buildPluginPackage(project, core, pkgDir, m, stage)
			if err != nil {
				return err
			}
		}
		if err := writePackageZip(zipPath, pkgDir, m, soPath); err != nil {
			return fmt.Errorf("%s: %w", m.ID, err)
		}
		report, err := validatePackageArchive(zipPath, expectedManifest, m)
		if err != nil {
			return err
		}
		if m.Kind != "theme" {
			built = append(built, builtPluginBinary{ID: m.ID, SOPath: soPath, ExpectedManifest: expectedManifest})
		}
		fmt.Printf("✓ verified %s %s (%s): %d files, zip %s, plugin %s\n", m.ID, m.Version, m.Kind, len(report.Files), shortHash(report.ArchiveSHA256), shortHash(report.PluginSHA256))
	}
	return verifyPluginsTogether(core, built)
}

// verifyRelease audits the archives written by `release` from disk before
// publication: plan hashes, source manifest and internal zip manifest/binary
// hashes must all still match.
func verifyRelease(args []string) error {
	set, projectArg, coreArg := projectFlags("verify-release")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, core, _, err := resolveProject(*projectArg, *coreArg)
	if err != nil {
		return err
	}
	apiVersion := readCoreAPI(core)
	apiMinorVersion := readCoreAPIMinorVersion(core)
	if apiVersion == 0 {
		return fmt.Errorf("Core source not found at %s; pass CORE_DIR=/path/to/Playnux/core", core)
	}
	coreCommit, _ := runGit(core, "rev-parse", "HEAD")
	dist := filepath.Join(project, "dist")
	planData, err := os.ReadFile(filepath.Join(dist, "release-plan.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no dist/release-plan.json; run make release first")
		}
		return err
	}
	var plan []releasePlanItem
	if err := json.Unmarshal(planData, &plan); err != nil {
		return fmt.Errorf("invalid dist/release-plan.json: %w", err)
	}
	if len(plan) == 0 {
		fmt.Println("No new packages to verify.")
		return nil
	}
	packages, err := findReleasePackages(project)
	if err != nil {
		return err
	}
	manifestByID := make(map[string]string, len(packages))
	for _, manifestPath := range packages {
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		var header struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(data, &header); err != nil {
			return fmt.Errorf("%s: invalid JSON: %w", manifestPath, err)
		}
		manifestByID[header.ID] = manifestPath
	}
	previewDir, err := os.MkdirTemp("", "playnux-verify-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(previewDir)
	built := []builtPluginBinary{}
	for _, item := range plan {
		manifestPath, ok := manifestByID[item.ID]
		if !ok {
			return fmt.Errorf("release plan package %s is no longer present in the project", item.ID)
		}
		m, err := readReleaseManifest(manifestPath, apiVersion, apiMinorVersion)
		if err != nil {
			return err
		}
		if m.ID != item.ID || m.Version != item.Version {
			return fmt.Errorf("release plan %s %s does not match source manifest %s %s", item.ID, item.Version, m.ID, m.Version)
		}
		if item.CoreCommit != "" && coreCommit != "" && item.CoreCommit != coreCommit {
			return fmt.Errorf("%s %s: built against Core commit %s, current Core is %s", item.ID, item.Version, item.CoreCommit, coreCommit)
		}
		if item.CoreAPIVersion != 0 && (item.CoreAPIVersion != apiVersion || item.CoreAPIMinorVersion != apiMinorVersion) {
			return fmt.Errorf("%s %s: built against API %d.%d, current Core API is %d.%d", item.ID, item.Version, item.CoreAPIVersion, item.CoreAPIMinorVersion, apiVersion, apiMinorVersion)
		}
		if item.GoVersion != "" && item.GoVersion != runtime.Version() {
			return fmt.Errorf("%s %s: built with %s, current toolchain is %s", item.ID, item.Version, item.GoVersion, runtime.Version())
		}
		if item.GoOS != "" && (item.GoOS != runtime.GOOS || item.GoArch != runtime.GOARCH) {
			return fmt.Errorf("%s %s: built for %s/%s, current platform is %s/%s", item.ID, item.Version, item.GoOS, item.GoArch, runtime.GOOS, runtime.GOARCH)
		}
		if _, err := safeArchiveName(item.Archive); err != nil || filepath.Base(item.Archive) != item.Archive {
			return fmt.Errorf("%s: unsafe release archive name %q", item.ID, item.Archive)
		}
		expectedManifest, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		archivePath := filepath.Join(dist, item.Archive)
		data, err := os.ReadFile(archivePath)
		if err != nil {
			return fmt.Errorf("%s %s: read release archive: %w", item.ID, item.Version, err)
		}
		actual := sha256Hex(data)
		if !strings.EqualFold(actual, item.SHA256) {
			return fmt.Errorf("%s %s: archive sha256 mismatch: plan %s, file %s", item.ID, item.Version, item.SHA256, actual)
		}
		report, err := validatePackageArchive(archivePath, expectedManifest, m)
		if err != nil {
			return err
		}
		if item.PluginSHA256 != "" && report.PluginSHA256 != item.PluginSHA256 {
			return fmt.Errorf("%s %s: plugin sha256 mismatch: plan %s, archive %s", item.ID, item.Version, item.PluginSHA256, report.PluginSHA256)
		}
		if item.ManifestSHA256 != "" && report.ManifestSHA256 != item.ManifestSHA256 {
			return fmt.Errorf("%s %s: manifest sha256 mismatch: plan %s, archive %s", item.ID, item.Version, item.ManifestSHA256, report.ManifestSHA256)
		}
		if m.Kind != "theme" {
			soData, err := extractArchiveFile(archivePath, "plugin.so")
			if err != nil {
				return fmt.Errorf("%s %s: %w", item.ID, item.Version, err)
			}
			soPath := filepath.Join(previewDir, item.ID+".so")
			if err := os.WriteFile(soPath, soData, 0o700); err != nil {
				return err
			}
			built = append(built, builtPluginBinary{ID: item.ID, SOPath: soPath, ExpectedManifest: expectedManifest})
		}
		fmt.Printf("✓ release archive %s %s: %d files, zip %s, plugin %s\n", item.ID, item.Version, len(report.Files), shortHash(report.ArchiveSHA256), shortHash(report.PluginSHA256))
	}
	return verifyPluginsTogether(core, built)
}

func extractArchiveFile(archivePath, name string) ([]byte, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open archive %s: %w", archivePath, err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		source, err := file.Open()
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(io.LimitReader(source, maxPackageExtractedSize+1))
		_ = source.Close()
		if readErr != nil {
			return nil, readErr
		}
		return data, nil
	}
	return nil, fmt.Errorf("%s missing in archive", name)
}
