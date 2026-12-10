// Command metadata-example is a complete Playnux metadata plugin with no
// network access and no credentials.
//
// The Core asks the plugin to find a game by name. The plugin answers with a
// pluginapi.Metadata value containing only the fields it knows. The Core then
// copies those values into the game, but only for the field IDs declared by
// Fields and only when the user's metadata policy allows an update.
//
// A real provider usually calls an HTTP API here. This example deliberately
// returns fixed data so the complete install-and-use path works offline. The
// structure is the part to keep; replace the body of Lookup with the real
// request and keep the same error and field rules.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/playnux/core/pluginapi"
)

const (
	pluginID      = "metadata-example"
	pluginName    = "Metadata Example"
	pluginVersion = "1.1.0"
)

// Plugin is stateless because this example has no API key and no HTTP client.
// WithSettings is still implemented because it is part of MetadataPlugin; a
// real provider would copy the decrypted key into the returned value.
type Plugin struct{}

var _ pluginapi.MetadataPlugin = (*Plugin)(nil)

// NewPlugin is called by Playnux after plugin.Open. Its signature is fixed:
// the loader expects a function with no arguments returning pluginapi.Plugin.
func NewPlugin() pluginapi.Plugin {
	return &Plugin{}
}

// Manifest is the machine-readable description of the plugin. Keep it in sync
// with plugin.json: the loader compares the id, version, and apiVersion.
func (p *Plugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:  pluginapi.SupportedAPIVersion,
		ID:          pluginID,
		Name:        pluginName,
		Version:     pluginVersion,
		Description: "Offline demo metadata source for trying the plugin flow.",
		Kind:        pluginapi.KindMetadata,
		Capabilities: []pluginapi.Capability{
			pluginapi.CapabilityInfo,
		},
	}
}

// Fields lists the only game columns this plugin is allowed to fill. The IDs
// come from the Core's fixed catalog; inventing an ID does nothing. Returning
// artwork would require CapabilityArtwork, the cover/background/logo/icon IDs,
// and an implementation of pluginapi.ArtworkPicker.
func (p *Plugin) Fields() []string {
	return []string{
		"description",
		"release_date",
		"genres",
		"tags",
		"developers",
		"publishers",
		"critic_score",
		"community_score",
		"features",
		"platforms",
	}
}

// WithSettings receives settings that the Core already resolved. This plugin
// has none, so it returns itself. A real key-based provider returns a copy with
// the key set and never stores the secret in a package-level variable.
func (p *Plugin) WithSettings(_ map[string]string) pluginapi.MetadataPlugin {
	return p
}

// Configured reports whether the source can answer. A key-based source returns
// false here until the user saves the key; the Core then skips it instead of
// asking for data that cannot arrive.
func (p *Plugin) Configured() bool { return true }

// Lookup is the actual data flow. The name is the game's title, not a store ID,
// because metadata sources are intentionally independent of the store. Return
// pluginapi.ErrMetadataNotFound when the source has no match; return any other
// error only for a real failure. The Core keeps other sources working when one
// source fails.
func (p *Plugin) Lookup(ctx context.Context, name string) (*pluginapi.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("metadata-example: empty game name")
	}
	// A deterministic "not found" path makes the error branch easy to try
	// without an external service.
	if strings.Contains(strings.ToLower(name), "missing") {
		return nil, pluginapi.ErrMetadataNotFound
	}

	release := time.Date(2023, time.October, 6, 0, 0, 0, 0, time.UTC)
	critic := 84
	community := 91
	return &pluginapi.Metadata{
		Description:    fmt.Sprintf("Demo metadata for %s. Replace this sentence with the provider's description.", name),
		ReleaseDate:    &release,
		Genres:         []string{"Adventure", "Demo"},
		Tags:           []string{"offline", "example"},
		Developers:     []string{"Playnux SDK"},
		Publishers:     []string{"Playnux SDK"},
		CriticScore:    &critic,
		CommunityScore: &community,
		Features:       []string{"Single-player"},
		Platforms:      []string{"PC (Linux)"},
	}, nil
}

// main is not executed when Playnux loads the .so, but keeps the example
// inspectable:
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
	fmt.Fprintln(os.Stderr, "metadata-example is a Playnux plugin. Build it with -buildmode=plugin, or run with --manifest.")
	os.Exit(2)
}
