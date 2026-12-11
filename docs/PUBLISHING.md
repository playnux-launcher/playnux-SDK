# Publishing to the catalog

## 1. Prepare the plugin

```bash
cp -r templates/example-store my-plugin
cd my-plugin
# edit plugin.json and the code
```

For a Go plugin, `make pack` compiles `plugin.so` with
`go build -tags gtk3,production -buildmode=plugin` and places it in the package
with `plugin.json`. The package must be `package main` and export
`NewPlugin() pluginapi.Plugin`. For a theme, package the declared HTML entry or
stylesheet and its assets. See [Theme frontends](THEMES.md).

`plugin.json` must be at the **root** of the `.zip`.

Build the `.so` with the same Go toolchain, tags, and flags as the Playnux
release. `plugin.Open` compares package hashes, so `-trimpath`, `-gcflags`, or a
different `-tags` value on only one side makes the plugin refuse to load. The
packer defaults to the official `gtk3,production` tags; set
`PLAYNUX_GO_TAGS` to match a different app build.

## 2. Package

```bash
cd ..
make pack DIR=my-plugin
```

Expected output:

```text
Package: dist/my-plugin-1.0.0.zip
Version: 1.0.0
SHA-256: 3f2c...
```

The script validates `apiVersion`, id, version, category, capabilities, settings,
slots, and fields before creating the zip. If the folder has a `go.mod`, it also
runs `go build -tags gtk3,production -buildmode=plugin -o plugin.so .` before
packaging.

## 3. Publish the Release

1. Create a new tag in your repository (`v1.0.0`).
2. Attach `my-plugin-1.0.0.zip` to the Release.
3. Copy the direct HTTPS URL of the file.
4. Confirm that the downloaded file has the same hash:

   Tags matching `v*` can build the artifact in the cloud with
   [`templates/github-actions-release.yml`](../templates/github-actions-release.yml).
   Copy it to `.github/workflows/release.yml` in your plugin repository.

   ```bash
   sha256sum my-plugin-1.0.0.zip
   ```

## 4. Open the PR in [Playnux-Catalog](https://github.com/playnux-launcher/playnux-catalog)

Add the entry to `registry.json`:

```json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "category": "store",
  "version": "1.0.0",
  "downloadUrl": "https://github.com/you/my-plugin/releases/download/v1.0.0/my-plugin-1.0.0.zip",
  "sha256": "3f2c...",
  "repository": "you/my-plugin",
  "description": "One sentence.",
  "author": "Your name",
  "icon": "https://example.com/my-plugin.png"
}
```

Run:

```bash
node scripts/validate.mjs
node --test scripts/validate.test.mjs
```

Open the PR with the Release link and the command used to generate the hash.

## 5. Updates

1. Bump the version (`1.0.0` → `1.0.1` or `1.1.0`).
2. Build a new zip and a new hash.
3. Open another PR.
4. Never change the hash/URL of an already published version: the CI compares
   against the base branch and rejects it.

## Common errors

| Error | Fix |
| --- | --- |
| `sha256 must have 64...` | regenerate with `make pack`; do not copy an old hash |
| `already published` | bump the version; do not replace the artifact |
| `downloadUrl must use HTTPS` | use the Release link, not the repository page |
| `duplicate id` | choose another id or update the existing project |
| `field points to undeclared slot` | declare the slot in `slots` |
| `unknown setting type` | use one of the types in `CONTRACTS.md` |
| `apiVersion must be 1` | add `"apiVersion": 1` to `plugin.json` |

## What the catalog does not do

- It does not compile your code.
- It does not host the artifact; that stays in your Release.
- It does not audit your code's security for you.
- It does not allow self-updates outside the catalog.
