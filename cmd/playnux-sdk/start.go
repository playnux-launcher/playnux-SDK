package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func start(args []string) error {
	set := flag.NewFlagSet("start", flag.ContinueOnError)
	projectArg := set.String("project", ".", "path to the Playnux SDK checkout")
	coreArg := set.String("core", "", "path to an existing Playnux/core to copy instead of cloning")
	force := set.Bool("force", false, "continue even if the Git working tree has changes")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, err := filepath.Abs(*projectArg)
	if err != nil {
		return err
	}
	localSDK := filepath.Join(project, sdkDirName)
	if _, err := os.Stat(filepath.Join(localSDK, "sdk.json")); err == nil {
		return fmt.Errorf("this checkout already has %s; start was already run", localSDK)
	}
	for _, required := range []string{"sdk.json", "cmd/playnux-sdk", "make-start"} {
		if _, err := os.Stat(filepath.Join(project, required)); err != nil {
			return fmt.Errorf("%s is not a Playnux SDK checkout (missing %s)", project, required)
		}
	}
	if !*force {
		if _, err := os.Stat(filepath.Join(project, ".git")); err == nil {
			out, err := runGit(project, "status", "--porcelain")
			if err != nil {
				return fmt.Errorf("check Git status: %s: %w", out, err)
			}
			if out != "" {
				return errors.New("Git working tree has uncommitted changes; commit or stash them first, or pass --force")
			}
		}
	}
	commit := gitCommit(project)
	if err := copyTree(project, localSDK); err != nil {
		return fmt.Errorf("copy SDK into %s: %w", localSDK, err)
	}
	overlay := filepath.Join(project, "make-start")
	install := map[string]string{
		filepath.Join(overlay, "Makefile"):                                filepath.Join(project, "Makefile"),
		filepath.Join(overlay, ".gitignore"):                              filepath.Join(project, ".gitignore"),
		filepath.Join(overlay, "playnux-sdk.json"):                        filepath.Join(project, "playnux-sdk.json"),
		filepath.Join(overlay, ".github", "workflows", "playnux-sdk.yml"): filepath.Join(project, ".github", "workflows", "playnux-sdk.yml"),
		filepath.Join(overlay, ".github", "workflows", "release.yml"):     filepath.Join(project, ".github", "workflows", "release.yml"),
	}
	for src, dst := range install {
		if err := copyFile(src, dst, 0o644); err != nil {
			return fmt.Errorf("install %s from make-start/: %w", filepath.Base(dst), err)
		}
	}
	for _, name := range []string{"cmd", "contracts", "docs", "templates", "make-start", "sdk.json", "go.mod", "go.sum", "README.md"} {
		if err := os.RemoveAll(filepath.Join(project, name)); err != nil {
			return err
		}
	}
	if err := os.Remove(filepath.Join(project, ".github", "workflows", "sdk-self-test.yml")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, dir := range []string{"stores", "metadata", "misc", "themes"} {
		if err := os.MkdirAll(filepath.Join(project, dir), 0o755); err != nil {
			return err
		}
	}
	projectCore := filepath.Join(project, "Playnux", "core")
	if *coreArg != "" {
		coreSource, err := filepath.Abs(*coreArg)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(coreSource, "plugins", "api", "manifest.go")); err != nil {
			return fmt.Errorf("Core source not found at %s", coreSource)
		}
		if !samePath(coreSource, projectCore) {
			if _, err := os.Stat(projectCore); errors.Is(err, os.ErrNotExist) {
				if err := copyTree(coreSource, projectCore); err != nil {
					return fmt.Errorf("copy Core source into %s: %w", projectCore, err)
				}
			} else if err != nil {
				return err
			}
		}
	} else if _, err := os.Stat(filepath.Join(projectCore, "plugins", "api", "manifest.go")); errors.Is(err, os.ErrNotExist) {
		cfg := readProjectConfig(project)
		if err := cloneCoreRef(project, cfg.CoreRef, coreRepoURL()); err != nil {
			return err
		}
	}
	cfg := readProjectConfig(project)
	if err := writeInstalled(localSDK, installedState{
		SDKRef:     cfg.SDKRef,
		SDKCommit:  commit,
		CoreRef:    cfg.CoreRef,
		CoreCommit: gitCommit(filepath.Join(project, "Playnux")),
	}); err != nil {
		return err
	}
	if err := downloadSDKModules(localSDK); err != nil {
		return err
	}
	fmt.Printf("Developer repository ready: %s\n", project)
	fmt.Println("The SDK stays in the ignored .playnux-sdk/ directory (docs, templates, contracts, and tests).")
	fmt.Println("Core is in the ignored Playnux/ directory. SDK files were removed from the tracked root.")
	fmt.Println("Next: cp -R .playnux-sdk/templates/plugins/stores/example-store stores/my-store")
	fmt.Println("Then run: make test")
	fmt.Println("Commit the removed SDK files before you publish this repository.")
	return nil
}
