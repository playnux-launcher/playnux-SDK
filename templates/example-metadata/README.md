# Example: metadata

Implements `pluginapi.MetadataPlugin`. The Core asks for a game name and receives
only the fields the plugin knows how to fill.

Every Go plugin is a `main` package that exports `NewPlugin() pluginapi.Plugin`.

```go
package main

type Plugin struct {
    apiKey string
    client *http.Client
}

func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        ID:      "metadata-example",
        Name:    "Metadata Example",
        Version: "1.0.0",
        Kind:    pluginapi.KindMetadata,
        Capabilities: []pluginapi.Capability{
            pluginapi.CapabilityInfo,
            pluginapi.CapabilityArtwork,
        },
    }
}

// The ids come from the Core's fixed catalog (core/metadata/fields.go):
// description, release_date, genres, developers, publishers, critic_score,
// community_score, tags, features, platforms, icon, trailer, cover,
// background, logo.
func (p *Plugin) Fields() []string {
    return []string{"description", "genres", "release_date", "cover", "background"}
}

// WithSettings receives values already resolved and decrypted by the Core.
func (p *Plugin) WithSettings(settings map[string]string) pluginapi.MetadataPlugin {
    clone := *p
    clone.apiKey = settings["api_key"]
    return &clone
}

func (p *Plugin) Configured() bool { return p.apiKey != "" }

func (p *Plugin) Lookup(ctx context.Context, name string) (*pluginapi.Metadata, error) {
    // GET https://api.example.com/games?search=... with a timeout.
    // If nothing is found, return pluginapi.ErrMetadataNotFound.
    return &pluginapi.Metadata{Description: "..."}, nil
}
```

For the artwork picker, also implement `pluginapi.ArtworkPicker`
(`SearchImages` and `LookupImage`). The artwork fields are `cover`, `background`,
`logo`, and `icon`.

At the end of the `main` package, export the entry point used by Playnux:

```go
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

func main() {}
```

## Can

- Declare `api_key` as `password` + `secret: true`; the Core encrypts it and never
  returns the value to the UI.
- Return only some fields; empty ones are ignored.
- Use `WithSettings` to receive language, key, and preferences.

## Cannot

- Read the database or the secret vault directly.
- Overwrite fields it did not declare in `Fields()`.
- Download images and write them to disk; return a URL and let the Core download.
- Make calls without a timeout, without HTTPS, or without handling rate limits.
- Declare `artwork` without implementing `ArtworkPicker`.
