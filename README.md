# Playnux SDK

The SDK is the development bridge between plugin/theme authors and the
[Playnux Core](https://github.com/playnux-launcher/Playnux). It contains the
public contracts, examples, checks, and a developer repository setup. The same
Git repository has two modes: the SDK mode (this checkout) and the author mode
created by `make start`.

## Mode 1: SDK repository

In the SDK checkout, `make check` and `make test` test only the devkit:

```bash
make check   # validate example manifests and compare Core API with sdk.json
make test    # run the tool tests, example modules, and contract suite against Core
```

The Core source is read from `CORE_DIR` (default: `../Playnux/core`). You can
also run `make refresh-contract CORE_DIR=../Playnux/core` as a maintainer after
reviewing a Core API change.

## Mode 2: author repository

Clone the SDK and turn that same checkout into your plugin/theme repository:

```bash
git clone https://github.com/playnux-launcher/playnux-SDK.git my-playnux-addons
cd my-playnux-addons
make start
```

`make start` keeps the SDK in the ignored `.playnux-sdk/` folder (including
`docs/` and `templates/` as local guides), replaces `Makefile`, `.gitignore`,
`playnux-sdk.json`, and the GitHub Actions workflow with the files from
`make-start/`, removes the SDK-only files from the tracked root, creates
`plugins/` and `themes/`, and checks out Core in the
ignored `Playnux/` folder. Commit the removed SDK files after `make start`.

Copy an example manually when it helps, then work and test from the repository
root:

```bash
cp -R .playnux-sdk/templates/plugins/stores/example-store plugins/my-store
# Edit the copied manifest, README and Go module for your plugin.
make test
```

`make test` first checks the SDK and Core refs from `playnux-sdk.json` with
`git ls-remote`, updates `.playnux-sdk/` and `Playnux/` when a ref moved, prints
what changed (commit and API version), and stops with a clear message when Core
needs a newer SDK API. If the network is not available it warns and uses the
local copies; `OFFLINE=1 make test` skips the check.

See the [plugin guide](docs/PLUGIN-GUIDE.md) for source layout and the
[publishing guide](docs/PUBLISHING.md) for SDK updates and releases.

## Commands

| Mode | Command | Purpose |
| --- | --- | --- |
| SDK | `make check` | Validate example manifests and compare Core API with the contract. |
| SDK | `make test` | Run the tool tests, example modules, and contract suite. |
| SDK | `make start` | Turn this checkout into an author repository. |
| SDK | `make refresh-contract` | Maintainer: refresh the contract snapshot from Core. |
| Author | `make check` | Validate manifest/Core API and build/verify each package against Core. |
| Author | `make test` | Sync SDK/Core refs, then run your tests and the contract suite. |
| Author | `make release` | Build, verify and package only packages with a new version (writes `dist/`). |
| Author | `make verify-release` | Re-verify final archives in `dist/` against the plan and Core API. |
| Author | `make catalog` | Print `Playnux-catalog` JSON entries from published GitHub Releases. |
| Author | `make sdk-update` | Force updating the ignored SDK and Core copies. |

Go plugins are linked with Core package hashes: changing shared Core packages,
the Go toolchain, or build tags requires rebuilding and publishing the affected
plugins, even when the manifest API version is unchanged. `make check`,
`make test`, and `make release` compare the built `.so` `Manifest()` with
`plugin.json`; Playnux loads an updated `.so` only after a restart.

If Core moves to a newer plugin API, `make test` explains the mismatch. In
author mode the sync step updates the ignored copies automatically when the SDK
ref already supports the new API; `make sdk-update SDK_REF=<ref> CORE_REF=<ref>`
forces a specific ref pair. `playnux-sdk.json` records the refs used by the
project workflow.

## Inside the SDK

- [`cmd/playnux-sdk/`](cmd/playnux-sdk/): Go tool for `start`, `check`, `test`,
  `verify`, `update`, `release`, `verify-release`, `keygen`, and `refresh-contract`.
- [`contracts/`](contracts/README.md): Core API snapshot, shared Go tests, and
  TypeScript declarations for plugin pages.
- [`templates/`](templates/README.md): examples to copy manually.
- [`make-start/`](make-start/): Makefile, `.gitignore`, `playnux-sdk.json`, and
  workflow installed into the author repository by `make start`.
- [`docs/`](docs/PLUGIN-GUIDE.md): plugin, data, theme, and publishing guides.

The tools require Go and Git. Plain HTML/CSS/JavaScript themes need no Node.js
or npm. Node is only relevant if an author chooses a JavaScript build tool for
their own theme.
