# Playnux SDK

Contracts, runnable examples, and packaging for Playnux plugins and themes. This
repository is **not** the catalog and **does not** install anything by itself.

- **Playnux**: the application and the stable plugin API (`github.com/playnux/core`).
- **Playnux-Catalog**: the central `registry.json` plus the CI that validates
  versions and SHA-256 hashes.
- **Playnux-Plugins**: the larger collection of official plugins, split by domain.
- **Playnux-SDK** (here): documentation, small complete examples, and `make pack`.

## What a plugin is

A Playnux plugin is **not** an application. It is a Go package compiled as a
shared library (`.so`) that the Core opens at runtime. The plugin receives game
data and capabilities from the Core, returns values or commands, and never owns
the window, the database, or the user's credentials.

There are two kinds of package:

| Package | Contains | Runs where |
| --- | --- | --- |
| Native plugin | `plugin.json` + `plugin.so` | Inside the Playnux process, behind the plugin API |
| Theme | `plugin.json` + HTML/CSS/JS or a single CSS file | In an isolated frame or as a stylesheet |

The rest of this document teaches the native API. The browser theme API is in
[`docs/THEMES.md`](docs/THEMES.md).

## The smallest possible plugin

A native plugin needs three things: a `main` package, an exported
`NewPlugin() pluginapi.Plugin`, and a manifest that matches `plugin.json`.

```go
package main

import "github.com/playnux/core/pluginapi"

// The loader calls exactly this function after opening plugin.so.
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

type Plugin struct{}

// Manifest is the identity the Core validates before registering the plugin.
// Keep it byte-for-byte consistent with plugin.json.
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        APIVersion: pluginapi.SupportedAPIVersion, // always 1 today
        ID:         "hello-plugin",                // lowercase, immutable
        Name:       "Hello Plugin",
        Version:    "1.0.0",                        // exact SemVer
        Kind:       pluginapi.KindUtility,
        Description: "The smallest useful plugin.",
    }
}
```

```json
{
  "apiVersion": 1,
  "id": "hello-plugin",
  "name": "Hello Plugin",
  "version": "1.0.0",
  "description": "The smallest useful plugin.",
  "kind": "utility"
}
```

That plugin does nothing yet. The next sections add one capability at a time.

## How the plugin talks to the Core

The Core is the only component that touches the disk, the database, the window,
and the network credentials. A plugin communicates through **interfaces**, never
through imports of the Core implementation:

```text
┌──────────────┐   interface call    ┌──────────────┐
│   Playnux    │ ──────────────────▶ │   plugin.so  │
│    Core      │ ◀────────────────── │  your logic  │
└──────────────┘   return value /    └──────────────┘
                   map / error
```

Three rules follow from that picture:

1. **The plugin returns data; the Core persists it.** A store returns game rows;
   the Core upserts them. A metadata plugin returns values; the Core writes only
   the columns the plugin declared.
2. **The plugin describes an action; the Core executes it.** A store returns a
   program and arguments; the Core runs the command, captures the output, asks
   for confirmation, and shows the error.
3. **The plugin asks; the Core decides.** Filesystem access, settings, and
   metadata writes are capability-gated. A plugin without `filesystem` cannot
   read a file even if it knows the path.

## A store plugin

A store implements `store.StoreProvider`. The minimum useful shape is:

```go
type Plugin struct {
    client  *http.Client // keep request state in the plugin
    token   string       // access token for this session only
}

// Required identity.
func (p *Plugin) ID() string   { return "my-store" }
func (p *Plugin) Name() string { return "My Store" }

// The Core calls Authenticate before syncing. Never write the refresh token
// yourself: the Core owns the vault.
func (p *Plugin) Authenticate(ctx context.Context, auth store.StoreAuth) error {
    p.token = auth.AccessToken
    if p.token == "" {
        return errors.New("sign in to My Store first")
    }
    return nil
}

func (p *Plugin) IsAuthenticated() bool { return p.token != "" }

// FetchLibrary returns every game the account owns, installed or not.
func (p *Plugin) FetchLibrary(ctx context.Context) ([]*models.Game, error) {
    request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.example/games", nil)
    request.Header.Set("Authorization", "Bearer "+p.token)
    response, err := p.client.Do(request)
    if err != nil {
        return nil, fmt.Errorf("list games: %w", err)
    }
    defer response.Body.Close()
    // Decode the API response into []*models.Game. Every row needs GameID,
    // PluginID (this plugin's id), Name, and Source.
    return decodeGames(response.Body)
}

// The Core runs exactly this command. The plugin never starts the process.
func (p *Plugin) LaunchCommand(game *models.Game) (string, []string, error) {
    return "my-store", []string{"--run", game.GameID}, nil
}

func (p *Plugin) InstallCommand(game *models.Game) (string, []string, error) {
    return "my-store", []string{"--install", game.GameID}, nil
}

func (p *Plugin) UninstallCommand(game *models.Game) (string, []string, error) {
    return "my-store", []string{"--uninstall", game.GameID}, nil
}
```

