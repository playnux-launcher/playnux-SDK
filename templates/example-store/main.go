// Command store-example is a complete, deliberately tiny Playnux store plugin.
//
// It is a normal Go package compiled with:
//
//	go build -tags 'gtk3,production' -buildmode=plugin -o plugin.so .
//
// Playnux opens plugin.so and calls the exported NewPlugin function. There is
// no server to run and no account to configure: the "catalog" is the short
// slice of games returned by FetchLibrary.
//
// The division of work is important:
//
//   - The plugin decides which games exist and which operating-system command
//     launches, installs, or removes each one.
//   - The Core stores the game rows, shows the UI, executes the returned
//     command, and reports errors. The plugin never executes a command itself.
//
// The commands below only print a sentence. They are intentionally harmless:
// copying this example must not install software or touch the user's files.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"time"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/contracts"
)

// plugin.json is the single source of truth for the package manifest. Embedding
// it keeps the manifest returned by the Go plugin byte-for-byte derived from
// the same declaration Playnux reads before loading plugin.so.
//
//go:embed plugin.json
var pluginManifestJSON []byte

var embeddedManifest = readEmbeddedManifest()

func readEmbeddedManifest() pluginapi.Manifest {
	var manifest pluginapi.Manifest
	if err := json.Unmarshal(pluginManifestJSON, &manifest); err != nil {
		panic(fmt.Sprintf("invalid embedded plugin.json: %v", err))
	}
	return manifest
}

var (
	pluginID   = embeddedManifest.ID
	pluginName = embeddedManifest.Name
)

// Plugin is the value returned by NewPlugin. It has no fields because this
// example has no credentials and no mutable state. A real store would keep its
// HTTP client and the current session token here.
type Plugin struct{}

// Compile-time checks make interface mistakes fail while building instead of
// when Playnux tries to load the plugin.
var (
	_ pluginapi.Plugin    = (*Plugin)(nil)
	_ store.StoreProvider = (*Plugin)(nil)
	_ store.LocalProvider = (*Plugin)(nil)
)

// NewPlugin is the only symbol Playnux looks for in a Go plugin. Its exact
// signature matters: the loader calls it and expects pluginapi.Plugin back.
func NewPlugin() pluginapi.Plugin {
	return &Plugin{}
}

// Manifest describes the plugin before any game data is requested. Playnux uses
// it to show the plugin in Settings and to know which actions are available.
// The package manifest is decoded from the embedded plugin.json.
func (p *Plugin) Manifest() pluginapi.Manifest {
	manifest := embeddedManifest
	manifest.Capabilities = append([]pluginapi.Capability(nil), embeddedManifest.Capabilities...)
	return manifest
}

// ID identifies the rows this provider owns. It must equal Manifest().ID and
// the PLUGIN_ID stored in every game returned by FetchLibrary.
func (p *Plugin) ID() string { return pluginID }

// Name is the label shown in the sidebar and in Settings.
func (p *Plugin) Name() string { return pluginName }

// Authenticate is called by the Core before syncing. Local providers have no
// account, so there is nothing to validate and no token to save. A real online
// store should reject missing or expired credentials here and never write the
// token to disk itself.
func (p *Plugin) Authenticate(_ context.Context, _ store.StoreAuth) error {
	return nil
}

// IsAuthenticated tells the Core that a sync may start. Local providers are
// always available and the UI shows them as connected.
func (p *Plugin) IsAuthenticated() bool { return true }

// IsLocal lets the Core skip the login/session machinery. Without this method a
// store with no saved session is shown as disconnected and SyncStore stops
// before FetchLibrary is called.
func (p *Plugin) IsLocal() bool { return true }

