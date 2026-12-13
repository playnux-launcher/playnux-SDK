# Metadata example

A complete offline provider that enriches a game's standard fields through the
Core-owned `GameDataAPI`. It adds a description, release date, genres, credits,
scores, features, and platforms. It needs no API key or network access.

Metadata is stored under the standard `game` group and has **no automatic
expiry**. The Core refreshes it only through an explicit enrichment action or
when the selected policy needs missing fields. A plugin that returns an image
stores its URL or path; image loading is a separate operation.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | Implements `ConfigurablePlugin`, `GameDataAPIConsumer`, and `GameDataRefresher`. |
| `plugin.json` | Declares `kind: "metadata"` and the `info` capability. |
| `go.mod` | Makes the example an independent Go module. |

## Try it

From the SDK root:

```bash
make pack DIR=templates/example-metadata
```

Install `dist/metadata-example-1.2.0.zip` from **Settings → Plugins → Install
from file**. Open **Settings → Plugins and stores → Metadata Example**; it is
ready because it has no credentials. Use the metadata enrichment action on a
game to see its standard fields update. A title containing `missing` exercises
the no-result path: the plugin returns without writing, and existing data stays
as it was.

## The contract

`WithSettings` returns a configured plugin value; this example has no settings.
The Core then injects the data interface:

```go
func (p *Plugin) SetGameDataAPI(api pluginapi.GameDataAPI) {
    p.gameData = api
}
```

When the Core requests enrichment, `RefreshGameData` gets the current title and
patches the fields it found:

```go
view, err := p.gameData.GetGameData(ctx, gameID, "game")
// Read view.Game["name"], query the provider, then:
err = p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
    Game: map[string]json.RawMessage{
        "description": json.RawMessage(`"A game description"`),
    },
})
```

Fields omitted from `Game` remain unchanged. Standard fields use the Core's
known game property names and JSON types; `GameDataAPI` does not grant direct
database access. This plugin does not set `ExpiresAt`, so the metadata will not
be refreshed automatically each day.

## Settings and credentials

This example has no settings, so `WithSettings` returns the same instance and
`Configured` always returns `true`. A key-based plugin can copy the value into
its configured instance:

```go
func (p *Plugin) WithSettings(values map[string]string) pluginapi.Plugin {
    clone := *p
    clone.apiKey = values["api_key"] // already decrypted by the Core
    return &clone
}

func (p *Plugin) Configured() bool { return p.apiKey != "" }
```

Declare the key in `plugin.json` as `type: "password", secret: true`. The Core
stores it encrypted and never returns it to the UI. Do not read a vault,
environment file, or database directly.

## What to replace in your provider

- Replace the fixed values with an HTTP request using the passed context, a
  timeout, and an explicit `User-Agent`.
- Patch only values the source actually found. Omitted fields are preserved.
- Metadata is non-expiring by default. If the source provides dynamic data that
  should refresh, include `ExpiresAt` and implement `RefreshGameData`.
- If you provide artwork, implement `pluginapi.ArtworkAPIConsumer` and
  `pluginapi.ArtworkActionProvider`. Use `ArtworkAPI.PickOne` for candidate
  selection, `DownloadArtwork` to import the selected original, and
  `GameDataAPI` to save its Core-local path. See [Artwork APIs](../../docs/ARTWORK.md).
- Change the plugin id and bump its SemVer when publishing a new package.

## Inspect without installing

```bash
cd templates/example-metadata
go run . --manifest
go build -tags 'gtk3,production' -buildmode=plugin -o /tmp/metadata-example.so .
```

See [Game data API](../../docs/GAME-DATA.md) for full, selective, cross-plugin,
and expiration examples, and the SDK README for `plugin.Open` compatibility.
