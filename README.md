# Playnux SDK

Templates, contracts, and packaging for people who build Playnux plugins or themes.
This repository is **not** the official catalog and **does not** install anything in
the app.

- **Playnux**: the main application.
- **Playnux-Catalog**: the central `registry.json` plus CI that validates version
  and SHA-256.
- **Playnux-SDK** (here): models, documentation, and `make pack`.

## Start in 3 steps

1. Copy a template:

   ```bash
   cp -r templates/example-store my-plugin
   cp -r templates/example-metadata my-plugin
   cp -r templates/example-misc my-plugin
   cp -r templates/example-theme my-theme
   ```

2. Edit `plugin.json` or `theme.json`. Read
   [`docs/CONTRACTS.md`](docs/CONTRACTS.md) and the template READMEs.
3. Build the package and hash:

   ```bash
   make pack DIR=my-plugin
   make check
   ```

The command prints the `.zip`, its SHA-256, and a draft entry for `registry.json`.
Open a PR in **Playnux-Catalog** with that hash.

## Templates

| Template | Category | What it shows |
| --- | --- | --- |
| [`example-store`](templates/example-store/) | `store` | library, web login, installation, launch, and file requests to the Core |
| [`example-metadata`](templates/example-metadata/) | `metadata` | metadata, artwork, and encrypted secrets |
| [`example-misc`](templates/example-misc/) | `misc` | custom plugin with settings and file access |
| [`example-theme`](templates/example-theme/) | `theme` | visual package without JavaScript |

## Rules for every plugin

- The artifact is a `.zip` with the manifest (`plugin.json` or `theme.json`) at the
  root. A Go plugin also includes `plugin.so`, loaded at runtime by Playnux.
- `plugin.json` declares `apiVersion: 1`; Playnux refuses a missing or newer
  contract version.
- `id` is unique and immutable; `version` is exact SemVer (`1.2.0`).
- Every update changes the version. The same version never changes hash.
- The catalog only accepts HTTPS and a SHA-256 of 64 lowercase hex characters.
- A plugin never receives a refresh token, never opens the disk without
  `filesystem`, never injects HTML/JS, and never self-updates. Installation and
  uninstallation are executed by the Core from the exact command the store
  returns.
- A theme does not execute code, does not access the network, and does not modify
  the database.

Read [`docs/CONTRACTS.md`](docs/CONTRACTS.md) for the full contracts and
[`docs/PUBLISHING.md`](docs/PUBLISHING.md) for the publishing flow.

## Commands

```bash
make check                 # validate every template
make pack DIR=my-plugin    # validate, package, and print the SHA-256
```

Releases can be built in the cloud: copy
[`templates/github-actions-release.yml`](templates/github-actions-release.yml) to
`.github/workflows/release.yml` in your plugin repository.

Requirements: Node.js 20+ and `zip`. If the folder has a `go.mod`, `make pack`
runs `go build -buildmode=plugin -o plugin.so .` and packages the
`.so` with `plugin.json`; manifest-only and theme templates skip that step. A Go
plugin must be `package main` and export `NewPlugin() pluginapi.Plugin`.