What the Core does with that:

1. Validates `plugin.json` and `Manifest()`.
2. Calls `Authenticate` with the saved `StoreAuth`.
3. Calls `FetchLibrary`, upserts the rows, and assigns internal IDs.
4. Shows the games. When the user presses Play, Install, or Uninstall, it asks
   the plugin for the command, validates the game state, executes the command,
   and reports the result.

A store can add optional interfaces without changing the main contract:

| Interface | Use it when |
| --- | --- |
| `store.LocalProvider` (`IsLocal() bool`) | The source needs no account, such as a folder of `.desktop` files. |
| `store.InstalledImporter` (`FetchInstalled`) | The store can import only installed games without a login. |
| `store.WebAuthenticator` (`WebLogin`) | The login happens in a WebView. |
| `store.CodeExchanger` | The redirect returns an authorization code. |
| `store.CookieAuthenticator` | The session is proven by cookies. |
| `store.TokenRefresher` | OAuth refresh follows a declarative endpoint. |
| `store.InstallLocator` | The Core needs the install directory or executable. |
| `store.FullLibraryProvider` | A sync represents the whole account, so removed games can be hidden. |

## A metadata plugin

Metadata is simpler: the plugin declares which fixed columns it can fill and
returns only those values.

```go
type Plugin struct{ apiKey string }

func (p *Plugin) Fields() []string {
    // These ids come from the Core's metadata catalog. Inventing an id does
    // nothing; the Core only copies declared fields.
    return []string{"description", "release_date", "genres", "developers", "critic_score"}
}

// The Core decrypts the saved secret and passes it here. Do not keep it in a
// package-level variable.
func (p *Plugin) WithSettings(settings map[string]string) pluginapi.MetadataPlugin {
    return &Plugin{apiKey: settings["api_key"]}
}

func (p *Plugin) Configured() bool { return p.apiKey != "" }

func (p *Plugin) Lookup(ctx context.Context, name string) (*pluginapi.Metadata, error) {
    if strings.TrimSpace(name) == "" {
        return nil, pluginapi.ErrMetadataNotFound
    }
    // Call the provider with ctx, a timeout, and HTTPS.
    result, found, err := searchProvider(ctx, p.apiKey, name)
    if err != nil {
        return nil, err // a real failure: the Core keeps other sources working
    }
    if !found {
        return nil, pluginapi.ErrMetadataNotFound // a normal miss
    }
    score := 84
    return &pluginapi.Metadata{
        Description: result.Summary,
        Genres:      result.Genres,
        Developers:  result.Developers,
        CriticScore: &score,
    }, nil
}
```

Rules the Core enforces:

- Only fields returned by `Fields()` are written.
- `ErrMetadataNotFound` means “no match”, not an error notification.
- A failing source does not stop the other metadata sources.
- The plugin never receives or stores the refresh token.

An artwork provider also implements `pluginapi.ArtworkPicker` and declares the
`artwork` capability. `SearchImages` returns options for the picker;
`LookupImage` returns the best URL for a field.

## A compatibility or utility plugin

`CompatibilityPlugin` attaches external values to one game. It is the right
shape for ProtonDB-style ratings, anti-cheat status, or any read-only badge.

