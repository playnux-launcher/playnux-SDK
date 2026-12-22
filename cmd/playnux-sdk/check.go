package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func check(args []string) error {
	set, projectArg, coreArg := projectFlags("check")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, core, sdk, err := resolveProject(*projectArg, *coreArg)
	if err != nil {
		return err
	}
	if err := checkProject(project, core, sdk); err != nil {
		return err
	}
	if samePath(project, sdk) {
		return nil
	}
	packages, err := findReleasePackages(project)
	if err != nil {
		return err
	}
	if len(packages) == 0 {
		return nil
	}
	fmt.Println("Verifying built package artifacts...")
	return verifyProjectPackages(project, core)
}

func checkProject(project, core, sdk string) error {
	coreManifest := filepath.Join(core, "plugins", "api", "manifest.go")
	if _, err := os.Stat(coreManifest); err != nil {
		return fmt.Errorf("Core source not found at %s; pass CORE_DIR=/path/to/Playnux/core", core)
	}
	var config sdkConfig
	data, err := os.ReadFile(filepath.Join(sdk, "sdk.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return fmt.Errorf("read sdk.json: %w", err)
	}
	actual, err := readCoreSchema(coreManifest)
	if err != nil {
		return err
	}
	if actual.APIVersion != config.CoreAPIVersion || actual.APIMinorVersion != config.CoreAPIMinorVersion {
		return fmt.Errorf("Core supports plugin API %d.%d, but this SDK's contract suite is API %d.%d. Update the devkit with `make sdk-update SDK_REF=main` from the project root, then run tests again", actual.APIVersion, actual.APIMinorVersion, config.CoreAPIVersion, config.CoreAPIMinorVersion)
	}
	if err := compareCoreSchema(filepath.Join(sdk, "contracts", "core.json"), actual); err != nil {
		return err
	}
	packages, err := findManifests(project, sdk)
	if err != nil {
		return err
	}
	ids := map[string]string{}
	for _, file := range packages {
		manifest, err := validateManifest(file, config.CoreAPIVersion, config.CoreAPIMinorVersion)
		if err != nil {
			return err
		}
		if prior, found := ids[manifest.ID]; found {
			return fmt.Errorf("duplicate plugin id %q in %s and %s", manifest.ID, prior, file)
		}
		ids[manifest.ID] = file
		fmt.Printf("✓ %s %s (%s)\n", manifest.ID, manifest.Version, manifest.Kind)
	}
	if len(packages) == 0 {
		fmt.Println("No plugin/theme manifests yet; Core contract checks passed.")
	} else {
		fmt.Printf("✓ checked %d plugin/theme manifests and Core API %d.%d\n", len(packages), actual.APIVersion, actual.APIMinorVersion)
	}
	return nil
}

type coreSchema struct {
	APIVersion      int      `json:"apiVersion"`
	APIMinorVersion int      `json:"apiMinorVersion"`
	Kinds           []string `json:"kinds"`
	Surfaces        []string `json:"surfaces"`
	Capabilities    []string `json:"capabilities"`
	Entities        []string `json:"entities"`
	ValueTypes      []string `json:"valueTypes"`
}

func readCoreSchema(manifestPath string) (coreSchema, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return coreSchema{}, err
	}
	source := string(data)
	api := regexp.MustCompile(`const SupportedAPIVersion\s*=\s*(\d+)`).FindStringSubmatch(source)
	if len(api) != 2 {
		return coreSchema{}, fmt.Errorf("cannot find SupportedAPIVersion in %s", manifestPath)
	}
	version := 0
	_, _ = fmt.Sscanf(api[1], "%d", &version)
	minorMatch := regexp.MustCompile(`const SupportedAPIMinorVersion\s*=\s*(\d+)`).FindStringSubmatch(source)
	if len(minorMatch) != 2 {
		return coreSchema{}, fmt.Errorf("cannot find SupportedAPIMinorVersion in %s", manifestPath)
	}
	minor := 0
	_, _ = fmt.Sscanf(minorMatch[1], "%d", &minor)
	values := func(kind string) []string {
		re := regexp.MustCompile(`(?m)^\s*\w+\s+` + regexp.QuoteMeta(kind) + `\s*=\s*"([^"]+)"`)
		matches := re.FindAllStringSubmatch(source, -1)
		out := make([]string, 0, len(matches))
		for _, match := range matches {
			out = append(out, match[1])
		}
		return out
	}
	return coreSchema{APIVersion: version, APIMinorVersion: minor, Kinds: values("Kind"), Surfaces: values("Surface"), Capabilities: values("Capability"), Entities: values("Entity"), ValueTypes: values("ValueType")}, nil
}

func compareCoreSchema(pinPath string, actual coreSchema) error {
	data, err := os.ReadFile(pinPath)
	if err != nil {
		return err
	}
	var pinned coreSchema
	if err := json.Unmarshal(data, &pinned); err != nil {
		return err
	}
	if !sameSchema(pinned, actual) {
		return errors.New("Core manifest schema changed without an SDK contract update; update the SDK contract suite before publishing an SDK release")
	}
	return nil
}

