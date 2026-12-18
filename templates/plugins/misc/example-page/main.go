// Command page-example is a minimal utility plugin with HTML pages and one
// action that returns a list of UIOption items to the page.
//
// It is built with the usual plugin command:
//
//	go build -tags 'gtk3,production' -buildmode=plugin -o plugin.so .
//
// The Go backend supplies only the manifest and declared actions. HTML, CSS,
// and JavaScript live in the pages/ folder and are hosted by Playnux.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/playnux/core/plugins/api"
)

// plugin.json is the single source of truth for the package manifest.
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

type Plugin struct{}

var (
	_ pluginapi.Plugin        = (*Plugin)(nil)
	_ pluginapi.ActionHandler = (*Plugin)(nil)
)

// NewPlugin is the only symbol the Playnux loader calls.
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

func (p *Plugin) Manifest() pluginapi.Manifest {
	manifest := embeddedManifest
	manifest.Capabilities = append([]pluginapi.Capability(nil), embeddedManifest.Capabilities...)
	return manifest
}

type searchArgs struct {
	Query string `json:"query"`
}

type option struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle,omitempty"`
	Value     any    `json:"value,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
}

// RunAction handles page-example.search. A search action returns a JSON array
// of UIOption-compatible objects. The page can render them with
// Playnux.ui.pickOne, Playnux.ui.list, or its own DOM.
func (p *Plugin) RunAction(ctx context.Context, actionID string, raw json.RawMessage) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if actionID != "page-example.search" {
		return nil, fmt.Errorf("unknown action %q", actionID)
	}
	var args searchArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("invalid search arguments: %w", err)
		}
	}
	query := strings.ToLower(strings.TrimSpace(args.Query))
	all := []option{
		{ID: "stardew", Title: "Stardew Valley", Subtitle: "Cozy farming", Value: "stardew"},
		{ID: "hades", Title: "Hades", Subtitle: "Action roguelike", Value: "hades"},
		{ID: "portal", Title: "Portal 2", Subtitle: "Puzzle platformer", Value: "portal"},
	}
	options := make([]option, 0, len(all))
	for _, item := range all {
		if query == "" || strings.Contains(strings.ToLower(item.Title), query) || strings.Contains(strings.ToLower(item.Subtitle), query) {
			options = append(options, item)
		}
	}
	if options == nil {
		options = []option{}
	}
	return json.Marshal(options)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--manifest" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(embeddedManifest); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	fmt.Fprintln(os.Stderr, "page-example is a Playnux plugin. Build it with -buildmode=plugin, or run with --manifest.")
	os.Exit(2)
}
