# Plugin and theme examples

Each folder is a ready-to-copy example. The native folders contain
`main.go`, `plugin.json`, `go.mod`, and a README; the theme contains its
frontend assets and README. Copy one folder to its own module, edit it, run
`make pack DIR=...`, and publish the `.zip` in your Release.

| Folder | Category | Shows |
| --- | --- | --- |
| [`example-store/`](example-store/) | `store` | local demo library, capabilities, launch/install/uninstall commands executed by the Core, and clear errors |
| [`example-metadata/`](example-metadata/) | `metadata` | offline game-data enrichment by title with no automatic expiry |
| [`example-misc/`](example-misc/) | `utility` | dynamic compatibility fields stored in the plugin namespace with a one-day expiry |
| [`example-connection/`](example-connection/) | `utility` | settings, brokered filesystem access, game-data reads/writes, expiration, and the complete plugin-to-Core lifecycle |
| [`example-theme/`](example-theme/) | `theme` | A complete List, Grid, and Big Picture interface on the public theme API |
| [`minimal-theme/`](minimal-theme/) | `theme` | The smallest complete theme: one HTML file on the raw bridge, no runtime |
| [`minimal-big-picture/`](minimal-big-picture/) | `theme` | The minimum Big Picture: cover grid, controller navigation, hints, and search |

## What a plugin CAN do

- Be a `main` package that exports `NewPlugin() pluginapi.Plugin` and is compiled
  with `-buildmode=plugin`; Playnux does not import the plugin code.
- Declare `Manifest()` with `apiVersion`, `id`, `name`, `version`, `kind`, `capabilities`,
  `settings`, `slots`, and `fields`. The UI builds the screen from it.
- Request files from the Core via `pluginapi.FileSystem` (`HomeDir`, `ReadFile`,
  `Search`). The Core applies limits and returns only what was requested.
- Implement a domain contract:
  - store: `store.StoreProvider` (with required `InstallCommand`/
    `UninstallCommand`) and optional capabilities such as `LocalLibrary`,
    `EmulationLibrary`, `InstalledImporter`, `WebAuthenticator`;
  - game data: `pluginapi.GameDataAPIConsumer` receives `GameDataAPI`; implement
    `GameDataRefresher` when the plugin can refresh its data;
  - artwork: `pluginapi.ArtworkAPI` handles downloads and shared candidate selection;
  - utility: `pluginapi.Plugin` plus the capabilities it declares.
- Declare typed settings fields (`text`, `password`, `number`, `range`,
  `boolean`, `select`, `path`, `textarea`). The theme renders the controls; the
  plugin never sends HTML.
- Declare `slots` and `fields` for the details screen. `fields` describes the
  plugin data the UI can render; write values through `GameDataAPI`. If the theme
  does not know the slot, the Core appends the content to the end of the description.
- Make HTTPS requests to the store/source API with a timeout.
- Provide the exact install and uninstall commands for games; the Core executes
  them and records the result.

## What a plugin CANNOT do

- Open, list, or watch the disk on its own when a Core capability exists. No
  scanning `$HOME` without the broker.
- Receive or store a refresh token. The Core refreshes OAuth and provides only the
  access token; secrets are encrypted and never return to the UI.
- Inject HTML, global CSS, or JavaScript into the Playnux interface.
- Open or modify the database directly, change another plugin's settings, or
  access files except through the Core's filesystem interface.
- Download and run binaries on its own, ignore the catalog SHA-256, or self-update.
- Declare a capability it does not use to gain extra access.
- Reuse another project's `id` or publish the same version with another hash.
- Collect user data without a clear screen and consent.

## Themes

A theme can provide an HTML entry with bundled JavaScript, CSS, and assets,
or a CSS preset for the built-in frontend. The package needs `plugin.json` with
`kind: "theme"`; `entry` is optional for a CSS-only theme. See the
[theme frontend contract](../docs/THEMES.md) for the message format, public game
fields, actions, and the fixed System boundary.

A theme owns List, Grid, and Big Picture inside an isolated frame. It never
imports the Core, receives credentials, or runs commands. Requests for plugin
data are explicit per selected game, and the host validates every action.

## How `plugin.json` relates to the code

`plugin.json` is the manifest packaged in the artifact. The Go plugin implements
`Manifest()` returning the same values. The catalog publishes the `.zip` with
`plugin.json` and `plugin.so`; the Core opens the `.so` at runtime and validates
the manifest before registering. If the two diverge, the package is invalid.

## How the manifest becomes a screen

1. The Core registers the plugin and validates the manifest (`Manifest.Validate`).
2. `GetPlugins()` returns the manifests; the frontend builds navigation and the
   form.
3. `secret` fields are stored encrypted. When reopened, the UI receives an empty
   value and the Core injects the real value only into the configured plugin's
   `WithSettings` copy.
4. The Core injects `GameDataAPI` into plugins that implement
   `GameDataAPIConsumer`; plugins read and write through that interface.
5. Slots known to the theme are filled; the rest use the fallback.

## Publishing with GitHub Actions

Copy [`github-actions-release.yml`](github-actions-release.yml) to
`.github/workflows/release.yml` in your plugin repository. A `v*` tag builds
`plugin.so` (when the folder has a `go.mod`), creates the zip, writes
`SHA256SUMS`, and publishes the GitHub Release. Keep `GO_VERSION` and `PLAYNUX_GO_TAGS` equal to the
Go toolchain and tags used by the Playnux release: `plugin.Open` rejects a `.so`
built with a different toolchain or with different tags.

## Publishing to the catalog

`plugin.json` **does not** go alone to the catalog. The catalog points to the
Release artifact (`.zip`) and its SHA-256. See
[`../CONTRIBUTING.md`](../CONTRIBUTING.md).
