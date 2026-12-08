# Playnux SDK Contracts

This document is the short reference. Every template README contains the
corresponding Go skeleton.

## Package

```text
my-plugin.zip
├── plugin.json        # or theme.json, always at the root
├── plugin.so          # Go plugin compiled for runtime
├── theme.css          # theme
└── README.md          # optional
```

The SHA-256 is for the whole `.zip`, not for internal files.

Every Go plugin is `package main` and exports `NewPlugin() pluginapi.Plugin`.
Playnux opens the `plugin.so` with the plugin loader; the plugin is not imported
into the main binary. The `.so` must be compiled with the same Go version as
Playnux and against the same version of `github.com/playnux/core`.

## plugin.json

```json
{
  "apiVersion": 1,
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "description": "One sentence.",
  "kind": "store | metadata | compatibility | utility",
  "capabilities": ["library", "filesystem"],
  "settings": [],
  "slots": [],
  "fields": []
}
```

| Field | Required | Rule |
| --- | --- | --- |
| `apiVersion` | yes | contract version; must be `1` for the current Playnux |
| `id` | yes | unique, lowercase, numbers, `.`, `-`, `_` |
| `name` | yes | up to 80 characters |
| `version` | yes | exact SemVer, without `v` |
| `kind` | yes | `store`, `metadata`, `compatibility`, or `utility` |
| `capabilities` | no | only the ones the plugin actually uses |
| `settings` | no | fields for the settings screen |
| `slots` | no | UI areas the plugin wants to occupy |
| `fields` | no | extra values persisted per game/library/plugin |

The Go plugin returns the same values from `pluginapi.Manifest()`, including
`APIVersion: pluginapi.SupportedAPIVersion`. Playnux reads `plugin.json` before
opening the `.so`, rejects a missing or newer `apiVersion`, and refuses a package
whose manifest id or version differs from the compiled plugin.

### Catalog categories

The catalog uses `category`; the manifest uses `kind`:

| `kind` | `category` | Main contract |
| --- | --- | --- |
| `store` | `store` | `store.StoreProvider` |
| `metadata` | `metadata` | `pluginapi.MetadataPlugin` |
| `compatibility` | `misc` | `pluginapi.CompatibilityPlugin` |
| `utility` | `misc` | `pluginapi.Plugin` plus capabilities |
| — | `theme` | `theme.json` |

The `store.StoreProvider` contract requires `LaunchCommand`, `InstallCommand`,
and `UninstallCommand`: the store reports the exact command and the Core executes
it. The plugin does not download, install, or delete files on its own.

## Capabilities

| Capability | Gives the plugin | Does not give |
| --- | --- | --- |
| `library` | game list, synchronization | disk access |
| `launch` | launch command | free shell |
| `install` | exact installation command | downloading or running an installer itself |
| `uninstall` | exact uninstallation command | deleting files itself |
| `local_library` | local folders and selection | scanning the disk without the broker |
| `emulators` | emulator catalog/profiles | running an emulator without a command |
| `info` | textual metadata | writing columns outside the contract |
| `artwork` | covers, backgrounds, logos | writing images to disk |
| `compatibility` | per-game values | building HTML |
| `anti_cheat` | anti-cheat status | inspecting processes |
| `web_login` | official login window | reading passwords/cookies outside the Core |
| `filesystem` | `pluginapi.FileSystem` | `os.Open`/`ReadDir`/`Walk` |

## Settings (`settings`)

```json
{
  "key": "api_key",
  "label": "API key",
  "type": "password",
  "secret": true,
  "required": true,
  "placeholder": "paste the key",
  "help": "Stored encrypted.",
  "help_url": "https://...",
  "default": "",
  "options": [{"value": "en", "label": "English"}],
  "min": 5, "max": 240, "step": 5
}
```

Types: `text`, `textarea`, `password`, `number`, `range`, `boolean`, `select`,
`path`. `select` requires `options`; `range` requires `min < max`.

- A `secret: true` field is encrypted in the Core and comes back empty to the UI.
- The plugin receives values in `WithSettings` and never reads the vault.
- Saving an empty secret field keeps the previous value.

## Slots and fields

```json
"slots": [{"id": "details-after-about", "label": "Extra", "priority": 10}],
"fields": [{
  "key": "my_score", "entity": "game", "label": "Score",
  "type": "score", "slot": "details-after-about", "priority": 10
}]
```

- `entity`: `game`, `library`, or `plugin`.
- `type`: `text`, `long_text`, `number`, `score`, `boolean`, `date`, `url`,
  `list`, `json`.
- `slot` must exist in `slots`.
- A slot the theme does not know falls back to the end of the description.

## Files

```go
files, err := fs.Search(ctx, pluginapi.SearchRequest{
    Roots: []string{dir}, Names: []string{"config.json"},
    Extensions: []string{".json"}, MaxDepth: 2, Limit: 100,
})
data, err := fs.ReadFile(ctx, files[0].Path, 1<<20)
```

Core limits: 4 MiB per read, depth 8, 500 results per search.
`HomeDir()` returns the home directory without the plugin calling the OS.

## Authentication

- The Core stores the encrypted refresh token and refreshes OAuth.
- The plugin only receives the access token in `Authenticate`.
- Store secrets are `store.StoreAuth`/`StoreProvider`; do not invent a
  credentials file.
- `WebAuthenticator` is optional and describes the login window. Use
  `WebLoginSpec.TokenCookies` when the access token arrives in a cookie.
- `CodeExchanger` and `TokenRefresher` are optional. The store only declares
  `CodeExchangeSpec`/`TokenRefreshSpec` (URL, method, client id, and format); the
  Core sends the request and persists the tokens. The refresh token never enters
  the plugin.
- `CookieAuthenticator` turns captured cookies into `StoreAuth`.
- Never call the token endpoint yourself and never store a refresh token.

## Theme (`theme.json`)

```json
{
  "id": "my-theme", "name": "My Theme", "version": "1.0.0",
  "author": "You", "license": "MIT",
  "entry": "theme.css", "preview": "preview.png",
  "slots": ["compatibility"],
  "variables": {"--bg": "#0b0d12", "--accent": "#7dd3fc"}
}
```

A theme is only CSS/fonts/images. No JS, no network, no database.

## CAN x CANNOT

CAN: declare capabilities and settings, request searches/reads from the Core, call
the source's own API over HTTPS with a timeout, return metadata/artwork by URL, add
fields and slots, use the current access token, and provide the exact
install/uninstall commands for the Core to execute.

CANNOT: open the disk on its own when a broker exists, receive a refresh token,
inject global HTML/JS/CSS, modify another plugin's database/config, download and
run binaries, self-update, ignore the catalog hash, reuse an id, republish the same
version with another hash, or collect data without consent.
