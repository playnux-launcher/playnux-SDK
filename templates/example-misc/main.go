// Command misc-example is a utility plugin that also implements the
// CompatibilityPlugin contract.
//
// The distinction is useful:
//
//   - "utility" is the category shown in Settings. It does not provide games.
//   - CompatibilityPlugin is the capability that lets Playnux ask for extra
//     values for one game. Declaring the slot and fields in the manifest is what
//     tells the frontend how to render those values.
//
// The plugin returns a short text field and a JSON object. A theme renders the
// text as a value and the JSON as structured detail. Nothing is
// written to the database by the plugin: the Core owns plugin_data, and the
// theme only receives the public block produced from this Lookup result.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/playnux/core/pluginapi"
)

const (
	pluginID      = "misc-example"
	pluginName    = "Compatibility / Utility Example"
	pluginVersion = "1.1.0"
)

type Plugin struct{}

var (
	_ pluginapi.Plugin              = (*Plugin)(nil)
	_ pluginapi.CompatibilityPlugin = (*Plugin)(nil)
)

// NewPlugin is the exported entry point. Playnux calls it once after opening
// plugin.so; returning a fresh value keeps state out of the shared library.
func NewPlugin() pluginapi.Plugin {
	return &Plugin{}
}

// Manifest is the contract shared with plugin.json. The slots and fields here
// must match the JSON file; the Core validates them before showing the plugin.
func (p *Plugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:  pluginapi.SupportedAPIVersion,
		ID:          pluginID,
		Name:        pluginName,
		Version:     pluginVersion,
		Description: "Read-only demo values: one text field and one JSON field.",
		Kind:        pluginapi.KindUtility,
		Capabilities: []pluginapi.Capability{
			pluginapi.CapabilityCompatibility,
		},
		Slots: []pluginapi.Slot{
			{ID: "compatibility", Label: "Compatibility", Priority: 5},
		},
		DataFields: []pluginapi.PluginDataField{
			{
				Key:      "demo_status",
				Entity:   pluginapi.EntityGame,
				Label:    "Demo status",
				Type:     pluginapi.ValueText,
				Slot:     "compatibility",
				Priority: 10,
			},
			{
				Key:      "demo_details",
				Entity:   pluginapi.EntityGame,
				Label:    "Demo details",
				Type:     pluginapi.ValueJSON,
				Slot:     "compatibility",
				Priority: 20,
			},
		},
	}
}

// WithSettings is called with the values saved for this plugin. This example
// has no settings, so the same instance is enough. Return a copy if your plugin
// needs to keep a key or a preference.
func (p *Plugin) WithSettings(_ map[string]string) pluginapi.CompatibilityPlugin {
	return p
}

// Configured reports that no credentials are needed. The Core calls Lookup only
// for configured plugins; returning true makes the example work immediately.
func (p *Plugin) Configured() bool { return true }

// Lookup receives only public game data. Return one value for each key declared
// in Manifest.DataFields. The Core ignores keys that were not declared, so a
// typo becomes a missing value instead of a broken screen.
//
// Returning nil (without an error) means "this plugin does not apply to this
// game". Returning an error produces an error block for this game only; other
// plugins still run and the details screen still opens.
func (p *Plugin) Lookup(ctx context.Context, game pluginapi.GameRef) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(game.Name)
	if name == "" {
		return nil, fmt.Errorf("cannot describe a game without a name")
	}

	return map[string]any{
		// A simple field: the type "text" is declared in the manifest.
		"demo_status": "Active (read-only demo)",
		// A structured field: type "json" lets a theme render nested data
		// without teaching the Core a new schema.
		"demo_details": map[string]any{
			"game":           name,
			"game_id":        game.GameID,
			"source":         game.PluginID,
			"plugin_version": pluginVersion,
			"read_only":      true,
			"checks":         []string{"no-network", "no-filesystem"},
		},
	}, nil
}

// main is not used when Playnux loads the .so. It allows:
//
//	go run . --manifest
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
	fmt.Fprintln(os.Stderr, "misc-example is a Playnux plugin. Build it with -buildmode=plugin, or run with --manifest.")
	os.Exit(2)
}
