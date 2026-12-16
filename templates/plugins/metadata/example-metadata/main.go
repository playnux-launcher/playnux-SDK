// Command metadata-example is a complete, offline Playnux game-data provider.
// It shows the Core-owned data API without network access or credentials.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/playnux/core/plugins/api"
)

// plugin.json is the single source of truth for the packaged and runtime
// manifests.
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

type Plugin struct{ gameData pluginapi.GameDataAPI }

var (
	_ pluginapi.Plugin              = (*Plugin)(nil)
	_ pluginapi.ConfigurablePlugin  = (*Plugin)(nil)
	_ pluginapi.GameDataAPIConsumer = (*Plugin)(nil)
	_ pluginapi.GameDataRefresher   = (*Plugin)(nil)
)

func NewPlugin() pluginapi.Plugin { return &Plugin{} }

func (p *Plugin) Manifest() pluginapi.Manifest {
	manifest := embeddedManifest
	manifest.Capabilities = append([]pluginapi.Capability(nil), embeddedManifest.Capabilities...)
	return manifest
}

func (p *Plugin) WithSettings(map[string]string) pluginapi.Plugin { return p }
func (p *Plugin) Configured() bool                                { return true }
func (p *Plugin) SetGameDataAPI(api pluginapi.GameDataAPI)        { p.gameData = api }

// RefreshGameData reads the current title, then patches only fields this
// example has data for. Metadata has no automatic expiry; refresh it through
// an explicit enrichment action or when a relevant field is missing.
func (p *Plugin) RefreshGameData(ctx context.Context, gameID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.gameData == nil {
		return fmt.Errorf("metadata-example: game data API is not configured")
	}
	view, err := p.gameData.GetGameData(ctx, gameID, "game")
	if err != nil {
		return err
	}
	var name string
	if err := json.Unmarshal(view.Game["name"], &name); err != nil || strings.TrimSpace(name) == "" {
		return fmt.Errorf("metadata-example: game has no usable name")
	}
	// This branch demonstrates a provider miss without treating it as a plugin
	// crash. No values are written, so current game data remains unchanged.
	if strings.Contains(strings.ToLower(name), "missing") {
		return nil
	}

	release := time.Date(2023, time.October, 6, 0, 0, 0, 0, time.UTC)
	critic, community := 84, 91
	fields := map[string]json.RawMessage{}
	values := map[string]any{
		"description":     fmt.Sprintf("Demo metadata for %s. Replace this with the provider's description.", name),
		"release_date":    release,
		"release_year":    release.Year(),
		"genres":          []string{"Adventure", "Demo"},
		"tags":            []string{"offline", "example"},
		"developers":      []string{"Playnux SDK"},
		"publishers":      []string{"Playnux SDK"},
		"critic_score":    critic,
		"community_score": community,
		"features":        []string{"Single-player"},
		"platforms":       []string{"PC (Linux)"},
	}
	for key, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("metadata-example: encode %s: %w", key, err)
		}
		fields[key] = encoded
	}
	_, err = p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{Game: fields})
	return err
}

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
	fmt.Fprintln(os.Stderr, "metadata-example is a Playnux plugin. Build it with -buildmode=plugin, or run with --manifest.")
	os.Exit(2)
}
