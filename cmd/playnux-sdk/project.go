package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	defaultSDKURL  = "https://github.com/playnux-launcher/playnux-SDK.git"
	defaultCoreURL = "https://github.com/playnux-launcher/Playnux.git"
)

func sdkRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("cannot locate SDK source")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..")), nil
}

func resolveProject(projectArg, coreArg string) (project, core, sdk string, err error) {
	sdk, err = sdkRoot()
	if err != nil {
		return
	}
	project, err = filepath.Abs(projectArg)
	if err != nil {
		return
	}
	if coreArg == "" {
		if samePath(project, sdk) {
			coreArg = filepath.Join(filepath.Dir(sdk), "Playnux", "core")
		} else {
			coreArg = filepath.Join(project, "Playnux", "core")
		}
	}
	core, err = filepath.Abs(coreArg)
	return
}

func sdkRepoURL() string {
	if value := os.Getenv("PLAYNUX_SDK_URL"); value != "" {
		return value
	}
	return defaultSDKURL
}

func coreRepoURL() string {
	if value := os.Getenv("PLAYNUX_CORE_URL"); value != "" {
		return value
	}
	return defaultCoreURL
}

func cloneCoreRef(project, ref, url string) error {
	dest := filepath.Join(project, "Playnux")
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("Core folder %s exists but does not contain core/plugins/api/manifest.go; pass --core to start", dest)
	}
	if ref == "" {
		ref = "main"
	}
	fmt.Printf("Downloading the Core API source into %s (ignored by the project Git repo)...\n", dest)
	args := []string{"clone", "--depth", "1", "--filter=blob:none", "--sparse", "--branch", ref, url, dest}
	clone := exec.Command("git", args...)
	clone.Stdout, clone.Stderr = os.Stdout, os.Stderr
	if err := clone.Run(); err != nil {
		return fmt.Errorf("clone Playnux Core source: %w", err)
	}
	sparse := exec.Command("git", "-C", dest, "sparse-checkout", "set", "core")
	sparse.Stdout, sparse.Stderr = os.Stdout, os.Stderr
	if err := sparse.Run(); err != nil {
		return fmt.Errorf("check out Core module: %w", err)
	}
	return nil
}

func syncCore(project, ref string) error {
	dest := filepath.Join(project, "Playnux")
	if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
		if out, err := runGit(dest, "fetch", "--depth", "1", "origin", ref); err != nil {
			return fmt.Errorf("fetch Core ref %q: %s: %w", ref, out, err)
		}
		if out, err := runGit(dest, "checkout", "--detach", "FETCH_HEAD"); err != nil {
			return fmt.Errorf("check out Core ref %q: %s: %w", ref, out, err)
		}
		return nil
	}
	if _, err := os.Stat(filepath.Join(dest, "core", "plugins", "api", "manifest.go")); err == nil {
		return nil
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("Core folder %s exists but is not a usable checkout; remove it and run again", dest)
	}
	return cloneCoreRef(project, ref, coreRepoURL())
}