// FetchLibrary returns the games owned by this source. A real plugin would read
// an API response (with a timeout) or scan the files it is allowed to read.
// Returning an error leaves the previous library intact; the Core reports the
// error to the user.
func (p *Plugin) FetchLibrary(ctx context.Context) ([]*gamemodel.Game, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []*gamemodel.Game{
		{
			GameID:      "demo-aurora",
			PluginID:    pluginID,
			Source:      pluginName,
			Name:        "Aurora Drift",
			SortingName: "Aurora Drift",
			Description: "A small demo game that is already installed.",
			IsInstalled: true,
			Platforms:   []string{"Linux"},
			Genres:      []string{"Arcade", "Demo"},
			ReleaseDate: date(2024, time.March, 14),
			ReleaseYear: 2024,
		},
		{
			GameID:      "demo-comet",
			PluginID:    pluginID,
			Source:      pluginName,
			Name:        "Comet Harbor",
			SortingName: "Comet Harbor",
			Description: "A demo game that demonstrates the install action.",
			IsInstalled: false,
			Platforms:   []string{"Linux"},
			Genres:      []string{"Adventure", "Demo"},
			ReleaseDate: date(2025, time.January, 20),
			ReleaseYear: 2025,
		},
	}, nil
}

// LaunchCommand returns the program and arguments the Core should execute.
//
// The Core runs exactly this command. The plugin does not start a process, so
// it cannot bypass the Core's error handling, working directory, or future
// sandbox. Replace the printf command with the store's real URI or executable.
func (p *Plugin) LaunchCommand(game *gamemodel.Game) (string, []string, error) {
	if err := validateGame(game); err != nil {
		return "", nil, err
	}
	if !game.IsInstalled {
		return "", nil, fmt.Errorf("%s is not installed; install it first", game.Name)
	}
	if game.GameID != "demo-aurora" {
		return "", nil, fmt.Errorf("no launch command for demo game %q", game.GameID)
	}
	return demoCommand("launch", game.Name)
}

// InstallCommand is called when the user presses Install. The plugin chooses
// the official installer or store URI; the Core runs it and owns the progress
// UI. The demo command does not change IsInstalled: a real plugin would get the
// new state from its next FetchLibrary call.
func (p *Plugin) InstallCommand(game *gamemodel.Game) (string, []string, error) {
	if err := validateGame(game); err != nil {
		return "", nil, err
	}
	if game.IsInstalled {
		return "", nil, fmt.Errorf("%s is already installed", game.Name)
	}
	if game.GameID != "demo-comet" {
		return "", nil, fmt.Errorf("no install command for demo game %q", game.GameID)
	}
	return demoCommand("install", game.Name)
}

// UninstallCommand is called after the user confirms removal. The Core still
// asks for confirmation; the plugin only supplies the safe command.
func (p *Plugin) UninstallCommand(game *gamemodel.Game) (string, []string, error) {
	if err := validateGame(game); err != nil {
		return "", nil, err
	}
	if !game.IsInstalled {
		return "", nil, fmt.Errorf("%s is not installed", game.Name)
	}
	if game.GameID != "demo-aurora" {
		return "", nil, fmt.Errorf("no uninstall command for demo game %q", game.GameID)
	}
	return demoCommand("uninstall", game.Name)
}

// validateGame protects the plugin from a nil pointer or a row that belongs to
// another provider. The Core normally guarantees both, but plugins are loaded
// code and should fail with a useful error instead of panicking.
func validateGame(game *gamemodel.Game) error {
	if game == nil {
		return fmt.Errorf("no game supplied")
	}
	if game.PluginID != pluginID {
		return fmt.Errorf("game %q belongs to plugin %q, not %q", game.Name, game.PluginID, pluginID)
	}
	return nil
}

// demoCommand builds a shell command that prints and exits successfully. Never
// use a user-controlled game name as a shell script: this fixed format is only
// safe because the message is quoted and the operation is a demonstration.
func demoCommand(action, name string) (string, []string, error) {
	message := fmt.Sprintf("Store Example: %s %s (demo only, nothing was changed)", action, name)
	// The message is passed as $0, not interpolated into the script.
	return "/bin/sh", []string{"-c", "printf '%s\\n' \"$0\"", message}, nil
}

func date(year int, month time.Month, day int) *time.Time {
	value := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return &value
}

// main is unused when Go builds a plugin, but it makes the example runnable for
// a quick manifest inspection:
//
//	go run . --manifest
//
// It also gives a clear message if someone runs the package without --manifest.
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--manifest" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode((&Plugin{}).Manifest()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	fmt.Fprintln(os.Stderr, "store-example is a Playnux plugin. Build it with -buildmode=plugin, or run with --manifest.")
	os.Exit(2)
}
