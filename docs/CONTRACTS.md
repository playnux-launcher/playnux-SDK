# Playnux SDK contracts

This is the field-by-field reference. The [README](../README.md) teaches the data
flow; this document answers “what exactly may I declare, return, or ask for?”.

## Package layout

```text
my-plugin.zip
├── plugin.json        # always at the root
├── plugin.so          # native plugin compiled for the runtime
├── pages/             # optional plugin HTML pages and their CSS/JS/images
├── theme.css          # CSS-only theme
├── index.html         # HTML theme entry
└── README.md          # required package description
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
  "apiVersion": 3,
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "description": "One sentence.",
  "kind": "utility",
  "capabilities": ["filesystem"],
  "settings": [{"key": "api_key", "secret": true, "required": true, "default": ""}],
  "actions": [{"id": "my-plugin.search", "type": "search"}],
  "screens": [{"id": "main", "title": "My Plugin", "page": "pages/main.html"}],
  "propertyTabs": [{"id": "game", "title": "My Plugin", "page": "pages/game.html"}],
  "menuActions": [{"id": "open-main", "label": "Open My Plugin", "location": "app", "screenId": "main"}],
  "translations": {},
  "slots": [],
  "fields": []
}
```

| Field | Required | Rule |
| --- | --- | --- |
| `apiVersion` | yes | Contract version; use `3` for the current Playnux plugin API. |
| `id` | yes | Unique, lowercase, numbers, `.`, `-`, `_`. Immutable. |
| `name` | yes | Up to 80 characters. |
| `version` | yes | Exact SemVer, without a leading `v`. |
| `description` | no | One sentence shown in the plugin list. |
| `README.md` | package file | Long description shown in the catalog details page. Use Markdown. Installed packages use their bundled README; the catalog URL is used before installation or when the local file is absent. Relative images resolve beside the README. Keep documentation images in the package’s `images/` directory so the release includes them. |
| `kind` | yes | `store`, `metadata`, `compatibility`, `utility`, or `theme`. |
| `capabilities` | no | Only the ones the plugin actually uses. Themes cannot declare any. |
| `settings` | no | Stored setting keys: `{key, secret, required, default}`. System stores the values; the plugin page reads/writes them through the bridge. |
| `screens` | no | Plugin screens hosted by System from an HTML `page` path (for example `pages/main.html`). No generated forms or tabs. |
| `propertyTabs` | no | Additional tabs in a game's Properties dialog; each tab hosts an HTML `page` asset. |
| `actions` | no | Declared operations callable with `Playnux.run("<id>.<action>", args)`. `type` is `plugin`, `search`, `login`, or `detect_account`. |
| `menuActions` | no | Entries for the app logo dropdown (`location: "app"`) or the game context menu (`location: "game"`); each opens a screen or runs an action. |
| `translations` | no | Plugin-owned labels keyed by locale and source text. |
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
Store:       Login() -> Credentials                 Core stores the encrypted session
Store:       UseCredentials(credentials)              Core refreshes OAuth first when declared
Store:       ListOwnedGames() -> []*game.Game         Core persists the rows
Game data:   AddGameData(gameID, update)                Core patches and returns updated view
Game data:   GetGameData(gameID[, namespace])           Core returns a full or selected view
Launch config: GetGameLaunch(gameID)                     Core reads saved launch settings
Launch config: AddGameLaunch(gameID, patch)              Core updates saved settings (never starts)
Refresh:     RefreshGameData(ctx, gameID)               Core calls it when its data expires
Store action LaunchCommand -> program + arguments       Core executes the process
Files:       Search()/ReadFile()                         Core brokers disk access
Settings:    WithSettings(map[string]string)             Core resolves and injects settings
```

`GameDataUpdate.Fields` writes the caller's plugin namespace. `Game` patches
standard game properties; `Plugins` patches one or more named plugin namespaces.
Fields omitted from an update stay unchanged. A JSON null resets a field
(SQL NULL in `Game`, key removal in a plugin namespace). `AddGameData` returns
the complete updated view. A plugin can read the whole game view or select one
namespace. Namespaces organize stored data; they do not limit
which plugin may read or write it. The API does not expose a database handle.

Two consequences matter for plugin authors:

- **Return an error instead of guessing.** A failed refresh leaves the last
  stored values available and is reported through Playnux's plugin error flow.
- **Do not keep global mutable state.** The Core may build more than one
  configured value through `WithSettings`; return a copy instead of mutating a
  shared variable.

## Plugin pages

A plugin page is an HTML asset inside the package. The manifest points to it by
relative path (`screens[].page` or `propertyTabs[].page`, for example
`pages/status.html`); HTML, CSS, and JavaScript are never sent through the Go
API. Plugins without UI declare no screen or page. CSS and JavaScript are
optional and stay beside the HTML, referenced by relative URL. The SDK validator
checks that each declared page file exists. Your package build must include the
page folder with the manifest.

The System serves the page from `/plugin-page/<pluginID>/<path>` and injects
the shared runtime (`/plugin-runtime/v1/playnux-plugin.js` and `.css`). A page
opens embedded inside the current window in the plugin settings panel (screens
without `gameScoped`), a game Properties tab (`propertyTabs[].page`), or the
dialog from a menu/context action (`menuActions[].screenId`). The frame is
sandboxed with `allow-scripts allow-forms` and without `allow-same-origin`; it
cannot access the main window DOM. Its content policy allows HTTPS requests,
external HTTPS iframes, and local `127.0.0.1`/`localhost` servers. The page
calls only declared actions through `Playnux.run`; System validates the action
with the Core dispatcher.

Keep these four layers separate when building a plugin with pages:

| Layer | What it is | Where it lives |
| --- | --- | --- |
| Backend Go API | Interfaces the Core calls and injects into the `.so`: `GameDataAPI` (`GetGameData`/`AddGameData`), `GameLaunchAPI` (`GetGameLaunch`/`AddGameLaunch`), `ActionHandler.RunAction`, store/artwork/filesystem contracts. Returns data/commands/errors, never HTML strings. | Plugin Go code + `pluginapi` contracts |
| Page HTML API | `window.Playnux` inside the sandboxed page: `context`, `language`, `t`, `tokens`, `run`, `getGameData`/`addGameData`, `getGameLaunch`/`addGameLaunch`, `getPluginSettings`/`savePluginSettings`/`clearPluginSettings`, `pickGameExecutable`/`pickDirectory`, and optional `ui` components/`pickOne`. Typed by `contracts/plugin-page.d.ts`. | Plugin HTML/CSS/JS assets |
| Manifest declarations | `plugin.json` (embedded and returned by `Manifest()`): identity, capabilities, settings, `screens[].page`, `propertyTabs[].page`, `menuActions`, action IDs. | `plugin.json` + `Manifest()` |
| Core/System operations | Persisting game data, reading/writing launch configuration, executing launch/install/uninstall commands, authentication/session handling, hosting assets/frames/dialogs, theme tokens. | Playnux Core and UI |

A search/picker action returns a JSON array of `UIOption` objects
(`id`, `title`, optional `thumbnail`, `value`). The page receives it from
`Playnux.run` (the value may arrive as a JSON string; parse it when needed) and
can use the token-based `Playnux.ui.pickOne`, `Playnux.ui.list`, or its own
DOM/list. Official plugins use the System tokens `--pnx-*` and `.pnx-*` classes;
third-party plugins may override tokens or write their own CSS. System injects
the active theme tokens as `:root` variables in the page. See
[Plugin page tokens](THEMES.md#plugin-page-tokens) and the
[HTML page example](../templates/plugins/misc/example-page/).

| Token group | Examples |
| --- | --- |
| Colors | `--pnx-color-bg`, `--pnx-color-surface`, `--pnx-color-surface-soft`, `--pnx-color-text`, `--pnx-color-text-strong`, `--pnx-color-text-muted`, `--pnx-color-border`, `--pnx-color-accent`, `--pnx-color-accent-text`, `--pnx-color-error*`, `--pnx-color-success*`, `--pnx-color-warning*`, `--pnx-color-focus` |
| Typography | `--pnx-font-family`, `--pnx-font-size-xs`…`xl`, `--pnx-font-weight-normal`, `--pnx-font-weight-strong`, `--pnx-line-height` |
| Layout | `--pnx-space-1`…`8`, `--pnx-radius-sm`/`md`/`lg`/`pill`, `--pnx-control-height`, `--pnx-button-height`, `--pnx-focus-ring`, `--pnx-transition-fast` |
| Classes | `.pnx-button` (`--primary`, `--ghost`, `--danger`), `.pnx-field` (`__label`, `__hint`, `__error`), `.pnx-input`, `.pnx-select`, `.pnx-textarea`, `.pnx-checkbox`, `.pnx-list`, `.pnx-card` (`__title`, `__subtitle`, `__body`, `__image`), `.pnx-status` (`--success`, `--error`), `dialog.pnx-picker` |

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

## Actions and menus

Declare every operation the UI or a plugin page may call under `actions`.
Action IDs are namespaced with the plugin ID: `<id>.<action>`.

| `type` | Dispatch | Result |
| --- | --- | --- |
| `plugin` | `ActionHandler.RunAction(ctx, actionID, args)` | JSON value. |
| `search` | `ActionHandler.RunAction(ctx, actionID, args)` | JSON array of `UIOption` (`id`, `title`, optional `thumbnail`, `value`). |
| `login` | Core store login for the plugin ID. | JSON `{"connected": true, "games": N}`. |
| `detect_account` | Core account detection for the plugin ID. | JSON `{"account_id": "..."}`. |

`Playnux.run` (page) and `Host.RunPluginAction` (System UI) are the only
execution path. The UI does not know what the plugin does; the plugin validates
its own arguments and returns structured JSON. Core rejects IDs without the
plugin namespace, actions not declared in the manifest, and malformed JSON.

`menuActions.location` has exactly two values: `"app"` adds the entry to the app
logo dropdown, and `"game"` adds it to the game context menu. Each entry sets
either `screenId` (a screen with a `page`; `"game"` entries must reference a
`gameScoped: true` screen) or `actionId` (a declared action).

## Settings

```json
{
  "key": "api_key",
  "secret": true,
  "required": true,
  "default": ""
}
```

The manifest only declares which keys are stored. System encrypts `secret: true`
values, keeps an existing secret when a save sends an empty value, and resolves
defaults. The plugin receives values in `WithSettings`; it never reads the
vault. A plugin page edits values through the bridge:

```js
const settings = await Playnux.getPluginSettings(); // { configured, values, saved }
await Playnux.savePluginSettings({ account_id, api_key });
await Playnux.clearPluginSettings();
```

Saving store settings triggers the normal Core sync. The plugin page owns labels,
help text, validation messages, and layout.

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

The plugin owns its login flow. It can open the generic login window through
`LoginUI`, finish OAuth/cookies/device flow/API key login itself, and returns
only its own `store.Credentials` to the Core. The Core encrypts and persists
the package under the registered provider ID, injects it back through
`UseCredentials`, and never lets a plugin choose another provider's session.

- `store.Credentials` fields: `AccountID`, `AccessToken`, `RefreshToken`,
  `ExpiresAt`, `Cookies`, `APIKey`, and `Extension` (versioned plugin-specific
  JSON). The refresh token is stripped before `UseCredentials`.
- `LoginProvider.Login(ctx, ui)` performs the interactive flow. Use
  `ui.OpenWebLogin(ctx, WebLoginSpec{URL, CookieNames, RedirectURLPrefix})`
  for a web login; plugins may implement their own flow instead.
- `OAuthRefresher.OAuthRefreshSpec()` is optional. When it returns `(spec, true)`,
  the Core renews an expired access token over HTTP, persists the rotated
  refresh token atomically, and hands only standard credentials to
  `UseCredentials`. If the provider does not fit declarative OAuth, the plugin
  renews its own session and returns `UpdatedCredentials()` after
  `ListOwnedGames`.
- `store.CredentialsSnapshotter.UpdatedCredentials()` returns rotated
  credentials after sync; the Core merges missing fields with the stored
  session.
- `store.AccountIDValidator`, `AccountIDAuthenticator`, and
  `LocalAccountDetector` support public-ID flows (for example SteamID64).
- Never create a separate credentials file, never pass the Core's local
  encryption key to a plugin, and never request a public credentials API.

Small standard OAuth example (plugin side):

```go
func (p *Provider) Login(ctx context.Context, ui store.LoginUI) (store.Credentials, error) {
    result, err := ui.OpenWebLogin(ctx, store.WebLoginSpec{
        URL: "https://accounts.example/authorize?client_id=...&response_type=code",
        RedirectURLPrefix: "https://accounts.example/callback",
    })
    if err != nil { return store.Credentials{}, err }
    code := loginflow.ExtractAuthorizationCode(result) // or your own parser
    return p.exchangeCode(ctx, code)                     // returns Credentials
}