func downloadSDKModules(sdk string) error {
	var modules []string
	err := filepath.WalkDir(sdk, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != sdk && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "dist") {
			return filepath.SkipDir
		}
		if !entry.IsDir() && entry.Name() == "go.mod" {
			modules = append(modules, filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, module := range modules {
		fmt.Printf("▶ Go dependencies: %s\n", module)
		cmd := exec.Command("go", "mod", "download")
		cmd.Dir = module
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("download dependencies for %s: %w", module, err)
		}
	}
	return nil
}

func update(args []string) error {
	set := flag.NewFlagSet("update", flag.ContinueOnError)
	projectArg := set.String("project", ".", "path to the developer's own repository")
	ref := set.String("ref", "", "SDK branch, tag, or commit to install (default: sdkRef)")
	coreRef := set.String("core-ref", "", "Core branch, tag, or commit to check out (default: coreRef)")
	from := set.String("from", "", "local SDK checkout to copy instead of cloning")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, err := filepath.Abs(*projectArg)
	if err != nil {
		return err
	}
	dest := filepath.Join(project, sdkDirName)
	if _, err := os.Stat(filepath.Join(dest, "sdk.json")); err != nil {
		return fmt.Errorf("no SDK copy at %s; run start first", dest)
	}
	cfg := readProjectConfig(project)
	sdkRef := *ref
	if sdkRef == "" {
		sdkRef = cfg.SDKRef
	}
	if sdkRef == "" {
		sdkRef = "main"
	}
	wantedCoreRef := *coreRef
	if wantedCoreRef == "" {
		wantedCoreRef = cfg.CoreRef
	}
	if wantedCoreRef == "" {
		wantedCoreRef = "main"
	}
	source := *from
	if source == "" {
		tmp, err := os.MkdirTemp(project, ".playnux-sdk-update-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		source = filepath.Join(tmp, "sdk")
		clone := exec.Command("git", "clone", "--depth", "1", "--branch", sdkRef, sdkRepoURL(), source)
		clone.Stdout, clone.Stderr = os.Stdout, os.Stderr
		if err := clone.Run(); err != nil {
			return fmt.Errorf("download SDK ref %q: %w", sdkRef, err)
		}
	} else {
		abs, err := filepath.Abs(source)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(abs, "sdk.json")); err != nil {
			return fmt.Errorf("SDK source not found at %s", abs)
		}
		source = abs
	}
	sdkCommit := gitCommit(source)
	if err := replaceTreeContents(source, dest); err != nil {
		return err
	}
	writeProjectConfig(project, projectConfig{SDKRef: sdkRef, CoreRef: wantedCoreRef})
	if err := syncCore(project, wantedCoreRef); err != nil {
		return err
	}
	coreCommit := gitCommit(filepath.Join(project, "Playnux"))
	if err := writeInstalled(dest, installedState{
		SDKRef:     sdkRef,
		SDKCommit:  sdkCommit,
		CoreRef:    wantedCoreRef,
		CoreCommit: coreCommit,
	}); err != nil {
		return err
	}
	if err := downloadSDKModules(dest); err != nil {
		return err
	}
	fmt.Printf("SDK updated to %s (%s). Core at %s (%s).\n", sdkRef, shortCommit(sdkCommit), wantedCoreRef, shortCommit(coreCommit))
	return nil
}

func syncProject(project, core, sdk string, offline bool) error {
	if samePath(project, sdk) {
		return nil
	}
	localSDK := filepath.Join(project, sdkDirName)
	if _, err := os.Stat(filepath.Join(localSDK, "sdk.json")); err != nil {
		return nil
	}
	if offline || os.Getenv("OFFLINE") != "" {
		fmt.Println("Offline: skipped the SDK/Core update check.")
		return nil
	}
	cfg := readProjectConfig(project)
	sdkRef := cfg.SDKRef
	if sdkRef == "" {
		sdkRef = "main"
	}
	coreRef := cfg.CoreRef
	if coreRef == "" {
		coreRef = "main"
	}
	state := readInstalled(localSDK)
	fmt.Printf("Checking for SDK/Core updates (SDK %s, Core %s)...\n", sdkRef, coreRef)
	sdkRemote, sdkErr := remoteCommit(sdkRepoURL(), sdkRef)
	coreRemote, coreErr := remoteCommit(coreRepoURL(), coreRef)
	if sdkErr != nil || coreErr != nil {
		if sdkErr != nil {
			fmt.Printf("Warning: could not check SDK updates: %v\n", sdkErr)
		}
		if coreErr != nil {
			fmt.Printf("Warning: could not check Core updates: %v\n", coreErr)
		}
		fmt.Println("Continuing with the local SDK and Core copies.")
		return nil
	}
	localSDKCommit := state.SDKCommit
	if localSDKCommit == "" {
		localSDKCommit = gitCommit(localSDK)
	}
	localCoreCommit := gitCommit(filepath.Join(project, "Playnux"))
	if localCoreCommit == "" {
		localCoreCommit = state.CoreCommit
	}
	sdkChanged := sdkRemote != "" && sdkRemote != localSDKCommit
	coreChanged := coreRemote != "" && coreRemote != localCoreCommit
	if !sdkChanged && !coreChanged {
		fmt.Println("SDK and Core are up to date.")
		return nil
	}
	oldAPI := readSDKAPIVersion(localSDK)
	oldMinor := readSDKAPIMinorVersion(localSDK)
	oldCoreAPI := readCoreAPI(core)
	oldCoreMinor := readCoreAPIMinorVersion(core)
	fmt.Printf("Update found: SDK %s %s → %s, Core %s %s → %s\n", sdkRef, shortCommit(localSDKCommit), shortCommit(sdkRemote), coreRef, shortCommit(localCoreCommit), shortCommit(coreRemote))
	if err := update([]string{"--project", project, "--ref", sdkRef, "--core-ref", coreRef}); err != nil {
		return err
	}
	newAPI := readSDKAPIVersion(localSDK)
	newMinor := readSDKAPIMinorVersion(localSDK)
	newCoreAPI := readCoreAPI(core)
	newCoreMinor := readCoreAPIMinorVersion(core)
	fmt.Printf("Updated SDK %s (API %d.%d → %d.%d) and Core %s (API %d.%d → %d.%d).\n", sdkRef, oldAPI, oldMinor, newAPI, newMinor, coreRef, oldCoreAPI, oldCoreMinor, newCoreAPI, newCoreMinor)
	if newCoreAPI != 0 && newAPI != 0 && (newCoreAPI != newAPI || newCoreMinor != newMinor) {
		return fmt.Errorf("Core %s uses plugin API %d.%d, but SDK %s supports API %d.%d. The SDK needs a contract update for this Core API; use an older coreRef or wait for the SDK update", coreRef, newCoreAPI, newCoreMinor, sdkRef, newAPI, newMinor)
	}
	return nil
}

func remoteCommit(url, ref string) (string, error) {
	out, err := runGit("", "ls-remote", url, ref, ref+"^{}")
	if err != nil {
		return "", fmt.Errorf("git ls-remote %s %s: %s: %w", url, ref, out, err)
	}
	refs := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			refs[fields[1]] = fields[0]
		}
	}
	for _, name := range []string{"refs/heads/" + ref, "refs/tags/" + ref + "^{}", "refs/tags/" + ref} {
		if hash := refs[name]; hash != "" {
			return hash, nil
		}
	}
	for _, hash := range refs {
		return hash, nil
	}
	return "", fmt.Errorf("ref %q not found in %s", ref, url)
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func gitCommit(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return ""
	}
	out, err := runGit(dir, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

func shortCommit(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	if commit == "" {
		return "unknown"
	}
	return commit
}

type installedState struct {
	SDKRef     string `json:"sdkRef"`
	SDKCommit  string `json:"sdkCommit"`
	CoreRef    string `json:"coreRef"`
	CoreCommit string `json:"coreCommit"`
}

func readProjectConfig(project string) projectConfig {
	cfg := projectConfig{SDKRef: "main", CoreRef: "main"}
	data, err := os.ReadFile(filepath.Join(project, "playnux-sdk.json"))
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.SDKRef == "" {
		cfg.SDKRef = "main"
	}
	if cfg.CoreRef == "" {
		cfg.CoreRef = "main"
	}
	return cfg
}

func writeProjectConfig(project string, cfg projectConfig) {
	_ = os.WriteFile(filepath.Join(project, "playnux-sdk.json"), append(marshalJSON(cfg), '\n'), 0o644)
}

func marshalJSON(value any) []byte {
	data, _ := json.MarshalIndent(value, "", "  ")
	return data
}

func installedPath(localSDK string) string {
	return filepath.Join(localSDK, ".installed.json")
}

func readInstalled(localSDK string) installedState {
	var state installedState
	data, err := os.ReadFile(installedPath(localSDK))
	if err == nil {
		_ = json.Unmarshal(data, &state)
	}
	return state
}

func writeInstalled(localSDK string, state installedState) error {
	return os.WriteFile(installedPath(localSDK), append(marshalJSON(state), '\n'), 0o644)
}

func readSDKAPIVersion(localSDK string) int {
	var cfg sdkConfig
	data, err := os.ReadFile(filepath.Join(localSDK, "sdk.json"))
	if err != nil {
		return 0
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg.CoreAPIVersion
}

func readSDKAPIMinorVersion(localSDK string) int {
	var cfg sdkConfig
	data, err := os.ReadFile(filepath.Join(localSDK, "sdk.json"))
	if err != nil {
		return 0
	}
	_ = json.Unmarshal(data, &cfg)
	return cfg.CoreAPIMinorVersion
}

func readCoreAPI(core string) int {
	schema, err := readCoreSchema(filepath.Join(core, "plugins", "api", "manifest.go"))
	if err != nil {
		return 0
	}
	return schema.APIVersion
}

func readCoreAPIMinorVersion(core string) int {
	schema, err := readCoreSchema(filepath.Join(core, "plugins", "api", "manifest.go"))
	if err != nil {
		return 0
	}
	return schema.APIMinorVersion
}
