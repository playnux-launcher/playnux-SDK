# Playnux SDK contracts

This is the field-by-field reference. The [README](../README.md) teaches the data
flow; this document answers “what exactly may I declare, return, or ask for?”.

## Package layout

```text
my-plugin.zip
├── plugin.json        # always at the root
├── plugin.so          # native plugin compiled for the runtime
├── theme.css          # CSS-only theme
├── index.html         # HTML theme entry
└── README.md          # optional
```

The SHA-256 is for the whole `.zip`, not for the files inside it.

Every native plugin is `package main` and exports:

```go
func NewPlugin() pluginapi.Plugin
```

Playnux opens `plugin.so` with the Go plugin loader. The plugin is not imported
into the main binary. The `.so` must use the same Go toolchain, `GOOS` and
architecture, build tags, `go` directive, and `github.com/playnux/core` source as
the Playnux binary. The Core source path is part of the package hash too: build
the app and the plugin from the same physical checkout, because two symlinked
paths to the same files can still differ.

The plugin is loaded into the process and cannot be unloaded. Restart Playnux
after replacing it.

## plugin.json

```json
{
  "apiVersion": 2,
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "description": "One sentence.",
  "kind": "store",
  "capabilities": ["library", "launch", "filesystem"],
  "settings": [],
  "slots": [],
  "fields": []
}
```

| Field | Required | Rule |
| --- | --- | --- |
| `apiVersion` | yes | Contract version; use `2` for the current Playnux plugin API. |
| `id` | yes | Unique, lowercase, numbers, `.`, `-`, `_`. Immutable. |
| `name` | yes | Up to 80 characters. |
| `version` | yes | Exact SemVer, without a leading `v`. |
| `description` | no | One sentence shown in the plugin list. |
| `kind` | yes | `store`, `metadata`, `compatibility`, `utility`, or `theme`. |
| `capabilities` | no | Only the ones the plugin actually uses. Themes cannot declare any. |
| `settings` | no | Fields for the settings screen. |
| `slots` | no | UI areas the plugin wants to occupy. |
| `fields` | no | Extra values persisted per game, library, or plugin. |
| `entry`, `style`, `surface` | themes only | Frontend assets and the screen the theme changes. |

The Go `Manifest()` must return the same identity fields, including
`APIVersion: pluginapi.SupportedAPIVersion`. Playnux reads `plugin.json` before
opening the `.so`, rejects a missing or newer `apiVersion`, and refuses a package
whose id or version differs from the compiled plugin.

```go
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        APIVersion:  pluginapi.SupportedAPIVersion,
        ID:          "my-plugin",
        Name:        "My Plugin",
        Version:     "1.0.0",
        Kind:        pluginapi.KindUtility,
        Capabilities: []pluginapi.Capability{pluginapi.CapabilityCompatibility},
    }
}
```

### Kinds and catalog categories

The manifest uses `kind`; the catalog uses `category`.

| `kind` | `category` | Main contract |
| --- | --- | --- |
| `store` | `store` | `store.StoreProvider` |
| `metadata` | `metadata` | `pluginapi.GameDataAPIConsumer` + `pluginapi.GameDataRefresher` |
| `compatibility` | `misc` | `pluginapi.GameDataAPIConsumer` + declared data fields |
| `utility` | `misc` | `pluginapi.Plugin` plus the capabilities it implements |
| `theme` | `theme` | Browser theme API in [THEMES.md](THEMES.md) |

## How a plugin communicates with the Core

The plugin never imports the Core's database, HTTP server, Wails bindings, or
window package. It implements optional interfaces and uses the Core-owned data
API:

```text
Store:       FetchLibrary() -> []*game.Game          Core persists the rows
Game data:   AddGameData(gameID, update)                Core patches and stores data
Game data:   GetGameData(gameID[, namespace])           Core returns a full or selected view
Refresh:     RefreshGameData(ctx, gameID)               Core calls it when its data expires
Store action LaunchCommand -> program + arguments       Core executes the process
Files:       Search()/ReadFile()                         Core brokers disk access
Settings:    WithSettings(map[string]string)             Core resolves and injects settings
```

`GameDataUpdate.Fields` writes the caller's plugin namespace. `Game` patches
standard game properties; `Plugins` patches one or more named plugin namespaces.
Fields omitted from an update stay unchanged. A plugin can read the whole game
view or select one namespace. Namespaces organize stored data; they do not limit
which plugin may read or write it. The API does not expose a database handle.

Two consequences matter for plugin authors:

- **Return an error instead of guessing.** A failed refresh leaves the last
  stored values available and is reported through Playnux's plugin error flow.
- **Do not keep global mutable state.** The Core may build more than one
  configured value through `WithSettings`; return a copy instead of mutating a
  shared variable.

## Capabilities