func (p *Provider) OAuthRefreshSpec() (store.OAuthRefreshSpec, bool) {
    return store.OAuthRefreshSpec{
        URL: "https://accounts.example/token", HTTPMethod: http.MethodPost,
        ClientID: p.clientID, BasicAuth: true,
    }, true
}
```

Custom cookie/API-key login needs no OAuth spec: perform the web login or read
the API key, return `Credentials{Cookies: ..., APIKey: ...}` from `Login`, and
validate them in `UseCredentials`. The Core stores the package and calls
`ListOwnedGames`.

## Store contract

```go
type StoreProvider interface {
    ID() string
    Name() string
    UseCredentials(ctx context.Context, credentials Credentials) error
    ListOwnedGames(ctx context.Context) ([]*game.Game, error)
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
| `store.LoginProvider` | `Login(ctx, ui LoginUI) (Credentials, error)` | Run the plugin's interactive login. |
| `store.LoginAvailability` | `LoginUnavailableReason() string` | Explain why interactive login is unavailable. |
| `store.OAuthRefresher` | `OAuthRefreshSpec() (OAuthRefreshSpec, bool)` | Declarative OAuth refresh in the Core. |
| `store.CredentialsSnapshotter` | `UpdatedCredentials() Credentials` | Return rotated credentials after sync. |
| `store.InstalledImporter` | `FetchInstalled(ctx)` | Import only installed games. |
| `store.AccountIDAuthenticator` | `AuthenticateAccountID(ctx, id)` | Connect by public account ID. |
| `store.AccountIDValidator` | `ValidateAccountID(id)` | Validate public account ID format. |
| `store.LocalAccountDetector` | `DetectLocalAccountID()` | Read public ID from installed client. |
| `store.InstallLocator` | `LocateInstall(gameID)` | Report install directory and executable. |
| `store.TrailerProvider` | `TrailerSources(ctx, gameID, highQuality)` | Report trailer URLs. |
| `store.FullLibraryProvider` | `SyncIsAuthoritative() bool` | A sync is the whole account. |
| `store.UnifiableProvider` | `Unifiable() bool` | Games can merge with other sources. |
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
See [Artwork APIs](GAME-DATA.md#artwork) and the full read/write contract in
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
