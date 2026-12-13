# Playnux SDK

Contracts, runnable examples, and packaging for Playnux plugins and themes. This
repository is **not** the catalog and does **not** install anything by itself.

- [**Playnux**](https://github.com/playnux-launcher/Playnux): the application and the stable plugin API (`github.com/playnux/core`).
- [**Playnux-Catalog**](https://github.com/playnux-launcher/playnux-catalog): the central `registry.json` plus the CI that validates
  versions and SHA-256 hashes.
- [**Playnux-Plugins**](https://github.com/playnux-launcher/playnux-plugins): the larger collection of official plugins, split by domain.
- [**Playnux-SDK**](https://github.com/playnux-launcher/playnux-SDK) (here): documentation, small complete examples, and `make pack`.

## What a plugin is

A Playnux plugin is **not** an application. It is a Go package compiled as a
shared library (`.so`) that the Core opens at runtime. The plugin receives game
data and capabilities from the Core, returns values or commands, and never owns
the window, the database, or the user's credentials.

| Package | Contains | Runs where |
| --- | --- | --- |
| Native plugin | `plugin.json` + `plugin.so` | Inside the Playnux process, behind the plugin API |
| Theme | `plugin.json` + HTML/CSS/JS or a single CSS file | In an isolated frame or as a stylesheet |

The plugin returns data, describes actions, and asks for permissions; the Core
persists, executes, and decides. See
[How a plugin communicates with the Core](docs/CONTRACTS.md#how-a-plugin-communicates-with-the-core)
for the rules behind that split.

## Quick start

You need Go 1.26.0 or newer and Node.js 22 or newer (the packer is a Node
script). To copy an example, edit it, and produce an installable zip:

```bash
cp -r templates/example-store my-plugin
# edit plugin.json, main.go, and go.mod
make check                              # validate every template
make pack DIR=my-plugin                 # dist/my-plugin-<version>.zip + SHA-256
```

`make pack` validates `plugin.json`, compiles `plugin.so` with
`-tags gtk3,production`, packages the files, and prints the SHA-256 used in the
catalog pull request. The complete release flow is in
[Publishing](docs/PUBLISHING.md).

The runnable [`example-connection`](templates/example-connection/) shows
settings, brokered filesystem access, game-data reads and writes, expiration,
and the full plugin-to-Core lifecycle. Its walkthrough is in
[`docs/PLUGIN-CONNECTION.md`](docs/PLUGIN-CONNECTION.md).

## The smallest native plugin

A native plugin needs three things: a `main` package, an exported
`NewPlugin() pluginapi.Plugin`, and a manifest that matches `plugin.json`.

```go
package main

import "github.com/playnux/core/plugins/api"

// The loader calls exactly this function after opening plugin.so.
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

type Plugin struct{}

// Manifest is the identity the Core validates before registering the plugin.
// Keep it byte-for-byte consistent with plugin.json.
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        APIVersion:  pluginapi.SupportedAPIVersion, // always 2 today
        ID:          "hello-plugin",                // lowercase, immutable
        Name:        "Hello Plugin",
        Version:     "1.0.0",                       // exact SemVer
        Kind:        pluginapi.KindUtility,
        Description: "The smallest useful plugin.",
    }
}
```

```json
{
  "apiVersion": 2,
  "id": "hello-plugin",
  "name": "Hello Plugin",
  "version": "1.0.0",
  "description": "The smallest useful plugin.",
  "kind": "utility"
}
```

That plugin does nothing yet. Each contract below adds one capability at a time.

## Where each kind is specified

| Kind | Contract | Reference |
| --- | --- | --- |
| Store | `store.StoreProvider`: authenticate, return games, describe launch/install commands | [Store contract](docs/CONTRACTS.md#store-contract) |
| Metadata, compatibility, or utility | `GameDataAPIConsumer` and manifest fields; use `ConfigurablePlugin` for settings and `GameDataRefresher` for expiring data | [Game data API](docs/GAME-DATA.md) |
| Artwork search or artwork metadata | `ArtworkAPIConsumer`, `ArtworkActionProvider`, and `GameDataAPI` | [Artwork APIs](docs/ARTWORK.md) |
| Theme | HTML/CSS/JS frontend or a stylesheet | [Theme frontends](docs/THEMES.md) |

Settings, slots and fields, disk access, capabilities, and every `plugin.json`
field are in [Contracts](docs/CONTRACTS.md). The read/write game-data contract is
detailed in [Game data API](docs/GAME-DATA.md). Each contract has a working
provider in `templates/`; start from the one closest to your idea.

## Building something that loads

Every native plugin is `package main`, exports `NewPlugin() pluginapi.Plugin`,
and is compiled as a Go plugin:

```bash
go build -trimpath -tags 'gtk3,production' -buildmode=plugin -o plugin.so .
```

Go's `plugin.Open` is not a stable cross-compiler ABI. For an installed plugin to
load, it must use:

- the **same Go toolchain version** as the Playnux binary;
- the same `GOOS`/architecture (currently Linux, for example `linux/amd64`);
- the same `github.com/playnux/core` source or version;
- the same `go` directive as the app module, because it selects `DefaultGODEBUG`
  defaults that participate in the package hash;
- the same build tags and flags;
- matching `-trimpath` settings on both builds. Official app and plugin builds
  use `-trimpath` so their separate CI checkout paths do not affect package hashes.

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

## Trying an example locally

Use an isolated data folder so the test does not touch your library:

```bash
export PLAYNUX_PLUGIN_DIR=/tmp/playnux-sdk-test/plugins
export XDG_DATA_HOME=/tmp/playnux-sdk-test/data
export XDG_CONFIG_HOME=/tmp/playnux-sdk-test/config
```

Install the zip from the Plugins screen, or unpack it under
`$PLAYNUX_PLUGIN_DIR/<id>/`, restart Playnux, and confirm it in
**Settings → Plugins and stores**. Themes are installed under the sibling
`themes/` folder (`~/.local/share/playnux/themes/<id>/` by default).

## Runnable examples

| Example | Shows |
| --- | --- |
| [`example-store`](templates/example-store/) | A local demo library, capabilities, and launch/install/uninstall commands. |
| [`example-metadata`](templates/example-metadata/) | An offline provider that patches standard game fields through `GameDataAPI` without automatic expiry. |
| [`example-misc`](templates/example-misc/) | A utility that saves declared compatibility fields in its namespace with a one-day expiry. |
| [`example-connection`](templates/example-connection/) | Settings, brokered filesystem access, game-data reads/writes, expiry, and the plugin-to-Core lifecycle. |
| [`example-theme`](templates/example-theme/) | A minimal HTML theme using the public browser bridge. |
| [`minimal-theme`](templates/minimal-theme/) | The smallest complete theme: one HTML file on the raw bridge. |
| [`minimal-big-picture`](templates/minimal-big-picture/) | The minimum Big Picture: cover grid, controller navigation, hints, and search. |

## Rules for every plugin

- The artifact is a `.zip` with `plugin.json` at the root, `apiVersion: 2`, an
  immutable `id`, and exact SemVer.
- Every update changes the version; the same version never changes its hash.
- The catalog accepts only HTTPS and a SHA-256 of 64 lowercase hex characters.
- A native plugin never receives a refresh token, never opens the disk without
  the `filesystem` capability, never injects HTML/JS, and never self-updates.
- Installation and uninstallation run from the exact command the store returns.

Plugins can read the full game data and patch standard fields or any plugin
namespace through `GameDataAPI`; this does not grant direct database access or
access to another plugin's settings. The complete list is in
[Contracts](docs/CONTRACTS.md#can-x-cannot) and
[`templates/README.md`](templates/README.md).

## Where to go next

- [`docs/CONTRACTS.md`](docs/CONTRACTS.md) — field-by-field manifest, capabilities, settings, slots, files, and each contract.
- [`docs/THEMES.md`](docs/THEMES.md) — theme package, browser API v1, message contract, and the shared runtime.
- [`docs/ARTWORK.md`](docs/ARTWORK.md) — shared plugin artwork picker, downloads, and optimized theme image URLs.
- [`docs/PUBLISHING.md`](docs/PUBLISHING.md) — package, release, catalog PR, and common errors.
- [`templates/README.md`](templates/README.md) — the example index, CAN/CANNOT, and the GitHub Actions release workflow.
