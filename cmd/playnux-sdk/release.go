package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type releaseManifest struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Version         string            `json:"version"`
	APIVersion      int               `json:"apiVersion"`
	APIMinorVersion int               `json:"apiMinorVersion"`
	Kind            string            `json:"kind"`
	Entry           string            `json:"entry"`
	Style           string            `json:"style"`
	Icon            string            `json:"icon"`
	Screens         []releaseScreen   `json:"screens"`
	PropertyTabs    []releaseTab      `json:"propertyTabs"`
	MenuActions     []json.RawMessage `json:"menuActions"`
}

type releaseScreen struct {
	Page string `json:"page"`
}

type releaseTab struct {
	Page string `json:"page"`
}

type releasePlanItem struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Version             string `json:"version"`
	Kind                string `json:"kind"`
	Tag                 string `json:"tag"`
	Archive             string `json:"archive"`
	SHA256              string `json:"sha256"`
	Signature           string `json:"signature,omitempty"`
	KeyID               string `json:"keyId,omitempty"`
	Changelog           string `json:"changelog"`
	CoreCommit          string `json:"coreCommit,omitempty"`
	CoreAPIVersion      int    `json:"coreApiVersion,omitempty"`
	CoreAPIMinorVersion int    `json:"coreApiMinorVersion,omitempty"`
	GoVersion           string `json:"goVersion,omitempty"`
	GoOS                string `json:"goOs,omitempty"`
	GoArch              string `json:"goArch,omitempty"`
	Commit              string `json:"commit,omitempty"`
	PluginSHA256        string `json:"pluginSha256,omitempty"`
	ManifestSHA256      string `json:"manifestSha256,omitempty"`
}

type releaseReport struct {
	GeneratedAt         string                 `json:"generatedAt"`
	CoreCommit          string                 `json:"coreCommit,omitempty"`
	CoreAPIVersion      int                    `json:"coreApiVersion"`
	CoreAPIMinorVersion int                    `json:"coreApiMinorVersion"`
	GoVersion           string                 `json:"goVersion,omitempty"`
	GoOS                string                 `json:"goOs,omitempty"`
	GoArch              string                 `json:"goArch,omitempty"`
	Packages            []releaseReportPackage `json:"packages"`
}

