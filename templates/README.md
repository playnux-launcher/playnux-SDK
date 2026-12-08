# Plugin and theme examples

Each folder is a ready-to-copy **base template**. It contains the manifest and a
README with the contract skeleton. Copy it, edit it, run `make pack DIR=...`, and
publish the `.zip` in your Release.

| Folder | Category | Shows |
| --- | --- | --- |
| [`example-store/`](example-store/) | `store` | library, web login, installation, launch, and file requests to the Core |
| [`example-metadata/`](example-metadata/) | `metadata` | metadata, artwork, and settings with a secret |
| [`example-misc/`](example-misc/) | `misc` | custom plugin with settings and file access |
| [`example-theme/`](example-theme/) | `theme` | visual package without JavaScript |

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
  - metadata: `pluginapi.MetadataPlugin` (+ `ArtworkPicker`);
  - compatibility: `pluginapi.CompatibilityPlugin`;
  - misc: `pluginapi.Plugin` plus the capabilities it declares.
- Declare typed settings fields (`text`, `password`, `number`, `range`,
  `boolean`, `select`, `path`, `textarea`). The theme renders the controls; the
  plugin never sends HTML.
- Declare `slots` and `fields` for the details screen. If the theme does not know
  the slot, the Core appends the content to the end of the description.
- Make HTTPS requests to the store/source API with a timeout.
- Provide the exact install and uninstall commands for games; the Core executes
  them and records the result.

## What a plugin CANNOT do

- Open, list, or watch the disk on its own when a Core capability exists. No
  scanning `$HOME` without the broker.
- Receive or store a refresh token. The Core refreshes OAuth and provides only the
  access token; secrets are encrypted and never return to the UI.
- Inject HTML, global CSS, or JavaScript into the Playnux interface.
- Modify the database, another plugin's settings, or files outside its data
  directory.
- Download and run binaries on its own, ignore the catalog SHA-256, or self-update.
- Declare a capability it does not use to gain extra access.
- Reuse another project's `id` or publish the same version with another hash.
- Collect user data without a clear screen and consent.

## Themes

A theme is a visual package: CSS, fonts, and images. It **does not** execute
JavaScript, talk to the network, or access the database. The catalog accepts the
package with a hash; Playnux applies only the visual files listed in `theme.json`.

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
   value and the Core injects the real value only into the plugin's
   `WithSettings`.
4. Slots known to the theme are filled; the rest use the fallback.

## Publishing with GitHub Actions

Copy [`github-actions-release.yml`](github-actions-release.yml) to
`.github/workflows/release.yml` in your plugin repository. A `v*` tag builds
`plugin.so` (when the folder has a `go.mod`), creates the zip, writes
`SHA256SUMS`, and publishes the GitHub Release. Keep `GO_VERSION` equal to the
Go toolchain used by the Playnux release: `plugin.Open` rejects a `.so` built
with a different toolchain.

## Publishing to the catalog

`plugin.json` **does not** go alone to the catalog. The catalog points to the
Release artifact (`.zip`) and its SHA-256. See
[`../CONTRIBUTING.md`](../CONTRIBUTING.md).
