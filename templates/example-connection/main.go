// Command connection-example teaches how a Playnux plugin talks to the Core.
//
// It is a real plugin, not a mock: build it, install it, open a game, and its
// two compatibility fields appear. The logic is intentionally small so the
// connection is the interesting part.
//
// Where the logic goes:
//
//   - Manifest declares identity, capabilities, settings, slots, and fields.
//   - WithSettings receives the values the user saved. The Core decrypted any
//     secret before calling it; this plugin never reads the vault.
//   - Configured says whether the plugin can answer. The Core skips a plugin
//     that returns false.
//   - Lookup returns one value per declared field for one game.
//   - SetFileSystem is an optional hook. The Core calls it only for plugins that
//     declared the `filesystem` capability; the plugin then requests searches
//     and reads instead of touching the disk directly.
//
// What the plugin does NOT do: it does not open the window, write the database,
// inject HTML, run processes, or store credentials. Those belong to the Core.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/playnux/core/pluginapi"
)

const (
	pluginID      = "connection-example"
	pluginName    = "Connection Example"
	pluginVersion = "1.0.0"
)

// Plugin holds only request-scoped state. `WithSettings` returns a copy, so a
// second configured instance never mutates the one the Core already holds.
type Plugin struct {
	files         pluginapi.FileSystem
	profileFolder string
	label         string
	showSource    bool
}

var (
	_ pluginapi.Plugin              = (*Plugin)(nil)
	_ pluginapi.CompatibilityPlugin = (*Plugin)(nil)
)

// NewPlugin is the only symbol the loader calls. Its signature is fixed:
// no arguments, returns pluginapi.Plugin.
func NewPlugin() pluginapi.Plugin {
	return &Plugin{}
}

// SetFileSystem is an optional hook. The Core calls it after loading only when
// the manifest declares `filesystem`. Keeping the interface here is how a plugin
// asks the Core for disk access without importing os.
func (p *Plugin) SetFileSystem(files pluginapi.FileSystem) {
	p.files = files
}

func (p *Plugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:  pluginapi.SupportedAPIVersion,
		ID:          pluginID,
		Name:        pluginName,
		Version:     pluginVersion,
		Description: "Demonstrates settings, a filesystem request, and public compatibility fields.",
		Kind:        pluginapi.KindUtility,
		Capabilities: []pluginapi.Capability{
			pluginapi.CapabilityCompatibility,
			pluginapi.CapabilityFileSystem,
		},
		Settings: []pluginapi.SettingField{
			{
				Key:         "profile_folder",
				Label:       "Profile folder",
				Type:        pluginapi.SettingPath,
				Placeholder: "/home/me/.config/my-store",
				Help:        "The Core lists this folder for the plugin; the plugin never reads the disk itself.",
			},
			{
				Key:     "label",
				Label:   "Status label",
				Type:    pluginapi.SettingText,
				Default: "Connected",
				Help:    "A plain setting rendered by the Core's settings screen.",
			},
			{
				Key:     "show_source",
				Label:   "Include the game source in the report",
				Type:    pluginapi.SettingBoolean,
				Default: "true",
			},
		},
		Slots: []pluginapi.Slot{
			{ID: "compatibility", Label: "Compatibility", Priority: 10},
		},
		DataFields: []pluginapi.PluginDataField{
			{
				Key:      "connection_status",
				Entity:   pluginapi.EntityGame,
				Label:    "Connection",
				Type:     pluginapi.ValueText,
				Slot:     "compatibility",
				Priority: 10,
			},
			{
				Key:      "connection_report",
				Entity:   pluginapi.EntityGame,
				Label:    "Connection report",
				Type:     pluginapi.ValueJSON,
				Slot:     "compatibility",
				Priority: 20,
			},
		},
	}
}

// WithSettings receives values resolved by the Core. Secret fields arrive
// decrypted; this example has none. Return a copy instead of mutating p.
func (p *Plugin) WithSettings(values map[string]string) pluginapi.CompatibilityPlugin {
	return &Plugin{
		files:         p.files,
		profileFolder: strings.TrimSpace(values["profile_folder"]),
		label:         strings.TrimSpace(values["label"]),
		showSource:    values["show_source"] != "false",
	}
}

// Configured tells the Core whether Lookup can answer. This example needs no
// credential: every setting has a usable default, so the plugin is ready as soon
// as it loads. A key-based plugin would return `p.apiKey != ""` here, so the UI
// can show "not configured" instead of waiting for a lookup that cannot succeed.
func (p *Plugin) Configured() bool {
	return true
}

// Lookup returns only the declared keys. The Core ignores anything else, so a
// typo becomes a missing value instead of a broken screen. Returning nil with no
// error means "this plugin does not apply to this game".
func (p *Plugin) Lookup(ctx context.Context, game pluginapi.GameRef) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// `configured` mirrors Configured() so the report and the Core agree on what
	// "ready to answer" means.
	report := map[string]any{
		"game":       game.Name,
		"configured": p.Configured(),
	}
	if p.showSource {
		report["source"] = game.PluginID
	}

	// Ask the Core for files instead of opening the folder. The Core applies
	// depth and result limits; the plugin receives only what it requested.
	if p.profileFolder != "" && p.files != nil {
		files, err := p.files.Search(ctx, pluginapi.SearchRequest{
			Roots:      []string{p.profileFolder},
			Extensions: []string{".json"},
			MaxDepth:   2,
			Limit:      5,
		})
		if err != nil {
			// A failure becomes an error block for this game only; other
			// compatibility plugins still load.
			return nil, fmt.Errorf("search profile folder: %w", err)
		}
		names := make([]string, 0, len(files))
		for _, file := range files {
			names = append(names, filepath.Base(file.Path))
		}
		report["profile_files"] = names
	}

	status := p.label
	if status == "" {
		status = "Connected"
	}
	return map[string]any{
		"connection_status": status,
		"connection_report": report,
	}, nil
}

// main is not called when Playnux loads the .so. It keeps the example
// inspectable and gives a clear message when run directly.
//
//	go run . --manifest
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--manifest" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(NewPlugin().Manifest()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	fmt.Fprintln(os.Stderr, "connection-example is a Playnux plugin. Build with -buildmode=plugin or run with --manifest.")
	os.Exit(2)
}
