# Metadata example

A complete metadata plugin that works offline. It receives a game name from
Playnux and returns a description, release date, genres, credits, scores,
features, and platforms. No API key, account, or HTTP request is needed.

This is the smallest useful shape of a metadata provider. The fixed data is a
placeholder; the lookup, field declaration, and error handling are the parts to
copy into a real source.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | Implements `pluginapi.MetadataPlugin` and returns demo metadata. |
| `plugin.json` | Declares `kind: "metadata"` and the `info` capability. |
| `go.mod` | Makes the example an independent Go module. |

## Try it

From the SDK root:

```bash
make pack DIR=templates/example-metadata
```

Install `dist/metadata-example-1.1.0.zip` from **Settings → Plugins → Install
from file**. Open **Settings → Plugins and stores → Metadata Example**; it is
already configured because there are no credentials. Then use **Edit metadata**
or let the automatic policy fill an empty game.

The plugin fills only the fields listed in `Fields()`. A game that already has a
description keeps it when the policy is “fill missing”; choose “replace” to
overwrite the fields allowed by the policy. A name containing `missing` returns
`pluginapi.ErrMetadataNotFound`, which is the easiest way to exercise the
“no result” branch.

## The two contracts

The manifest gives Playnux the plugin identity and the `info` capability:

```go
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        APIVersion:  pluginapi.SupportedAPIVersion,
        ID:          "metadata-example",
        Name:        "Metadata Example",
        Version:     "1.1.0",
        Kind:        pluginapi.KindMetadata,
        Capabilities: []pluginapi.Capability{
            pluginapi.CapabilityInfo,
        },
    }
}
```

`Fields()` is a separate, narrower declaration: it names the game columns this
source is allowed to fill. The IDs come from the Core's fixed catalog, not from
the API response:

```go
func (p *Plugin) Fields() []string {
    return []string{
        "description", "release_date", "genres", "tags",
        "developers", "publishers", "critic_score",
        "community_score", "features", "platforms",
    }
}
```

Returning a value for an undeclared field has no effect. Returning an empty
field is also ignored. That rule lets a provider return only the data it found
without erasing existing values.

`NewPlugin` is the loader entry point:

```go
func NewPlugin() pluginapi.Plugin { return &Plugin{} }
```

The signature must be `func() pluginapi.Plugin`; the loader also accepts a
package-level `Plugin` value, but every SDK example uses the factory.

## Data flow

1. Playnux registers the metadata source and calls `Configured()`.
2. For a lookup, the Core calls `Lookup(ctx, game.Name)`.
3. The plugin returns `*pluginapi.Metadata` or an error.
4. The Core converts the result, copies only pending fields that are both
   declared and non-empty, and saves the game.
5. A nil result or `pluginapi.ErrMetadataNotFound` means “no match”; a different
   error means the source failed. Other configured sources can still contribute.

The lookup is by **name**, not by store ID. This keeps a metadata source
independent from Steam, GOG, or a local game. A real provider usually searches
by name and then picks the best candidate; document that choice because a wrong
match is worse than a missing one.

## Settings and credentials

This example has no settings, so `WithSettings` returns the same instance and
`Configured` always returns `true`. A key-based provider should look like this:

```go
func (p *Plugin) WithSettings(values map[string]string) pluginapi.MetadataPlugin {
    clone := *p
    clone.apiKey = values["api_key"] // already decrypted by the Core
    return &clone
}

func (p *Plugin) Configured() bool { return p.apiKey != "" }
```

Declare the key in `plugin.json` as `"type": "password", "secret": true`. The
Core stores it encrypted and never returns it to the UI. Do not read a vault,
environment file, or database directly, and do not keep the key in a global that
outlives the configured copy.

## What to replace in your own provider

- `Lookup`: call the real API with `http.NewRequestWithContext`, a timeout, and
  an explicit `User-Agent`. Check the status code before decoding.
- `Configured`: return false until every required credential is present.
- `Fields`: list only what the API really supplies. Adding artwork later requires
  `CapabilityArtwork`, the `cover`/`background`/`logo`/`icon` IDs, and
  `pluginapi.ArtworkPicker`.
- The demo date, scores, names, and description: replace them with the provider's
  data. Do not present demo data as real catalog information.
- The plugin id and version: publish under a unique id and bump the SemVer for
  every package change.

## Errors and limits

- Use `pluginapi.ErrMetadataNotFound` for a normal miss. Use a wrapped error
  only for a real failure so the user can distinguish “nothing found” from
  “request failed”.
- Respect `ctx`: the Core can cancel a lookup when the user closes the screen.
- Never download an image and write it to disk. Return an HTTPS URL; the Core's
  artwork manager owns the cache.
- Do not return a secret, a token, or an internal filesystem path in metadata.
- A metadata plugin runs in the Playnux process. Keep responses bounded and do
  not panic on malformed JSON.

## Inspect without installing

```bash
cd templates/example-metadata
go run . --manifest
go build -tags 'gtk3,production' -buildmode=plugin -o /tmp/metadata-example.so .
```

See the SDK README for the Go toolchain and `plugin.Open` compatibility rules.
