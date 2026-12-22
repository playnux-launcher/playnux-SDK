# Create a plugin or theme

The SDK is separate from your published code. It supplies the Core contract,
examples, setup, and test commands; your repository owns your source and
releases.

## Prepare your repository

Clone the SDK and turn that checkout into your developer repository:

```bash
git clone https://github.com/playnux-launcher/playnux-SDK.git my-playnux-addons
cd my-playnux-addons
make start
```

`make start` refuses to run if the Git working tree has uncommitted changes
(use `go run ./cmd/playnux-sdk start --project . --force` only when you know what you are changing), if the checkout was
already started, or if it is not an SDK checkout. It:

- keeps the SDK in the ignored `.playnux-sdk/` folder, including `docs/` and
  `templates/` as local guides and the contracts used by tests;
- installs `make-start/Makefile`, `.gitignore`, `playnux-sdk.json`,
  `.github/workflows/playnux-sdk.yml`, and `.github/workflows/release.yml` at
  the root;
- removes `cmd/`, `contracts/`, `docs/`, `templates/`, `make-start/`,
  `sdk.json`, `go.mod`, `README.md`, and the SDK self-test workflow from the
  tracked root (their copy stays in `.playnux-sdk/`);
- creates `plugins/` and `themes/`, and checks out Core
  in the ignored `Playnux/` folder (or, with `make start CORE_DIR=/path/to/core`,
  copies that Core source);
- records the installed commit in `.playnux-sdk/.installed.json` and downloads
  the Go modules of the SDK copy.

Commit the removed SDK files and the new configuration after `make start`.

Copy an example manually when useful:

```bash
cp -R .playnux-sdk/templates/plugins/stores/example-store plugins/my-store
```

The examples are starting points. Change the package ID, version, Go module,
README, and implementation for your project. Keep the Go entry point, manifest,
README, pages, and tests together in `plugins/<id>/`. The manifest kind determines
the plugin category. Themes use `themes/<id>/`. Shared code can live in
`shared/`.

When copying an example into `plugins/<id>/`, set its Core replacement in
`go.mod` to `../../Playnux/core` for direct Go commands. The SDK test and
release commands also resolve the selected Core checkout automatically.

## Develop and test

Run from your repository root:

```bash
make help
make check
make test
```

`make check` compares the checked-out Core API with the contract version in the
local SDK copy, validates each `plugin.json`, required README, and declared
theme asset, and builds each package against that Core to open the `.so` and
compare its `Manifest()` with `plugin.json`. `make test` first checks for
updates, then runs `go test` and `go vet` for the Go modules in your project
plus the shared contract suite kept inside `.playnux-sdk/`, and verifies the
built packages the same way. `make verify-release` re-checks the ZIP archives
and hashes recorded in `dist/release-plan.json`; `go run
./.playnux-sdk/cmd/playnux-sdk verify --project . --core ./Playnux/core` runs
only the package verification before a release exists.

Go plugins are linked with the Core's package hashes: changing shared Core
packages or the Go toolchain/build tags requires rebuilding and publishing the
affected packages even if the manifest API version is unchanged. Playnux only
loads a new `.so` on the next launch; updating a plugin never hot-reloads the
running process.

Go deduplicates a package by import path across plugins loaded in the same
process. Keep per-plugin state (including the `Manifest()` version) inside the
plugin's own package; a shared package that embeds several plugins' manifests
or caches a version table can make one plugin's binary define another plugin's
`Manifest()`. Shared packages should export stateless helpers only. The SDK
verification builds all packages and loads every `.so` together in one helper
process to detect this.

The update check in `make test` reads `sdkRef` and `coreRef` from
`playnux-sdk.json`, compares them with `git ls-remote`, updates
`.playnux-sdk/` and `Playnux/` when a ref moved, and prints the commits and API
versions before and after. If Core moved to a new plugin API but the latest SDK
ref does not support it yet, `make test` stops and explains the gap. When the
network is unavailable it prints a warning and tests with the local copies.
`OFFLINE=1 make test` (or `--offline`) skips the check.

If you need a specific ref pair:

```bash
make sdk-update SDK_REF=main CORE_REF=main
make test
```

The updated SDK and Core copies remain ignored by Git. The project tracks only
`playnux-sdk.json`, which tells GitHub Actions which SDK and Core refs to use.
The workflow installs Go and native build dependencies, checks out those refs,
and runs the same project tests. It does not copy the SDK tests into your
repository.

## Publish a package

Publishing happens only in GitHub Actions (`.github/workflows/release.yml`).
Locally you edit your code, update `plugin.json` / `README.md`, and run
`make test`. You can run `make release` locally to test packaging; it writes
`dist/` and does not publish anything.

`.github/workflows/release.yml` runs on pushes to `main` and on manual
dispatch. When a package has a new `plugin.json` version (not yet tagged as
`<id>-v<version>`), the workflow runs the tests, builds the package, and
creates one GitHub Release per new version with the `.zip`, `.sha256`, and
changelog files.

Packages with the same version are skipped; a version older than a tagged one
is rejected. In CI, plugins are built as `plugin.so` with
`-trimpath -tags gtk3,production -buildmode=plugin` against the Core checkout;
themes include their assets.

After the GitHub Release is published, run `make catalog` (or
`make catalog PKG=<id>`) to print ready-to-copy JSON entries for your PR to
`Playnux-catalog/registry.json`.

## Plugin contracts

| Kind | Required behavior | Optional behavior |
| --- | --- | --- |
| Store | Implement the store provider methods declared by Core. | Login, installed-game import, account detection, artwork, game data, or explicit actions. |
| Metadata | Declare metadata fields and use `GameDataAPI` for persisted values. | Expiry/refresh and user-triggered lookup actions. |
| Compatibility or utility | Declare a manifest and implement the plugin contract. | Game data, stored settings, HTML pages in property tabs/screens, menu entries, and actions. |
| Theme | Provide `plugin.json` and an HTML entry or CSS style. | JavaScript bridge, translations, preferences, and Big Picture support. |

Implement only the Core interfaces your plugin needs. The Core calls standard
store and metadata interfaces; a custom operation runs through an explicitly
declared action. See [Contracts](CONTRACTS.md), [Game data](GAME-DATA.md), and
[Themes](THEMES.md) for exact signatures and payloads.

## Errors and state

Return errors to the Core instead of swallowing failures or terminating the
application. Keep mutable state on the configured plugin instance, not in
package globals. Use the injected game-data, launch, artwork, authentication,
and filesystem APIs; do not reach directly into Core storage or UI internals.

The plugin UI has three simple blocks: game data and launch settings
(`GetGameData`/`AddGameData`, `GetGameLaunch`/`AddGameLaunch`), one execution
path (`Playnux.run("<plugin-id>.<action-id>", args)` for every operation,
including login and search), and System-hosted HTML pages declared in
`plugin.json` (`screens[].page`, `propertyTabs[].page`, `menuActions` for the app
logo dropdown and the game context menu). Pages use the shared `window.Playnux`
runtime and the `--pnx-*` tokens or their own CSS. There are no generated
forms and no plugin-specific UI in System. See the
[HTML page example](../templates/plugins/misc/example-page/).
