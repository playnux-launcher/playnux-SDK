# How a plugin connects to the Core

This guide explains the whole path from `plugin.so` to the screen. It uses the
runnable [`example-connection`](../templates/example-connection/) plugin
and the real contracts in `github.com/playnux/core`:

- `pluginapi`: identity, manifest, settings, slots, fields, filesystem, and the
  unified per-game data API.
- `store`: the store provider and its optional interfaces.

The short version: **the plugin uses Core APIs to read and patch game data; the
Core persists it, renders it, executes store commands, and owns credentials.**
A plugin never imports the database, the window, Wails, or the mail application.

## 1. The package and the loader

```text
dist/<id>/plugin.json   identity and UI declarations
dist/<id>/plugin.so     Go plugin with the same identity
```

The Core reads `plugin.json` first. It rejects a missing or newer `apiVersion`,
a malformed id or version, and a package whose compiled `Manifest()` disagrees
with the JSON. Only then does it open the `.so` and call:

```go
func NewPlugin() pluginapi.Plugin
```

The return type is exact. The Core checks whether the same value implements a
domain contract (`store.StoreProvider`) or optional APIs such as
`pluginapi.GameDataAPIConsumer`, `pluginapi.GameDataRefresher`, and
`pluginapi.FileSystem` hooks.

```go
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

type Plugin struct {
    files pluginapi.FileSystem
    gameData pluginapi.GameDataAPI
}

func (p *Plugin) SetFileSystem(files pluginapi.FileSystem) { p.files = files }
func (p *Plugin) SetGameDataAPI(api pluginapi.GameDataAPI) { p.gameData = api }
```

`SetFileSystem` is called only for a plugin that declares the `filesystem`
capability. The plugin stores the interface and requests searches or reads
through it.

Go plugins cannot be unloaded. Replacing `plugin.so` requires an app restart.

## 2. Identity and UI declarations

`Manifest()` and `plugin.json` describe the same thing. Keep them identical.

```go
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        APIVersion:  pluginapi.SupportedAPIVersion,
        ID:          "my-plugin",
        Name:        "My Plugin",
        Version:     "1.0.0",
        Kind:        pluginapi.KindUtility,
        Capabilities: []pluginapi.Capability{
            pluginapi.CapabilityCompatibility,
            pluginapi.CapabilityFileSystem,
        },
        Slots: []pluginapi.Slot{
            {ID: "compatibility", Label: "Compatibility", Priority: 10},
        },
        DataFields: []pluginapi.PluginDataField{
            {Key: "status", Entity: pluginapi.EntityGame, Label: "Status",
                Type: pluginapi.ValueText, Slot: "compatibility", Priority: 10},
        },
    }
}
```

The Core uses the manifest to build the settings screen, the navigation entry,
and the fields on a game's details page. The plugin never sends markup.

### Settings

```go
Settings: []pluginapi.SettingField{
    {Key: "api_key", Label: "API key", Type: pluginapi.SettingPassword,
        Secret: true, Required: true},
    {Key: "region", Label: "Region", Type: pluginapi.SettingSelect,
        Default: "eu", Options: []pluginapi.SettingOption{
            {Value: "eu", Label: "Europe"},
            {Value: "us", Label: "Americas"},
        }},
}
```

The Core encrypts a `secret` value and passes it back only to the plugin. A
plugin that needs a setting returns a configured copy:

```go
func (p *Plugin) WithSettings(values map[string]string) pluginapi.Plugin {
    return &Plugin{
        files: p.files,
        apiKey: values["api_key"],
        region: values["region"],
    }
}
```

Never keep the copy in a package-level variable: the Core may create more than
one configured instance, and a secret is request-scoped.

### Fields and slots

A slot is a named area the theme may reserve. A field is one value with a type
and a suggested slot.

