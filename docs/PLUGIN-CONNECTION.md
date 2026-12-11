# How a plugin connects to the Core

This guide explains the whole path from `plugin.so` to the screen. It uses the
runnable [`example-connection`](../templates/example-connection/) plugin
and the real contracts in `github.com/playnux/core`:

- `pluginapi`: identity, manifest, settings, slots, fields, filesystem,
  metadata, and compatibility.
- `store`: the store provider and its optional interfaces.

The short version: **the plugin returns data and descriptions; the Core persists
it, renders it, executes commands, and owns credentials.** A plugin never
imports the database, the window, Wails, or the mail application.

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

The return type is exact. The Core checks whether the same value also implements
a domain contract (`store.StoreProvider`, `pluginapi.MetadataPlugin`,
`pluginapi.CompatibilityPlugin`) or an optional hook such as `SetFileSystem`.

```go
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

type Plugin struct{ files pluginapi.FileSystem }

func (p *Plugin) SetFileSystem(files pluginapi.FileSystem) { p.files = files }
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
func (p *Plugin) WithSettings(values map[string]string) pluginapi.CompatibilityPlugin {
    return &Plugin{
        files:  p.files,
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

## 3. Asking the Core for data

There are four request shapes. They all take a `context.Context` so the Core can
cancel a lookup when the selection changes or the app closes.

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

### Metadata

```go
func (p *Plugin) Lookup(ctx context.Context, name string) (*pluginapi.Metadata, error) {
    result, found, err := p.client.ByTitle(ctx, name)
    if err != nil {
        return nil, err
    }
    if !found {
        return nil, pluginapi.ErrMetadataNotFound
    }
    score := result.Score
    return &pluginapi.Metadata{
        Description: result.Description,
        ReleaseDate: &result.ReleaseDate,
        Genres:      result.Genres,
        Developers:  result.Developers,
        CriticScore: &score,
    }, nil
}
```

`ErrMetadataNotFound` is a normal miss. Any other error is a failure that the
Core reports while keeping other sources working. Only fields listed by
`Fields()` are written.

### Store

```go
func (p *Provider) FetchLibrary(ctx context.Context) ([]*models.Game, error) {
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
func (p *Provider) LaunchCommand(game *models.Game) (string, []string, error) {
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

### Compatibility

```go
func (p *Plugin) Lookup(ctx context.Context, game pluginapi.GameRef) (map[string]any, error) {
    if game.PluginID != "steam" {
        return nil, nil // does not apply to this game
    }
    report, err := p.client.Report(ctx, game.GameID)
    if err != nil {
        return nil, err
    }
    return map[string]any{
        "my_score":   report.Score,
        "my_details": map[string]any{"tier": report.Tier, "checked": report.CheckedAt},
    }, nil
}
```

Keys must match `Manifest().DataFields`. `nil` without an error means “not
applicable”; an error becomes an error block for that game only. A plugin may
implement `CompatibilityCacheTTL() time.Duration` to let the Core keep the latest
successful report.

## 4. Local UI: never markup

The plugin cannot inject HTML, CSS, or JavaScript. “Local UI” means declarations:

- `Settings` builds the settings form.
- `Slots` and `DataFields` place values on game or library screens.
- `Metadata` fills fixed game columns.
- `ArtworkPicker` returns image URLs for the artwork picker.

The Core validates every declaration before showing it. A field with an unknown
type or a slot that was not declared is rejected at load time.

## 5. Errors and concurrency

- Return an error with a short user-facing message and wrap the technical cause
  with `%w`. The Core shows the message and logs the cause.
- Respect `ctx.Err()` at the start of every request and after long loops.
- Do not log tokens, cookies, keys, or request headers.
- The Core serializes launch, install, and uninstall operations. The plugin can
  still be called for metadata and compatibility concurrently, so protect shared
  clients and caches with `sync.Mutex` or keep them immutable.
- Add an HTTP timeout in the plugin. The Core does not retry your requests.

## 6. Where the source code lives

This repository uses one module and one command per plugin:

```text
cmd/<id>/main.go        package main: NewPlugin + --manifest
stores/<id>/            StoreProvider, login, commands, parsing
metadata/<id>/          MetadataPlugin and the HTTP client
examples/<id>/          Teaching plugins, not part of dist/
```

`cmd/<id>/main.go` is glue:

```go
package main

import (
    "github.com/playnux/core/pluginapi"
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
- [ ] Fields are declared with a real slot and a supported type.
- [ ] `Lookup` respects the context and returns only declared keys.
- [ ] A normal miss uses `pluginapi.ErrMetadataNotFound` (metadata) or `nil`
      (compatibility); a real failure returns a wrapped error.
- [ ] Disk access goes through `pluginapi.FileSystem`.
- [ ] The store returns commands; it never runs them.
- [ ] The package contains only `plugin.json`, `plugin.so`, and an optional
      README.