| Capability | Gives the plugin | Does not give |
| --- | --- | --- |
| `library` | Game list and synchronization. | Disk access. |
| `launch` | Launch command. | A free shell. |
| `install` | Exact installation command. | Downloading or running an installer itself. |
| `uninstall` | Exact uninstallation command. | Deleting files itself. |
| `local_library` | Local folders and selection. | Scanning the disk without the broker. |
| `emulators` | Emulator catalog and profiles. | Running an emulator without a command. |
| `info` | Textual game metadata capability and enrichment UI. | Direct database access. |
| `artwork` | Covers, backgrounds, logos, icons, including optional manual picker. | Writing image bytes to disk. |
| `compatibility` | Marks per-game compatibility data and its UI slot. | Building HTML. |
| `anti_cheat` | Anti-cheat status. | Inspecting processes. |
| `web_login` | Official login window. | Reading passwords or cookies outside the Core. |
| `filesystem` | `pluginapi.FileSystem`. | `os.Open`, `os.ReadDir`, `os.Walk`. |

Declare a capability only when the matching interface is implemented. The UI
uses the manifest to decide which buttons appear, and the Core validates the
action again.

## Settings

```json
{
  "key": "api_key",
  "label": "API key",
  "type": "password",
  "secret": true,
  "required": true,
  "placeholder": "paste the key",
  "help": "Stored encrypted.",
  "help_url": "https://example.com/keys",
  "default": "",
  "options": [{"value": "en", "label": "English"}],
  "min": 5,
  "max": 240,
  "step": 5
}
```

Types: `text`, `textarea`, `password`, `number`, `range`, `boolean`, `select`,
`path`.

- `select` requires `options`.
- `range` requires `min < max`; `step` must not be negative.
- A `secret: true` field is encrypted in the Core and comes back empty to the
  UI.
- The plugin receives values in `WithSettings`; it never reads the vault.
- Saving an empty secret field keeps the previous value.

```go
func (p *Plugin) WithSettings(values map[string]string) pluginapi.Plugin {
    // Return a copy. Do not mutate shared state or log the secret.
    clone := *p
    clone.apiKey = values["api_key"]
    return &clone
}
```

## Slots and fields

```json
"slots": [{"id": "details-after-about", "label": "Extra", "priority": 10}],
"fields": [{
  "key": "my_score",
  "entity": "game",
  "label": "Score",
  "type": "score",
  "slot": "details-after-about",
  "priority": 10
}]
```

- `entity`: `game`, `library`, or `plugin`.
- `type`: `text`, `long_text`, `number`, `score`, `boolean`, `date`, `url`,
  `list`, or `json`.
- `slot` must exist in `slots`.
- A slot the theme does not know falls back to the end of the description.

`fields` declares the extra values that the UI may render and how to label and
place them. A plugin stores values through `GameDataAPI`; the key is stable and
belongs to the plugin namespace. `GetGameData` returns the saved full view and
lets the caller filter the values it needs. See [Game data API](GAME-DATA.md)
for partial updates, cross-plugin writes, and expiration.

## Files

```go
files, err := fs.Search(ctx, pluginapi.SearchRequest{
    Roots:      []string{dir},
    Names:      []string{"config.json"},
    Extensions: []string{".json"},
    MaxDepth:   2,
    Limit:      100,
})
data, err := fs.ReadFile(ctx, files[0].Path, 1<<20)
```

Core limits:

- 4 MiB per read;
- search depth 8;
- 500 results per search.

`HomeDir()` returns the user's home directory without the plugin calling the
operating system. When the `filesystem` capability exists, the plugin must use
it instead of `os.Open`, `os.ReadDir`, or `os.Walk`.

## Authentication

- The Core stores the encrypted refresh token and performs OAuth refreshes.
- The plugin receives only the access token in `Authenticate`.
- Store secrets use `store.StoreAuth` / `StoreProvider`; do not invent a
  credentials file.
- `WebAuthenticator` is optional and describes the login window. Use
  `WebLoginSpec.TokenCookies` when the access token arrives in a cookie.
- `CodeExchanger` and `TokenRefresher` are optional. The store declares
  `CodeExchangeSpec` / `TokenRefreshSpec` (URL, method, client id, and format);
  the Core sends the request and persists the tokens. The refresh token never
  enters the plugin.
- `CookieAuthenticator` turns captured cookies into `StoreAuth`.
- Never call the token endpoint yourself and never store a refresh token.

## Store contract

```go
type StoreProvider interface {
    ID() string
    Name() string
    Authenticate(ctx context.Context, auth StoreAuth) error
    IsAuthenticated() bool
    FetchLibrary(ctx context.Context) ([]*game.Game, error)
    LaunchCommand(game *game.Game) (string, []string, error)
    InstallCommand(game *game.Game) (string, []string, error)
    UninstallCommand(game *game.Game) (string, []string, error)
}
```