```go
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        APIVersion:  pluginapi.SupportedAPIVersion,
        ID:          "my-compat",
        Name:        "My Compatibility",
        Version:     "1.0.0",
        Kind:        pluginapi.KindUtility,
        Capabilities: []pluginapi.Capability{pluginapi.CapabilityCompatibility},
        Slots: []pluginapi.Slot{
            {ID: "compatibility", Label: "Compatibility", Priority: 10},
        },
        DataFields: []pluginapi.PluginDataField{
            {Key: "my_status", Entity: pluginapi.EntityGame, Label: "Status",
                Type: pluginapi.ValueText, Slot: "compatibility", Priority: 10},
            {Key: "my_details", Entity: pluginapi.EntityGame, Label: "Details",
                Type: pluginapi.ValueJSON, Slot: "compatibility", Priority: 20},
        },
    }
}

func (p *Plugin) Lookup(ctx context.Context, game pluginapi.GameRef) (map[string]any, error) {
    return map[string]any{
        "my_status": "Verified",
        "my_details": map[string]any{
            "source": game.PluginID,
            "game":   game.Name,
        },
    }, nil
}
```

The plugin never builds HTML. The manifest says which values exist and where
they belong; the theme decides how to render them.

## Asking the Core for a file

Disk access is a capability, not an import. Declare `filesystem` and receive a
`pluginapi.FileSystem` through the provider's setup hook:

```go
func (p *Plugin) SetFileSystem(fs pluginapi.FileSystem) { p.files = fs }

func (p *Plugin) findConfig(ctx context.Context) ([]byte, error) {
    home, err := p.files.HomeDir()
    if err != nil {
        return nil, err
    }
    matches, err := p.files.Search(ctx, pluginapi.SearchRequest{
        Roots:      []string{filepath.Join(home, ".config", "my-store")},
        Names:      []string{"config.json"},
        MaxDepth:   2,
        Limit:      10,
    })
    if err != nil || len(matches) == 0 {
        return nil, fmt.Errorf("config not found: %w", err)
    }
    return p.files.ReadFile(ctx, matches[0].Path, 1<<20) // 1 MiB
}
```

Core limits: reads up to 4 MiB, search depth 8, 500 results. The plugin must not
fall back to `os.Open`, `os.ReadDir`, or `os.Walk` when this capability exists.

## Settings and UI fields

Settings are declared in `plugin.json` and `Manifest()`; the Core renders the
form. The plugin receives values in `WithSettings`.

```json
{
  "settings": [
    {
      "key": "api_key",
      "label": "API key",
      "type": "password",
      "secret": true,
      "required": true,
      "placeholder": "paste the key",
      "help": "Stored encrypted in Playnux."
    },
    {
      "key": "region",
      "label": "Region",
      "type": "select",
      "default": "eu",
      "options": [
        {"value": "eu", "label": "Europe"},
        {"value": "us", "label": "Americas"}
      ]
    }
  ]
}
```

Field types: `text`, `textarea`, `password`, `number`, `range`, `boolean`,
`select`, `path`. A `secret` value is encrypted by the Core and never returns to
the screen. Saving an empty secret keeps the previous value.

UI data is declared with `slots` and `fields`:

```json
{
  "slots": [{"id": "details-after-about", "label": "Extra", "priority": 10}],
  "fields": [{
    "key": "my_score",
    "entity": "game",
    "label": "Score",
    "type": "score",
    "slot": "details-after-about",
    "priority": 10
  }]
}
```

`entity` is `game`, `library`, or `plugin`. `type` is `text`, `long_text`,
`number`, `score`, `boolean`, `date`, `url`, `list`, or `json`. A slot the theme
does not reserve falls back to the end of the description.

## Themes

A theme is a package with `plugin.json` and either a CSS file or an HTML entry.
An HTML theme owns List, Grid, and Big Picture inside an isolated frame. It
receives a public game snapshot and sends validated actions back to the host.

```json
{
  "apiVersion": 1,
  "id": "my-theme",
  "name": "My Theme",
  "version": "1.0.0",
  "kind": "theme",
  "entry": "index.html",
  "style": "theme.css",
  "surface": "both"
}
```

`surface` is `app`, `big-picture`, or `both`. A CSS-only theme styles the built-in
interface; `entry` is optional. Read [`docs/THEMES.md`](docs/THEMES.md) for the
message contract, every public game field, and the complete action list.

## Native ABI

Every native plugin is `package main`, exports `NewPlugin() pluginapi.Plugin`,
and is compiled as a Go plugin:

```bash
go build -tags 'gtk3,production' -buildmode=plugin -o plugin.so .
```

The package ZIP contains `plugin.json` at the root, `plugin.so`, and optionally
`README.md`. `make pack` adds the same build tags by default.

