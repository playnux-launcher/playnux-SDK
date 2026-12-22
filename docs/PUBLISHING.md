# SDK updates and plugin releases

## What belongs in a developer repository

The developer's repository contains their source, manifests, package READMEs,
tests, `playnux-sdk.json`, the small project `Makefile`, and the generated
GitHub Actions workflow. The local `.playnux-sdk/` copy, the `Playnux/` Core
checkout, and build output are ignored; their contract tests and SDK source are
fetched by CI.

Each plugin or theme declares its own SemVer in `plugin.json`. Before a package
release, bump that version, update its README, and run `make test`. The
`playnux-sdk.yml` workflow checks code and contracts; the separate `release.yml`
workflow builds and publishes new package versions, but it does not submit a
package to the catalog.

## When the Core API changes

The SDK maintains one contract snapshot in `contracts/core.json` and the shared
tests in `contracts/tests/`. When Core changes its supported plugin API:

1. Core updates `SupportedAPIVersion` and its API tests.
2. The SDK maintainers review that change, update its snapshot, examples, and
   contract tests, then publish the reviewed SDK revision.
3. A developer's `make test` detects the mismatch and names the required API
   version. It also checks the configured `sdkRef`/`coreRef` with
   `git ls-remote` and updates the ignored SDK and Core copies when a ref moved.
4. The developer runs `make test` again. Their GitHub Actions workflow checks
   out the same SDK and Core refs from `playnux-sdk.json` with `OFFLINE=1`.

To force a specific pair, run:

```bash
make sdk-update SDK_REF=<sdk-ref> CORE_REF=<core-ref>
make test
```

`make refresh-contract CORE_DIR=../Playnux/core` is an SDK maintainer command.
It copies the API shape from the selected Core into the SDK snapshot
(`contracts/core.json` and `sdk.json`) and updates example manifests; it does
not invent tests. Review the diff and add tests for new and rejected behavior
before publishing that SDK revision.

The project's `playnux-sdk.json` records only the refs used for reproducible
checks. It does not contain SDK source or contract tests.

## Go binary compatibility

A Go plugin (`.so`) is linked with package hashes from the Core it was built
against. Matching `plugin.json` IDs, versions, and API numbers is not enough:
if the Core changes any shared package a plugin imports, or if the Go
toolchain/build tags differ from the Playnux binary, `plugin.Open` rejects the
binary (`plugin was built with a different version of package ...`).

Official packages must be compiled in the release workflow against the same
Core commit, Go version, and build tags as the target app. After changing
shared Core packages, rebuild every affected official plugin and publish new
package versions; a manifest-only bump does not fix an ABI mismatch.

`make check`, `make test`, `make verify`, and `make release` build each package
against the selected Core and open the produced `.so` to compare its
`Manifest()` with `plugin.json`. The release report and plan record
`coreCommit`, `coreApiVersion`, `goVersion`, and artifact hashes.

Go also deduplicates packages by import path across all plugins loaded in one
process. Do not put per-plugin data, version tables, or embedded copies of
several packages' `plugin.json` in a package shared by multiple plugins: the
first loaded plugin would supply that package to every other plugin, and a
stale binary would make newer plugins report old versions in `Manifest()`.
Keep each plugin's version in its own package and use only stateless helpers
in shared packages. `make check`, `make test`, `make verify`, and
`make verify-release` load all built plugins together in one helper process to
catch this kind of cross-plugin divergence.

Updating plugin files does not hot-reload a `.so` that Playnux already opened:
Go keeps the loaded plugin for the lifetime of the process. Restart Playnux
after installing or updating a plugin, and never replace a loaded `.so` in
place.

## Publishing packages

Versions are tracked with Git tags in the package repository, not in a separate
catalog. Each package is one folder with `plugin.json` and `README.md`; a
package version counts as published when the tag `<id>-v<version>` exists.

On a push to `main` or a manual workflow dispatch,
`.github/workflows/release.yml`:

1. checks out the project (with tags), Core, and SDK using the refs in
   `playnux-sdk.json`;
2. installs Go and native build dependencies and runs `make test`;
3. runs `make release` to build only packages with a new version;
4. runs `make verify-release` to re-check every archive in `dist/release-plan.json`
   (plan hash, source manifest, internal `plugin.json`, `plugin.so`/asset hashes and
   the manifest/binary checks already performed at build time);
5. creates one GitHub Release per new package version, tagged
   `<id>-v<version>`, with the `.zip`, `.sha256`, and changelog files.

`make release` walks the project (ignoring `.playnux-sdk/`, `Playnux/`, and
`dist/`) and for each `plugin.json`:

- skips the package when its version is already tagged; refuses a local version
  older than the latest tagged version;
- builds plugins as `plugin.so` with `go build -trimpath -tags
  gtk3,production -buildmode=plugin` using a temporary module override for
  `github.com/playnux/core`; themes are packed without a build step;
- writes `dist/<id>-<version>.zip` with `plugin.json`, `README.md`, and either
  `plugin.so` plus declared HTML pages/assets or the theme assets;
- writes `dist/<id>-<version>.zip.sha256` and `dist/<id>-<version>.changelog.md`
  (commits touching the package folder since the previous tag);
- writes `dist/release-plan.json` with only the packages that have new
  versions and `dist/release-report.json` with `released`/`skipped`/`failed`
  status per package.

Releases are built and published only by GitHub Actions (`.github/workflows/release.yml`),
not locally. When the workflow creates a GitHub Release, it also creates the
`<id>-v<version>` tag so later runs skip already published versions.

Once the GitHub Release is live, run `make catalog` (or `make catalog PKG=<id>`)
in your repository root to print the JSON entry (`id`, `name`, `category`,
`version`, `downloadUrl`, `sha256`, `repository`, `description`, `readmeUrl`,
`homepage`, `updated`) fetched from your published `.sha256` release asset, ready
to paste into a `Playnux-catalog/registry.json` PR. Releases from your project
repository are unsigned; catalog maintainers add the `signature` and `keyId`
with the release key during the catalog PR (`scripts/sign-release.mjs`).
