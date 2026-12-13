// Command connection-example teaches how a plugin talks to the Core's game
// data and filesystem APIs.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/playnux/core/plugins/api"
)

const (
	pluginID      = "connection-example"
	pluginName    = "Connection Example"
	pluginVersion = "1.1.0"
)

type Plugin struct {
	files         pluginapi.FileSystem
	gameData      pluginapi.GameDataAPI
	profileFolder string
	label         string
	showSource    bool
}

var (
	_ pluginapi.Plugin              = (*Plugin)(nil)
	_ pluginapi.ConfigurablePlugin  = (*Plugin)(nil)
	_ pluginapi.GameDataAPIConsumer = (*Plugin)(nil)
	_ pluginapi.GameDataRefresher   = (*Plugin)(nil)
)

func NewPlugin() pluginapi.Plugin { return &Plugin{} }

func (p *Plugin) SetFileSystem(files pluginapi.FileSystem) { p.files = files }
func (p *Plugin) SetGameDataAPI(api pluginapi.GameDataAPI) { p.gameData = api }

func (p *Plugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         pluginID, Name: pluginName, Version: pluginVersion,
		Description: "Demonstrates settings, Core game-data storage, and brokered filesystem access.",
		Kind:        pluginapi.KindUtility,
		Capabilities: []pluginapi.Capability{
			pluginapi.CapabilityCompatibility,
			pluginapi.CapabilityFileSystem,
		},
		Settings: []pluginapi.SettingField{
			{Key: "profile_folder", Label: "Profile folder", Type: pluginapi.SettingPath,
				Placeholder: "/home/me/.config/my-store", Help: "The Core lists this folder for the plugin."},
			{Key: "label", Label: "Status label", Type: pluginapi.SettingText, Default: "Connected"},
			{Key: "show_source", Label: "Include the game source in the report", Type: pluginapi.SettingBoolean, Default: "true"},
		},
		Slots: []pluginapi.Slot{{ID: "compatibility", Label: "Compatibility", Priority: 10}},
		DataFields: []pluginapi.PluginDataField{
			{Key: "connection_status", Entity: pluginapi.EntityGame, Label: "Connection", Type: pluginapi.ValueText, Slot: "compatibility", Priority: 10},
			{Key: "connection_report", Entity: pluginapi.EntityGame, Label: "Connection report", Type: pluginapi.ValueJSON, Slot: "compatibility", Priority: 20},
		},
	}
}

func (p *Plugin) WithSettings(values map[string]string) pluginapi.Plugin {
	return &Plugin{
		files: p.files, profileFolder: strings.TrimSpace(values["profile_folder"]),
		label: strings.TrimSpace(values["label"]), showSource: values["show_source"] != "false",
	}
}

func (p *Plugin) Configured() bool { return true }

// RefreshGameData writes this plugin's dynamic values. Its one-hour expiry is
// managed by the Core, which calls this method when the namespace expires.
func (p *Plugin) RefreshGameData(ctx context.Context, gameID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.gameData == nil {
		return fmt.Errorf("connection-example: game data API is not configured")
	}
	view, err := p.gameData.GetGameData(ctx, gameID)
	if err != nil {
		return err
	}
	var name, storeGameID, source string
	decode := func(key string, target any) {
		if raw := view.Game[key]; len(raw) > 0 {
			_ = json.Unmarshal(raw, target)
		}
	}
	decode("name", &name)
	decode("game_id", &storeGameID)
	decode("plugin_id", &source)
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("connection-example: game has no name")
	}
	report := map[string]any{"game": name, "game_id": storeGameID, "configured": p.Configured()}
	if p.showSource {
		report["source"] = source
	}
	if p.profileFolder != "" && p.files != nil {
		files, err := p.files.Search(ctx, pluginapi.SearchRequest{
			Roots: []string{p.profileFolder}, Extensions: []string{".json"}, MaxDepth: 2, Limit: 5,
		})
		if err != nil {
			return fmt.Errorf("search profile folder: %w", err)
		}
		names := make([]string, 0, len(files))
		for _, file := range files {
			names = append(names, filepath.Base(file.Path))
		}
		report["profile_files"] = names
	}
	label := p.label
	if label == "" {
		label = "Connected"
	}
	fields := map[string]json.RawMessage{}
	for key, value := range map[string]any{
		"connection_status": label,
		"connection_report": report,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode %s: %w", key, err)
		}
		fields[key] = encoded
	}
	expires := time.Now().UTC().Add(time.Hour)
	return p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{Fields: fields, ExpiresAt: &expires})
}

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
