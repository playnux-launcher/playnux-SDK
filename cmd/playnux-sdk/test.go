package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func test(args []string) error {
	set, projectArg, coreArg := projectFlags("test")
	offline := set.Bool("offline", false, "skip the SDK/Core update check")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, core, sdk, err := resolveProject(*projectArg, *coreArg)
	if err != nil {
		return err
	}
	if err := syncProject(project, core, sdk, *offline); err != nil {
		return err
	}
	if err := checkProject(project, core, sdk); err != nil {
		return err
	}
	modules, err := findGoModules(project, sdk)
	if err != nil {
		return err
	}
	contractModule := filepath.Join(sdk, "contracts", "tests")
	if !containsPath(modules, contractModule) {
		modules = append(modules, contractModule)
	}
	modFiles, cleanup, err := makeModuleOverrides(project, sdk, core, modules)
	if err != nil {
		return err
	}
	defer cleanup()
	for _, module := range modules {
		rel, _ := filepath.Rel(project, module)
		fmt.Printf("▶ Go tests and vet: %s\n", filepath.ToSlash(rel))
		for _, args := range [][]string{{"test", "./..."}, {"vet", "./..."}} {
			if modFile := modFiles[module]; modFile != "" {
				args = append(args[:1], append([]string{"-modfile=" + modFile}, args[1:]...)...)
			}
			cmd := exec.Command("go", args...)
			cmd.Dir = module
			cmd.Env = append(os.Environ(), "GOWORK=off")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("%s in %s: %w", strings.Join(args, " "), module, err)
			}
		}
	}
	projectModuleCount := len(modules)
	if containsPath(modules, contractModule) {
		projectModuleCount--
	}
	if !samePath(project, sdk) {
		packages, err := findReleasePackages(project)
		if err != nil {
			return err
		}
		if len(packages) > 0 {
			fmt.Printf("▶ Verifying %d built package(s) against Core API %d.%d\n", len(packages), readCoreAPI(core), readCoreAPIMinorVersion(core))
			if err := verifyProjectPackages(project, core); err != nil {
				return err
			}
		}
	}
	fmt.Printf("✓ tests passed for %d project modules and the SDK contract suite\n", projectModuleCount)
	return nil
}

func findGoModules(project, sdk string) ([]string, error) {
	var modules []string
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
		if !entry.IsDir() && entry.Name() == "go.mod" {
			modules = append(modules, filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if samePath(project, sdk) {
		for _, base := range []string{"templates", "contracts/tests"} {
			root := filepath.Join(sdk, base)
			_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if !entry.IsDir() && entry.Name() == "go.mod" {
					modules = append(modules, filepath.Dir(path))
				}
				return nil
			})
		}
	}
	seen := map[string]bool{}
	out := modules[:0]
	for _, module := range modules {
		abs, _ := filepath.Abs(module)
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	sort.Strings(out)
	return out, nil
}

func makeModuleOverrides(project, sdk, core string, modules []string) (map[string]string, func(), error) {
	if _, err := os.Stat(filepath.Join(core, "go.mod")); err != nil {
		return nil, func() {}, fmt.Errorf("Core module not found at %s", core)
	}
	cache := filepath.Join(project, sdkDirName, ".cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return nil, func() {}, err
	}
	workDir, err := os.MkdirTemp(cache, "go-mod-")
	if err != nil {
		return nil, func() {}, err
	}
	modFiles := map[string]string{}
	for _, module := range modules {
		if samePath(module, sdk) {
			continue
		}
		original := filepath.Join(module, "go.mod")
		if _, err := os.Stat(original); err != nil {
			continue
		}
		base := fmt.Sprintf("module-%d.mod", len(modFiles))
		alternate := filepath.Join(workDir, base)
		if err := copyFile(original, alternate, 0o600); err != nil {
			os.RemoveAll(workDir)
			return nil, func() {}, err
		}
		if sums, err := os.ReadFile(filepath.Join(module, "go.sum")); err == nil {
			if err := os.WriteFile(strings.TrimSuffix(alternate, ".mod")+".sum", sums, 0o600); err != nil {
				os.RemoveAll(workDir)
				return nil, func() {}, err
			}
		}
		for _, edit := range [][]string{{"mod", "edit", "-dropreplace=github.com/playnux/core"}, {"mod", "edit", "-replace=github.com/playnux/core=" + core}} {
			args := append([]string{}, edit...)
			args = append(args, "-modfile="+alternate)
			cmd := exec.Command("go", args...)
			cmd.Dir = module
			if out, err := cmd.CombinedOutput(); err != nil {
				os.RemoveAll(workDir)
				return nil, func() {}, fmt.Errorf("prepare temporary Core replacement for %s: %s: %w", module, out, err)
			}
		}
		modFiles[module] = alternate
	}
	return modFiles, func() { _ = os.RemoveAll(workDir) }, nil
}