```go
Slots: []pluginapi.Slot{
    {ID: "details-after-about", Label: "Extra", Priority: 10},
},
DataFields: []pluginapi.PluginDataField{
    {Key: "my_score", Entity: pluginapi.EntityGame, Label: "Score",
        Type: pluginapi.ValueScore, Slot: "details-after-about", Priority: 10},
    {Key: "my_details", Entity: pluginapi.EntityGame, Label: "Details",
        Type: pluginapi.ValueJSON, Slot: "details-after-about", Priority: 20},
}
```

When the active theme does not reserve the slot, the Core appends the value to
the end of the description. A value type the theme does not know still has a
readable fallback.

## 3. Reading and updating game data

The injected API has two operations, both using `context.Context`: `GetGameData`
reads the full game view or one namespace; `AddGameData` applies a partial
update to standard fields or plugin namespaces. The Core also exposes a separate
filesystem API for bounded reads and searches.

### Files

```go
files, err := p.files.Search(ctx, pluginapi.SearchRequest{
    Roots:      []string{p.profileFolder},
    Names:      []string{"config.json"},
    Extensions: []string{".json"},
    MaxDepth:   2,
    Limit:      20,
})
if err != nil {
    return nil, fmt.Errorf("search profile: %w", err)
}
data, err := p.files.ReadFile(ctx, files[0].Path, 1<<20)
```

Limits enforced by the Core: 4 MiB per read, depth 8, 500 results per search.
The plugin must return an error rather than falling back to `os.Open` or
`filepath.Walk`.

### Game data

Metadata and compatibility providers use the same Core API. The plugin declares
presentation fields in `Manifest.DataFields`, receives `GameDataAPI`, and
implements `GameDataRefresher` if it can supply or refresh values:

```go
func (p *Plugin) RefreshGameData(ctx context.Context, gameID string) error {
    view, err := p.gameData.GetGameData(ctx, gameID, "game")
    if err != nil { return err }
    var name string
    if err := json.Unmarshal(view.Game["name"], &name); err != nil { return err }

    // Use name to query the source, then patch only fields it returned.
    return p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
        Game: map[string]json.RawMessage{
            "description": json.RawMessage(`"Description from provider"`),
        },
    })
}
```