func sameSchema(a, b coreSchema) bool {
	return a.APIVersion == b.APIVersion && a.APIMinorVersion == b.APIMinorVersion && equalStrings(a.Kinds, b.Kinds) && equalStrings(a.Surfaces, b.Surfaces) && equalStrings(a.Capabilities, b.Capabilities) && equalStrings(a.Entities, b.Entities) && equalStrings(a.ValueTypes, b.ValueTypes)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type packageManifest struct {
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	Version         string               `json:"version"`
	APIVersion      int                  `json:"apiVersion"`
	APIMinorVersion int                  `json:"apiMinorVersion"`
	Kind            string               `json:"kind"`
	Capabilities    []string             `json:"capabilities"`
	Entry           string               `json:"entry"`
	Style           string               `json:"style"`
	Icon            string               `json:"icon"`
	Surface         string               `json:"surface"`
	Screens         []manifestPage       `json:"screens"`
	PropertyTabs    []manifestPage       `json:"propertyTabs"`
	MenuActions     []manifestMenuAction `json:"menuActions"`
	Actions         []manifestAction     `json:"actions"`
	Settings        []manifestSetting    `json:"settings"`
}

type manifestPage struct {
	ID         string `json:"id"`
	Page       string `json:"page"`
	GameScoped bool   `json:"gameScoped"`
}

type manifestMenuAction struct {
	ID       string `json:"id"`
	Location string `json:"location"`
	ScreenID string `json:"screenId"`
	ActionID string `json:"actionId"`
}

type manifestAction struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

type manifestSetting struct {
	Key string `json:"key"`
}

func findManifests(project, sdk string) ([]string, error) {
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

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)
var semverPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

func validateManifest(file string, api int, minor ...int) (packageManifest, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return packageManifest{}, err
	}
	var m packageManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("%s: invalid JSON: %w", file, err)
	}
	if !idPattern.MatchString(m.ID) {
		return m, fmt.Errorf("%s: invalid id", file)
	}
	if strings.TrimSpace(m.Name) == "" {
		return m, fmt.Errorf("%s: name is required", file)
	}
	if !semverPattern.MatchString(m.Version) {
		return m, fmt.Errorf("%s: version must be SemVer", file)
	}
	maxMinor := 0
	if len(minor) > 0 {
		maxMinor = minor[0]
	}
	if m.APIVersion != api || m.APIMinorVersion < 0 || m.APIMinorVersion > maxMinor {
		return m, fmt.Errorf("%s: plugin requires API %d.%d, but this SDK supports up to %d.%d", file, m.APIVersion, m.APIMinorVersion, api, maxMinor)
	}
	allowedKinds := map[string]bool{"store": true, "metadata": true, "compatibility": true, "utility": true, "theme": true}
	if !allowedKinds[m.Kind] {
		return m, fmt.Errorf("%s: invalid kind %q", file, m.Kind)
	}
	root := filepath.Dir(file)
	if m.Icon != "" {
		if filepath.IsAbs(m.Icon) || strings.Contains(filepath.Clean(m.Icon), "..") {
			return m, fmt.Errorf("%s: invalid plugin icon %q", file, m.Icon)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(m.Icon))); err != nil {
			return m, fmt.Errorf("%s: plugin icon missing: %s", file, m.Icon)
		}
	}
	for _, screen := range m.Screens {
		if strings.TrimSpace(screen.Page) == "" {
			return m, fmt.Errorf("%s: screen %q needs an HTML page", file, screen.ID)
		}
		if filepath.IsAbs(screen.Page) || !filepath.IsLocal(filepath.FromSlash(screen.Page)) || strings.Contains(filepath.ToSlash(filepath.Clean(screen.Page)), "..") {
			return m, fmt.Errorf("%s: invalid screen page %q", file, screen.Page)
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(screen.Page))); err != nil || !info.Mode().IsRegular() {
			return m, fmt.Errorf("%s: screen page missing: %s", file, screen.Page)
		}
	}
	for _, tab := range m.PropertyTabs {
		if strings.TrimSpace(tab.Page) == "" {
			return m, fmt.Errorf("%s: property tab %q needs an HTML page", file, tab.ID)
		}
		if filepath.IsAbs(tab.Page) || !filepath.IsLocal(filepath.FromSlash(tab.Page)) || strings.Contains(filepath.ToSlash(filepath.Clean(tab.Page)), "..") {
			return m, fmt.Errorf("%s: invalid property tab page %q", file, tab.Page)
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(tab.Page))); err != nil || !info.Mode().IsRegular() {
			return m, fmt.Errorf("%s: property tab page missing: %s", file, tab.Page)
		}
	}
	for _, menu := range m.MenuActions {
		if menu.Location != "app" && menu.Location != "game" {
			return m, fmt.Errorf("%s: menu action %q has invalid location %q", file, menu.ID, menu.Location)
		}
		if menu.ScreenID == "" && menu.ActionID == "" {
			return m, fmt.Errorf("%s: menu action %q needs screenId or actionId", file, menu.ID)
		}
	}
	if m.Kind == "theme" {
		if m.Entry == "" && m.Style == "" {
			return m, fmt.Errorf("%s: theme needs entry or style", file)
		}
		for _, asset := range []string{m.Entry, m.Style} {
			if asset == "" {
				continue
			}
			if filepath.IsAbs(asset) || strings.Contains(filepath.Clean(asset), "..") {
				return m, fmt.Errorf("%s: invalid theme asset %q", file, asset)
			}
			if _, err := os.Stat(filepath.Join(root, asset)); err != nil {
				return m, fmt.Errorf("%s: theme asset missing: %s", file, asset)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(root, "README.md")); err != nil {
		return m, fmt.Errorf("%s: README.md is required for the package long description", file)
	}
	return m, nil
}