Go's `plugin.Open` is not a stable cross-compiler ABI. For an installed plugin to
load, it must use:

- the **same Go toolchain version** as the Playnux binary;
- the same `GOOS`/architecture (currently Linux, for example `linux/amd64`);
- the same `github.com/playnux/core` source or version;
- the same `go` directive as the app module, because it selects `DefaultGODEBUG`
  defaults that participate in the package hash;
- the same build tags and flags;
- the same physical checkout path for the Core, or an identical `-trimpath` on
  both builds.

When those differ, `plugin.Open` fails with a package-hash or “different version
of package” error. The plugin is loaded into the process and cannot be unloaded:
restart Playnux after replacing a `.so`.

The examples use a relative `replace` to the Core checkout:

```text
templates/example-store/go.mod
  require github.com/playnux/core v0.0.0
  replace github.com/playnux/core => ../../../Playnux/core
```

That path only works inside a Playnux-Project checkout. In a standalone plugin
repository, point it at your local Core checkout or a tagged API version and
build with the same toolchain as the app.

## Packaging

```bash
make check                 # validate every example
make pack DIR=my-plugin    # validate, compile, package, and print the SHA-256
```

The packer runs `go build -tags gtk3,production -buildmode=plugin -o stage/plugin.so .`
inside the folder, then adds `plugin.json` and the README. Override the tags with
`PLAYNUX_GO_TAGS` only when testing a differently built app.

For a verifiable local install, use an isolated data folder:

```bash
export PLAYNUX_PLUGIN_DIR=/tmp/playnux-sdk-test/plugins
export XDG_DATA_HOME=/tmp/playnux-sdk-test/data
export XDG_CONFIG_HOME=/tmp/playnux-sdk-test/config
```

Install the ZIP from the Plugins screen, or unpack it under
`$PLAYNUX_PLUGIN_DIR/<id>/`, restart Playnux, and confirm it in
**Settings → Plugins and stores**. Themes are installed under the sibling
`themes/` folder.

## Repository layout advice

An SDK-style plugin keeps one folder per plugin:

```text
my-plugin/
├── plugin.json
├── go.mod
├── main.go        # NewPlugin, Manifest, and the domain methods
└── README.md
```

A larger repository uses one module and one command per plugin, so the domain
code stays reusable:

```text
Playnux-Plugins/
├── go.mod                         # module github.com/playnux/plugins
├── cmd/steam/main.go              # package main: NewPlugin + --manifest
├── stores/steam/                  # package steam: the StoreProvider
├── metadata/igdb/                 # package igdb: the MetadataPlugin
└── Makefile                       # builds each command into dist/<id>/
```

`cmd/steam/main.go` imports `github.com/playnux/plugins/stores/steam` and returns
`steam.NewProvider()` from `NewPlugin`. The loader only sees the built
`plugin.so` and its adjacent `plugin.json`; the source layout is your choice.

## Runnable examples

The `templates/` folder contains complete, installable examples. They are
optional references; the contracts above are the source of truth.

| Example | Shows |
| --- | --- |
| [`example-store`](templates/example-store/) | A local demo library, capabilities, and launch/install/uninstall commands. |
| [`example-metadata`](templates/example-metadata/) | An offline metadata lookup with declared fields and not-found handling. |
| [`example-misc`](templates/example-misc/) | A compatibility plugin with a text field and a structured JSON field. |
| [`example-theme`](templates/example-theme/) | A minimal HTML theme using the public browser bridge. |

## Rules for every plugin

- The artifact is a `.zip` with `plugin.json` at the root.
- `plugin.json` declares `apiVersion: 1`; the Core refuses a missing or newer
  contract version.
- `id` is unique and immutable; `version` is exact SemVer.
- Every update changes the version. The same version never changes its hash.
- The catalog accepts only HTTPS and a SHA-256 of 64 lowercase hex characters.
- A native plugin never receives a refresh token, never opens the disk without
  `filesystem`, never injects HTML/JS, and never self-updates.
- Installation and uninstallation are executed by the Core from the exact
  command the store returns.
- A theme frontend runs browser code in an isolated frame and uses the public
  theme API for data and actions.

Read [`docs/CONTRACTS.md`](docs/CONTRACTS.md) for the field-by-field manifest
reference and [`docs/PUBLISHING.md`](docs/PUBLISHING.md) for the release flow.