`GameDataUpdate.Game` patches standard game fields. Stable metadata normally
omits `ExpiresAt`, so it refreshes only when the user or metadata policy asks for
enrichment. Dynamic compatibility data usually goes to `GameDataUpdate.Fields`
(the calling plugin's namespace) and sets `ExpiresAt`; the Core calls that
namespace's `RefreshGameData` when due. A failed refresh leaves the previous
snapshot intact.

The default `GetGameData(ctx, gameID)` returns the full game and all plugin
namespaces. Pass `"game"` or a plugin ID for a selective read. `GameDataUpdate`
can also patch any namespace through `Plugins`. Image fields are URLs or paths;
this API does not load image bytes. See [Game data API](GAME-DATA.md) for the
complete contract and error handling.

Artwork downloads and manual image choices use the shared
[`ArtworkAPI`](ARTWORK.md). Implement `ArtworkActionProvider` to start an
explicit search from the game's artwork screen. The Core validates and stores
downloads, shows the common `PickOne` UI, and `GameDataAPI` persists the selected
local path. Themes use the same Core cache through the optimized image URL
helpers documented in [Artwork APIs](ARTWORK.md).

### Store

```go
func (p *Provider) FetchLibrary(ctx context.Context) ([]*game.Game, error) {
    request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.libraryURL, nil)
    if err != nil {
        return nil, err
    }
    request.Header.Set("Authorization", "Bearer "+p.accessToken)
    response, err := p.client.Do(request)
    if err != nil {
        return nil, fmt.Errorf("list library: %w", err)
    }
    defer response.Body.Close()
    if response.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("list library: HTTP %d", response.StatusCode)
    }
    return decodeLibrary(response.Body)
}
```

Every game needs `GameID`, `PluginID`, `Name`, and `Source`. The Core assigns the
internal database id. The provider returns the command, never runs it:

```go
func (p *Provider) LaunchCommand(game *game.Game) (string, []string, error) {
    if game.PluginID != "my-store" {
        return "", nil, fmt.Errorf("game %q belongs to another source", game.Name)
    }
    if !game.IsInstalled {
        return "", nil, fmt.Errorf("%s is not installed", game.Name)
    }
    return "my-store", []string{"--run", game.GameID}, nil
}
```

If the source has no account, implement `store.LocalProvider` and return `true`
from `IsLocal()`. That tells the Core to skip the login flow. If the source can
refresh OAuth, declare a `store.TokenRefreshSpec`; the Core performs the request
and persists the tokens.

## 4. Local UI: never markup

The plugin cannot inject HTML, CSS, or JavaScript. “Local UI” means declarations:

- `Settings` builds the settings form.
- `Slots` and `DataFields` describe where plugin values can appear on game
  screens.
- `GameDataAPI` reads the full game view and patches standard or plugin fields.
- `ArtworkAPI` downloads artwork and opens the shared candidate selector.
- `ArtworkActionProvider` starts a manual artwork search for a game field.

The Core validates every declaration before showing it. A field with an unknown
type or a slot that was not declared is rejected at load time.

## 5. Errors and concurrency

- Return an error with a short user-facing message and wrap the technical cause
  with `%w`. The Core shows the message and logs the cause.
- Respect `ctx.Err()` at the start of every request and after long loops.
- Do not log tokens, cookies, keys, or request headers.
- The Core serializes launch, install, and uninstall operations. Refresh methods
  can overlap, so protect shared clients and caches with `sync.Mutex` or keep
  them immutable.
- Add an HTTP timeout in the plugin. The Core does not retry your requests.

## 6. Where the source code lives

This repository uses one module and one command per plugin:

```text
cmd/<id>/main.go        package main: NewPlugin + --manifest
stores/<id>/            StoreProvider, login, commands, parsing
metadata/<id>/          GameDataAPI refresh and the provider HTTP client
examples/<id>/          Teaching plugins, not part of dist/
```

`cmd/<id>/main.go` is glue:

```go
package main

import (
    "github.com/playnux/core/plugins/api"
    "github.com/playnux/plugins/stores/mystore"
)

func NewPlugin() pluginapi.Plugin { return mystore.NewProvider() }
```

A single-plugin repository can put `main.go` at the folder root instead. The
loader only sees the built `plugin.so` and its `plugin.json`; the source layout
is your choice.

## 7. Build, test, and inspect

```bash
go test ./...
go run ./cmd/protondb --manifest
make dist
```

`make dist` writes `dist/<id>/plugin.json` and `dist/<id>/plugin.so` with the
official build tags. The `.so` must use the same Go toolchain, tags, `go`
directive, and Core checkout as the app binary, or `plugin.Open` fails with a
package-hash error.

To test with an isolated data folder:

```bash
export PLAYNUX_PLUGIN_DIR=/tmp/playnux-plugin-test/plugins
export XDG_DATA_HOME=/tmp/playnux-plugin-test/data
export XDG_CONFIG_HOME=/tmp/playnux-plugin-test/config
```

Copy the package under `$PLAYNUX_PLUGIN_DIR/<id>/`, restart Playnux, and open
**Settings → Plugins and stores**. Remember that changing `plugin.so` requires a
restart.

## 8. Checklist

- [ ] `plugin.json` and `Manifest()` agree on id, version, and apiVersion.
- [ ] Every declared capability has a matching interface.
- [ ] Settings are declared, read only in `WithSettings`, and secrets are never
      logged.
- [ ] UI fields are declared with a real slot and a supported type.
- [ ] `RefreshGameData` respects the context and writes only JSON-typed values.
- [ ] Stable metadata omits `ExpiresAt`; dynamic data sets an expiry and can be
      refreshed by `GameDataRefresher`.
- [ ] A missing source result does not erase previous data; real failures return
      a wrapped error.
- [ ] Disk access goes through `pluginapi.FileSystem`.
- [ ] The store returns commands; it never runs them.
- [ ] The package contains only `plugin.json`, `plugin.so`, and an optional
      README.