Every returned game needs:

- `GameID`: the store's stable id for the game;
- `PluginID`: the value returned by `ID()`;
- `Name`: the display title;
- `Source`: the user-facing store name.

The Core assigns internal database IDs. It also validates that a command exists
before showing the matching action.

Optional store interfaces, all independent:

| Interface | Method | Purpose |
| --- | --- | --- |
| `store.LocalProvider` | `IsLocal() bool` | Skip the account/session flow. |
| `store.InstalledImporter` | `FetchInstalled(ctx)` | Import only installed games. |
| `store.WebAuthenticator` | `WebLogin() WebLoginSpec` | Open the store login page. |
| `store.CodeExchanger` | `CodeExchangeSpec()` | Exchange a redirect code in the Core. |
| `store.CookieAuthenticator` | `AuthFromCookies(map[string]string)` | Build a session from cookies. |
| `store.TokenRefresher` | `TokenRefreshSpec()` | Declarative OAuth refresh. |
| `store.AuthSnapshotter` | `AuthSnapshot()` | Return refreshed credentials to the Core. |
| `store.InstallLocator` | `LocateInstall(gameID)` | Report install directory and executable. |
| `store.TrailerProvider` | `TrailerSources(ctx, gameID, highQuality)` | Report trailer URLs. |
| `store.FullLibraryProvider` | `SyncIsAuthoritative() bool` | A sync is the whole account. |
| `store.UnifiableProvider` | `Unifiable() bool` | Games can merge with other sources. |
| `store.LocalLaunchProvider` | `AllowsLocalLaunch() bool` | Game accepts local launch options. |
| `store.CompatibilityProvider` | `SupportsCompatibility() bool` | Game accepts a Proton/Wine runner. |
| `store.LibraryClassifier` | `IsLibraryExtra(game)` | Mark non-game entries. |
| `store.UnresolvedImportChecker` | `IsUnresolvedImport(game)` | Hide imports that are not real games yet. |

## Game data providers

Metadata, compatibility, and utility plugins use the same data contract. A
plugin implements `pluginapi.GameDataAPIConsumer` to receive the Core-owned API
and implements `pluginapi.GameDataRefresher` when it can refresh data on request
or expiration. A plugin with settings additionally implements
`pluginapi.ConfigurablePlugin`:

```go
type ConfigurablePlugin interface {
    pluginapi.Plugin
    WithSettings(map[string]string) pluginapi.Plugin
    Configured() bool
}

func (p *Plugin) SetGameDataAPI(api pluginapi.GameDataAPI) {
    p.gameData = api
}

var _ pluginapi.GameDataAPIConsumer = (*Plugin)(nil)
var _ pluginapi.GameDataRefresher = (*Plugin)(nil)
```

Metadata providers write standard properties in `GameDataUpdate.Game`. Stable
metadata does not set `ExpiresAt`; the Core updates it only when a user or
metadata policy explicitly asks for enrichment. Compatibility and other dynamic
data usually goes to `GameDataUpdate.Fields` and sets an expiry. The Core calls
`RefreshGameData` for an expired plugin namespace and retains the previous values
if refresh fails.

`Manifest.DataFields` remains the declaration of labels, types, and slots that
the UI uses to present plugin namespaces. Manual artwork search and downloads
use the shared `ArtworkAPI`; image addresses in game data are not image bytes.
See [Artwork APIs](ARTWORK.md) and the full read/write contract in
[Game data API](GAME-DATA.md).

## Themes and catalog presentation

See [Theme frontends](THEMES.md) for the browser API, packaging, and the fixed
System boundary. A theme cannot declare capabilities, settings, slots, or data
fields.

The catalog entry supplies optional `author`, `icon` (an HTTPS image URL), and
`homepage`. The Store and Installed views present them with native Playnux cards
and controls. Use original or authorized artwork for the icon. Official store
logos must follow the rights holder's terms and must not imply endorsement. See
the [Steam branding guidelines](https://partner.steamgames.com/doc/marketing/branding)
and [Epic fan content policy](https://legal.epicgames.com/epicgames/fan-art-policy)
for examples. A missing icon uses a generic symbol.

## CAN x CANNOT

CAN: declare capabilities, settings, slots, and typed game fields; read the full
`GameData` view; patch standard game properties or any plugin namespace through
the Core API; request filesystem operations through the broker; call the source's
own HTTPS API with a timeout; and provide exact store commands for the Core.

CANNOT: open or mutate the database directly, modify another plugin's settings,
open files without the broker when one is available, receive a refresh token,
inject global HTML/JS/CSS, download and run binaries, self-update, ignore the
catalog hash, reuse an id, republish the same version with another hash, or
collect data without consent.
