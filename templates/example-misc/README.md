# Compatibility / utility example

A utility plugin that contributes extra game data through the compatibility
contract. It has **no settings, no account, and no network**, and it returns:

- a simple `text` field: `Demo status`;
- a structured `json` field: `Demo details`;
- both in the `compatibility` slot declared by the manifest.

The example shows the difference between the plugin's **category** and its
**capability**. `kind: "utility"` only groups it in Settings. The capability
`compatibility` plus the `pluginapi.CompatibilityPlugin` methods is what makes
Playnux ask for values for a game.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | Manifest, declared fields, and the `Lookup` implementation. |
| `plugin.json` | Declares the slot, the two fields, and their types. |
| `go.mod` | Makes the example an independent Go module. |

## Try it

From the SDK root:

```bash
make pack DIR=templates/example-misc
```

Install `dist/misc-example-1.1.0.zip` from **Settings → Plugins → Install from
file**, then open a game. The values appear in the game's compatibility section.

In the theme dev preview, or with any theme that renders the compatibility
slot, the plugin block shows the simple value first and the JSON value as
structured detail:

```text
Compatibility / Utility Example
Demo status: Active (read-only demo)
Demo details
  game          Hollow Knight
  game_id       367520
  source        steam
  plugin_version 1.1.0
  read_only     true
  checks        no-network, no-filesystem
```

The exact layout belongs to the theme. Playnux sends the same public block to
any theme; a theme that does not reserve the `compatibility` slot can fall back
to the end of the description. The example theme preview includes those values as a
fixture so the rendering can be checked in a browser without loading native
code.

## Manifest: declare before returning

A field is only sent to the frontend when it is declared in
`Manifest.DataFields` **and** returned by `Lookup`. The key is a stable name,
not a database column; the Core stores it under the plugin's namespace.

```go
Capabilities: []pluginapi.Capability{
    pluginapi.CapabilityCompatibility,
},
Slots: []pluginapi.Slot{
    {ID: "compatibility", Label: "Compatibility", Priority: 5},
},
DataFields: []pluginapi.PluginDataField{
    {
        Key: "demo_status", Entity: pluginapi.EntityGame,
        Label: "Demo status", Type: pluginapi.ValueText,
        Slot: "compatibility", Priority: 10,
    },
    {
        Key: "demo_details", Entity: pluginapi.EntityGame,
        Label: "Demo details", Type: pluginapi.ValueJSON,
        Slot: "compatibility", Priority: 20,
    },
},
```

The same JSON lives in `plugin.json`:

```json
{
  "key": "demo_details",
  "entity": "game",
  "label": "Demo details",
  "type": "json",
  "slot": "compatibility",
  "priority": 20
}
```

A field's `slot` must name a slot declared in the same manifest. A lower
`priority` is rendered first. `entity` is `game` here; `library` and `plugin`
are for values that do not belong to one game.

`NewPlugin` returns the implementation:

```go
func NewPlugin() pluginapi.Plugin { return &Plugin{} }
```

## Data flow

1. Playnux loads the plugin and validates both manifests before showing it.
2. For a selected game, the Core calls `Lookup` with a `pluginapi.GameRef`.
   The reference contains only public data: internal ID, plugin ID, store game
   ID, name, and platforms. It contains no executable, path, token, or settings.
3. The plugin returns a map keyed by the declared field names.
4. The Core copies only declared values into a compatibility block and sends
   that block to the active theme.
5. The theme decides how to render text, JSON, lists, and numbers.

The implementation is deliberately read-only:

```go
return map[string]any{
    "demo_status": "Active (read-only demo)",
    "demo_details": map[string]any{
        "game": name, "game_id": game.GameID, "source": game.PluginID,
        "plugin_version": pluginVersion, "read_only": true,
        "checks": []string{"no-network", "no-filesystem"},
    },
}, nil
```

Return a nested map or a JSON-marshalable value for `json`. Do not return HTML:
the theme renders text; injecting markup is not part of the contract.

## Errors, empty values, and settings

- Return `nil, nil` when the plugin does not apply to the game. Playnux omits the
  block instead of showing an empty section.
- Return an error only for a real failure. The Core turns it into an error block
  for that plugin and still lets other plugins and the game screen work.
- Respect `ctx`; a lookup can be cancelled when the user changes selection.
- `WithSettings` returns the same value in this example. If you add a setting,
  return a configured copy and make `Configured` reflect it. Never read the
  secret vault directly.
- The plugin does not write `plugin_data`. The Core owns storage and the theme
  only receives the public block.

This example does not use `filesystem`, `web_login`, or `anti_cheat`. Requesting
one of those capabilities without implementing its contract is misleading and
may make the install prompt look more invasive than it is.

## What to replace in your own plugin

- Change the id, name, and version in both `plugin.json` and `Manifest()`.
- Replace the demo values with data from the service or local rule you really
  want to expose.
- Keep field keys stable: a published key is part of the stored data contract.
- Choose the field type that matches the value (`text`, `score`, `boolean`,
  `list`, `json`, and so on) instead of sending everything as a string.
- Add a slot only if the theme is expected to reserve it; otherwise rely on the
  documented fallback.

## Inspect without installing

```bash
cd templates/example-misc
go run . --manifest
go build -tags 'gtk3,production' -buildmode=plugin -o /tmp/misc-example.so .
```

See the SDK README for the Go version and binary compatibility rules.