type releaseReportPackage struct {
	ID             string `json:"id"`
	Version        string `json:"version"`
	Kind           string `json:"kind"`
	Tag            string `json:"tag"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
	Archive        string `json:"archive,omitempty"`
	ArchiveSHA256  string `json:"archiveSha256,omitempty"`
	PluginSHA256   string `json:"pluginSha256,omitempty"`
	ManifestSHA256 string `json:"manifestSha256,omitempty"`
	Files          int    `json:"files,omitempty"`
}

func release(args []string) error {
	set := flag.NewFlagSet("release", flag.ContinueOnError)
	projectArg := set.String("project", ".", "path to the developer's own repository")
	coreArg := set.String("core", "", "path to Playnux/core (defaults to <project>/Playnux/core)")
	sdkSourceArg := set.String("sdk-source", "", "path to an SDK checkout to use for API compatibility (defaults to <project>/.playnux-sdk)")
	keyFile := set.String("key-file", "", "path to a base64 PKCS#8 Ed25519 private key (default: PLAYNUX_SIGNING_KEY)")
	keyID := set.String("key-id", "official-2026-2", "identifier written next to the signature")
	includeExisting := set.Bool("include-existing", false, "also package versions that already have release tags (for isolated local development only)")
	allowDirty := set.Bool("allow-dirty", false, "allow uncommitted changes in local development builds")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, err := filepath.Abs(*projectArg)
	if err != nil {
		return err
	}
	core := *coreArg
	if core == "" {
		core = filepath.Join(project, "Playnux", "core")
	}
	core, err = filepath.Abs(core)
	if err != nil {
		return err
	}
	localSDK := filepath.Join(project, sdkDirName)
	if strings.TrimSpace(*sdkSourceArg) != "" {
		localSDK, err = filepath.Abs(*sdkSourceArg)
		if err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(localSDK, "sdk.json")); err != nil {
		return fmt.Errorf("no SDK sdk.json at %s", localSDK)
	}
	apiVersion := readSDKAPIVersion(localSDK)
	apiMinorVersion := readSDKAPIMinorVersion(localSDK)
	key, err := readSigningKey(*keyFile)
	if err != nil {
		return err
	}
	if key == nil {
		fmt.Println("Warning: no signing key set (PLAYNUX_SIGNING_KEY or --key-file); packages will be unsigned.")
	}
	tags := gitTags(project)
	packages, err := findReleasePackages(project)
	if err != nil {
		return err
	}
	if len(packages) == 0 {
		fmt.Println("No plugin.json packages found.")
		return nil
	}
	if err := ensureCleanProject(project, *allowDirty); err != nil {
		return err
	}
	dist := filepath.Join(project, "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		return err
	}
	planPath := filepath.Join(dist, "release-plan.json")
	_ = os.Remove(planPath)
	plan := []releasePlanItem{}
	coreCommit, _ := runGit(core, "rev-parse", "HEAD")
	packageCommit := gitCommit(project)
	goVersion := runtime.Version()
	goOS, goArch := runtime.GOOS, runtime.GOARCH
	report := releaseReport{
		GeneratedAt:         time.Now().UTC().Format(time.RFC3339),
		CoreCommit:          coreCommit,
		CoreAPIVersion:      apiVersion,
		CoreAPIMinorVersion: apiMinorVersion,
		GoVersion:           goVersion,
		GoOS:                goOS,
		GoArch:              goArch,
		Packages:            []releaseReportPackage{},
	}
	released := 0
	skipped := 0
	fail := func(entry releaseReportPackage, err error) error {
		entry.Status = "failed"
		entry.Error = err.Error()
		report.Packages = append(report.Packages, entry)
		writeReleaseReport(dist, report)
		return err
	}
	for _, manifestPath := range packages {
		m, err := readReleaseManifest(manifestPath, apiVersion, apiMinorVersion)
		if err != nil {
			return fail(releaseReportPackage{}, err)
		}
		pkgDir := filepath.Dir(manifestPath)
		rel, _ := filepath.Rel(project, pkgDir)
		rel = filepath.ToSlash(rel)
		reportEntry := releaseReportPackage{ID: m.ID, Version: m.Version, Kind: m.Kind, Tag: m.ID + "-v" + m.Version}
		published := publishedVersions(tags, m.ID)
		if version := findString(published, m.Version); version != "" && !*includeExisting {
			fmt.Printf("Skipped %s %s: version already tagged.\n", m.ID, m.Version)
			reportEntry.Status = "skipped"
			report.Packages = append(report.Packages, reportEntry)
			skipped++
			continue
		}
		latest := latestVersion(published)
		if latest != "" && compareSemver(m.Version, latest) < 0 && !*includeExisting {
			return fail(reportEntry, fmt.Errorf("%s: local version %s is older than published %s", m.ID, m.Version, latest))
		}
		sourceManifest, err := os.ReadFile(manifestPath)
		if err != nil {
			return fail(reportEntry, err)
		}
		archiveName := fmt.Sprintf("%s-%s.zip", m.ID, m.Version)
		archivePath := filepath.Join(dist, archiveName)
		pkgReport, err := buildAndValidatePackage(project, core, pkgDir, dist, m, sourceManifest)
		if err != nil {
			return fail(reportEntry, err)
		}
		sum, err := fileSHA256(archivePath)
		if err != nil {
			return fail(reportEntry, err)
		}
		if err := os.WriteFile(archivePath+".sha256", []byte(fmt.Sprintf("%s  %s\n", sum, archiveName)), 0o644); err != nil {
			return fail(reportEntry, err)
		}
		item := releasePlanItem{
			ID:                  m.ID,
			Name:                m.Name,
			Version:             m.Version,
			Kind:                m.Kind,
			Tag:                 m.ID + "-v" + m.Version,
			Archive:             archiveName,
			SHA256:              sum,
			Changelog:           fmt.Sprintf("%s-%s.changelog.md", m.ID, m.Version),
			KeyID:               "",
			CoreCommit:          coreCommit,
			CoreAPIVersion:      apiVersion,
			CoreAPIMinorVersion: apiMinorVersion,
			GoVersion:           goVersion,
			GoOS:                goOS,
			GoArch:              goArch,
			Commit:              packageCommit,
			PluginSHA256:        pkgReport.PluginSHA256,
			ManifestSHA256:      pkgReport.ManifestSHA256,
		}
		if key != nil {
			payload := fmt.Sprintf("playnux-package-v1\n%s\n%s\n%s", m.ID, m.Version, sum)
			signature := base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(payload)))
			item.Signature = signature
			item.KeyID = *keyID
			sigData := map[string]string{
				"id":        m.ID,
				"version":   m.Version,
				"sha256":    sum,
				"signature": signature,
				"keyId":     *keyID,
			}
			data, _ := json.MarshalIndent(sigData, "", "  ")
			if err := os.WriteFile(filepath.Join(dist, fmt.Sprintf("%s-%s.signature.json", m.ID, m.Version)), append(data, '\n'), 0o644); err != nil {
				return fail(reportEntry, err)
			}
		}
		changelog := buildChangelog(project, rel, m, latest)
		if err := os.WriteFile(filepath.Join(dist, item.Changelog), []byte(changelog), 0o644); err != nil {
			return fail(reportEntry, err)
		}
		plan = append(plan, item)
		reportEntry.Status = "released"
		reportEntry.Archive = archiveName
		reportEntry.ArchiveSHA256 = pkgReport.ArchiveSHA256
		reportEntry.PluginSHA256 = pkgReport.PluginSHA256
		reportEntry.ManifestSHA256 = pkgReport.ManifestSHA256
		reportEntry.Files = len(pkgReport.Files)
		report.Packages = append(report.Packages, reportEntry)
		released++
		fmt.Printf("Released %s %s -> %s (sha256 %s, plugin %s)\n", m.ID, m.Version, archiveName, shortHash(sum), shortHash(pkgReport.PluginSHA256))
	}
	if !*allowDirty {
		if err := ensureCleanProject(project, false); err != nil {
			return fail(releaseReportPackage{ID: "project"}, fmt.Errorf("project changed during release: %w", err))
		}
		if packageCommit != "" && gitCommit(project) != packageCommit {
			return fail(releaseReportPackage{ID: "project"}, fmt.Errorf("project commit changed during release: started at %s, now %s", packageCommit, gitCommit(project)))
		}
	}
	data, _ := json.MarshalIndent(plan, "", "  ")
	if err := os.WriteFile(planPath, append(data, '\n'), 0o644); err != nil {
		return err
	}
	writeReleaseReport(dist, report)
	fmt.Printf("Release summary: %d new, %d unchanged/skipped. Plan: %s\n", released, skipped, planPath)
	if released == 0 {
		fmt.Println("No package has a new version.")
	}
	return nil
}

func writeReleaseReport(dist string, report releaseReport) {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dist, "release-report.json"), append(data, '\n'), 0o644)
}

func ensureCleanProject(project string, allowDirty bool) error {
	out, err := runGit(project, "status", "--porcelain")
	if err != nil {
		if allowDirty {
			return nil
		}
		return fmt.Errorf("release requires a clean git checkout: %w", err)
	}
	if allowDirty {
		return nil
	}
	dirty := []string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 {
			continue
		}
		path := strings.TrimSpace(line[2:])
		if idx := strings.LastIndex(path, " -> "); idx >= 0 {
			path = path[idx+4:]
		}
		path = strings.Trim(path, "\"")
		if path == "" || isGeneratedReleasePath(path) {
			continue
		}
		dirty = append(dirty, path)
	}
	if len(dirty) > 0 {
		if len(dirty) > 8 {
			dirty = append(dirty[:8], "...")
		}
		return fmt.Errorf("release requires a clean git checkout; commit or stash these changes (or pass --allow-dirty for local testing): %s", strings.Join(dirty, ", "))
	}
	return nil
}

func isGeneratedReleasePath(path string) bool {
	for _, prefix := range []string{"dist/", sdkDirName + "/", "Playnux/", ".cache/"} {
		if path == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func buildAndValidatePackage(project, core, pkgDir, dist string, m releaseManifest, sourceManifest []byte) (packageReport, error) {
	archiveName := fmt.Sprintf("%s-%s.zip", m.ID, m.Version)
	archivePath := filepath.Join(dist, archiveName)
	tmpArchive := filepath.Join(dist, "."+archiveName+".tmp")
	_ = os.Remove(tmpArchive)
	stageDir, err := os.MkdirTemp("", "playnux-release-")
	if err != nil {
		return packageReport{}, err
	}
	soPath := ""
	if m.Kind != "theme" {
		soPath, err = buildPluginPackage(project, core, pkgDir, m, stageDir)
		if err != nil {
			os.RemoveAll(stageDir)
			return packageReport{}, err
		}
	}
	if err := writePackageZip(tmpArchive, pkgDir, m, soPath); err != nil {
		os.RemoveAll(stageDir)
		_ = os.Remove(tmpArchive)
		return packageReport{}, err
	}
	os.RemoveAll(stageDir)
	report, err := validatePackageArchive(tmpArchive, sourceManifest, m)
	if err != nil {
		_ = os.Remove(tmpArchive)
		return packageReport{}, err
	}
	if err := os.Rename(tmpArchive, archivePath); err != nil {
		_ = os.Remove(tmpArchive)
		return packageReport{}, err
	}
	return report, nil
}

func findReleasePackages(project string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(project, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != project {
			rel, _ := filepath.Rel(project, path)
			first := strings.Split(filepath.ToSlash(rel), "/")[0]
			if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "dist" || first == sdkDirName || entry.Name() == "Playnux" {
				return filepath.SkipDir
			}
		}
		if !entry.IsDir() && entry.Name() == "plugin.json" {
			found = append(found, path)
		}
		return nil
	})
	sort.Strings(found)
	return found, err
}

func readReleaseManifest(file string, api, minor int) (releaseManifest, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return releaseManifest{}, err
	}
	var m releaseManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("%s: invalid JSON: %w", file, err)
	}
	if _, err := validateManifest(file, api, minor); err != nil {
		return m, err
	}
	return m, nil
}

func publishedVersions(tags []string, id string) []string {
	prefix := id + "-v"
	var versions []string
	for _, tag := range tags {
		if strings.HasPrefix(tag, prefix) {
			version := strings.TrimPrefix(tag, prefix)
			if semverPattern.MatchString(version) {
				versions = append(versions, version)
			}
		}
	}
	return versions
}

func findString(values []string, wanted string) string {
	for _, value := range values {
		if value == wanted {
			return value
		}
	}
	return ""
}

func latestVersion(versions []string) string {
	latest := ""
	for _, version := range versions {
		if latest == "" || compareSemver(version, latest) > 0 {
			latest = version
		}
	}
	return latest
}

func compareSemver(a, b string) int {
	coreA, preA := splitSemver(a)
	coreB, preB := splitSemver(b)
	partsA := semverComparable(coreA)
	partsB := semverComparable(coreB)
	for i := 0; i < len(partsA) && i < len(partsB); i++ {
		if partsA[i] < partsB[i] {
			return -1
		}
		if partsA[i] > partsB[i] {
			return 1
		}
	}
	if len(partsA) < len(partsB) {
		return -1
	}
	if len(partsA) > len(partsB) {
		return 1
	}
	if preA == preB {
		return 0
	}
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	idsA, idsB := strings.Split(preA, "."), strings.Split(preB, ".")
	for i := 0; i < len(idsA) && i < len(idsB); i++ {
		if idsA[i] == idsB[i] {
			continue
		}
		numA, errA := strconv.Atoi(idsA[i])
		numB, errB := strconv.Atoi(idsB[i])
		if errA == nil && errB == nil {
			if numA < numB {
				return -1
			}
			return 1
		}
		if errA == nil {
			return -1
		}
		if errB == nil {
			return 1
		}
		return strings.Compare(idsA[i], idsB[i])
	}
	if len(idsA) < len(idsB) {
		return -1
	}
	return 1
}

func splitSemver(version string) (core, prerelease string) {
	version = strings.SplitN(version, "+", 2)[0]
	if i := strings.Index(version, "-"); i >= 0 {
		return version[:i], version[i+1:]
	}
	return version, ""
}

func semverComparable(version string) []int {
	main := strings.SplitN(strings.SplitN(version, "+", 2)[0], "-", 2)[0]
	parts := strings.Split(main, ".")
	out := make([]int, len(parts))
	for i, part := range parts {
		value := 0
		for _, ch := range part {
			if ch >= '0' && ch <= '9' {
				value = value*10 + int(ch-'0')
			}
		}
		out[i] = value
	}
	return out
}

func buildPluginPackage(project, core, pkgDir string, m releaseManifest, stageDir string) (string, error) {
	if _, err := os.Stat(filepath.Join(core, "go.mod")); err != nil {
		return "", fmt.Errorf("Core module not found at %s", core)
	}
	moduleDir, goMod := findPackageGoMod(project, pkgDir)
	if goMod == "" {
		return "", fmt.Errorf("%s: go.mod not found for package %s", pkgDir, m.ID)
	}
	tmp, err := os.MkdirTemp("", "playnux-release-mod-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	alternate := filepath.Join(tmp, "plugin.mod")
	if err := copyFile(goMod, alternate, 0o600); err != nil {
		return "", err
	}
	if sums, err := os.ReadFile(filepath.Join(moduleDir, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(tmp, "plugin.sum"), sums, 0o600); err != nil {
			return "", err
		}
	}
	for _, edit := range [][]string{{"mod", "edit", "-dropreplace=github.com/playnux/core"}, {"mod", "edit", "-replace=github.com/playnux/core=" + core}} {
		args := append(append([]string{}, edit...), "-modfile="+alternate)
		cmd := exec.Command("go", args...)
		cmd.Dir = moduleDir
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("prepare Core replacement for %s: %s: %w", m.ID, out, err)
		}
	}
	soPath := filepath.Join(stageDir, "plugin.so")
	cmd := exec.Command("go", "build", "-trimpath", "-tags", "gtk3,production", "-buildmode=plugin", "-modfile="+alternate, "-o", soPath, ".")
	cmd.Dir = pkgDir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("build plugin %s: %w", m.ID, err)
	}
	expectedManifest, err := os.ReadFile(filepath.Join(pkgDir, "plugin.json"))
	if err != nil {
		return "", fmt.Errorf("read plugin.json for %s: %w", m.ID, err)
	}
	if err := verifyPluginBinary(moduleDir, alternate, soPath, expectedManifest); err != nil {
		return "", fmt.Errorf("%s: %w", m.ID, err)
	}
	return soPath, nil
}

func findPackageGoMod(project, pkgDir string) (dir, goMod string) {
	current := pkgDir
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current, filepath.Join(current, "go.mod")
		}
		if samePath(current, project) {
			return "", ""
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", ""
		}
		current = parent
	}
}

func writePackageZip(archivePath, pkgDir string, m releaseManifest, soPath string) error {
	files := map[string]string{}
	addFile := func(rel, source string) error {
		clean, err := safeArchiveName(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		info, err := os.Stat(source)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("package file missing: %s", rel)
		}
		files[clean] = source
		return nil
	}
	if err := addFile("plugin.json", filepath.Join(pkgDir, "plugin.json")); err != nil {
		return err
	}
	if m.Icon != "" {
		if err := addFile(m.Icon, filepath.Join(pkgDir, filepath.FromSlash(m.Icon))); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(pkgDir, "README.md")); err == nil {
		if err := addFile("README.md", filepath.Join(pkgDir, "README.md")); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("%s: README.md is required", pkgDir)
	}
	if soPath != "" {
		if err := addFile("plugin.so", soPath); err != nil {
			return err
		}
	}
	if m.Kind == "theme" {
		for _, asset := range []string{m.Entry, m.Style} {
			if asset != "" {
				if err := addFile(asset, filepath.Join(pkgDir, asset)); err != nil {
					return err
				}
			}
		}
		if err := filepath.WalkDir(pkgDir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(pkgDir, path)
			if rel == "." {
				return nil
			}
			if entry.IsDir() {
				if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "dist" || entry.Name() == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			base := entry.Name()
			if strings.HasPrefix(base, ".") || strings.HasSuffix(base, ".go") || base == "go.mod" || base == "go.sum" || base == "plugin.json" || base == "README.md" {
				return nil
			}
			return addFile(rel, path)
		}); err != nil {
			return err
		}
	} else {
		pageDirs := map[string]bool{}
		addPage := func(page string) error {
			if page == "" {
				return nil
			}
			clean, err := safeArchiveName(page)
			if err != nil {
				return err
			}
			if err := addFile(clean, filepath.Join(pkgDir, filepath.FromSlash(clean))); err != nil {
				return err
			}
			if first := strings.Split(clean, "/")[0]; strings.Contains(clean, "/") {
				pageDirs[first] = true
			}
			return nil
		}
		for _, screen := range m.Screens {
			if err := addPage(screen.Page); err != nil {
				return err
			}
		}
		for _, tab := range m.PropertyTabs {
			if err := addPage(tab.Page); err != nil {
				return err
			}
		}
		for dir := range pageDirs {
			if err := filepath.WalkDir(filepath.Join(pkgDir, dir), func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return nil
				}
				if !entry.Type().IsRegular() {
					return nil
				}
				rel, _ := filepath.Rel(pkgDir, path)
				return addFile(rel, path)
			}); err != nil {
				return err
			}
		}
	}
	// Package documentation can reference images beside README.md.
	if err := filepath.WalkDir(filepath.Join(pkgDir, "images"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".avif", ".svg":
			rel, _ := filepath.Rel(pkgDir, path)
			return addFile(rel, path)
		}
		return nil
	}); err != nil && !os.IsNotExist(err) {
		return err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	out, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	writer := zip.NewWriter(out)
	for _, name := range names {
		source := files[name]
		data, err := os.ReadFile(source)
		if err != nil {
			writer.Close()
			out.Close()
			return err
		}
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.Modified = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			writer.Close()
			out.Close()
			return err
		}
		if _, err := entry.Write(data); err != nil {
			writer.Close()
			out.Close()
			return err
		}
	}
	if err := writer.Close(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func readSigningKey(keyFile string) (ed25519.PrivateKey, error) {
	encoded := os.Getenv("PLAYNUX_SIGNING_KEY")
	if keyFile != "" {
		data, err := os.ReadFile(keyFile)
		if err != nil {
			return nil, fmt.Errorf("read signing key: %w", err)
		}
		encoded = strings.TrimSpace(string(data))
	}
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return nil, nil
	}
	if block, _ := pem.Decode([]byte(encoded)); block != nil {
		encoded = base64.StdEncoding.EncodeToString(block.Bytes)
	}
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode signing key: %w", err)
	}
	key, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("parse signing key: %w", err)
	}
	privateKey, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("signing key is not Ed25519")
	}
	return privateKey, nil
}

func gitTags(project string) []string {
	out, err := runGit(project, "tag", "--list")
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func buildChangelog(project, relDir string, m releaseManifest, previous string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("## %s %s — %s\n\n", m.ID, m.Version, time.Now().UTC().Format("2006-01-02")))
	rangeArg := "HEAD"
	if previous != "" {
		rangeArg = m.ID + "-v" + previous + "..HEAD"
	}
	paths := []string{relDir}
	if filepath.ToSlash(filepath.Dir(relDir)) == "cmd" {
		for _, category := range []string{"stores", "metadata", "misc"} {
			paths = append(paths, filepath.Join(category, m.ID))
		}
		paths = append(paths, "shared", "go.mod", "go.sum")
	}
	args := append([]string{"log", "--format=- %s", rangeArg, "--"}, paths...)
	out, err := runGit(project, args...)
	if err == nil && strings.TrimSpace(out) != "" {
		b.WriteString(strings.TrimSpace(out))
		b.WriteString("\n")
	} else {
		b.WriteString(fmt.Sprintf("- Release %s\n", m.Version))
	}
	return b.String()
}

func keygen(args []string) error {
	set := flag.NewFlagSet("keygen", flag.ContinueOnError)
	out := set.String("out", "", "file to write the base64 PKCS#8 private key (default: stdout)")
	if err := set.Parse(args); err != nil {
		return err
	}
	_, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(der)
	if *out == "" {
		fmt.Println(encoded)
		return nil
	}
	if err := os.WriteFile(*out, []byte(encoded+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Printf("Wrote release key to %s with mode 0600. Keep it out of Git and store it as a secret.\n", *out)
	return nil
}
