# Game data / utility example

A utility plugin that demonstrates the unified per-game data API. It writes a
text field and a structured JSON field to its own namespace; both are declared
in `Manifest().DataFields` so the details UI knows their labels, types, and
slot. The values expire after one day and the Core calls `RefreshGameData` when
they are due.

The example also requests a bounded list of profile filenames through
`pluginapi.FileSystem`. It never reads the disk directly.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | Manifest, settings, Core API injection, refresh, and declared fields. |
| `plugin.json` | The matching packaged manifest. |
| `go.mod` | Independent Go module. |

## Try it

From the SDK root:

```bash
make pack DIR=templates/example-misc
```

Install `dist/misc-example-1.2.0.zip` from **Settings → Plugins → Install from
file**, then open a game. The fields appear in the declared compatibility slot.
To exercise filesystem access, configure **Profile folder** with a folder that
contains JSON files.

## Declare the fields

The manifest describes the values the UI can render. It does not implement a
lookup contract or grant database access:

```go
DataFields: []pluginapi.PluginDataField{
    {Key: "demo_status", Entity: pluginapi.EntityGame,
        Label: "Demo status", Type: pluginapi.ValueText,
        Slot: "compatibility", Priority: 10},
    {Key: "demo_details", Entity: pluginapi.EntityGame,
        Label: "Demo details", Type: pluginapi.ValueJSON,
        Slot: "compatibility", Priority: 20},
},
```

## Read and write data

The Core injects `GameDataAPI` after it applies saved settings. Read the full
view when useful, or pass a namespace to read only that part:

```go
view, err := p.gameData.GetGameData(ctx, gameID)
var name string
_ = json.Unmarshal(view.Game["name"], &name)
protonDB := view.Plugins["protondb"].Fields["rating"]
```

`GameDataUpdate.Fields` writes to this caller's namespace. Omitted fields stay
untouched. `Game` updates standard game properties; `Plugins` lets a plugin
extend or update another namespace. The namespace identifies storage, not a
write permission:

```go
expires := time.Now().UTC().Add(24 * time.Hour)
err = p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
    Fields: map[string]json.RawMessage{
        "demo_status": json.RawMessage(`"Connected"`),
    },
    ExpiresAt: &expires,
    Plugins: map[string]pluginapi.PluginGameData{
        "protondb": {Fields: map[string]json.RawMessage{
            "note": json.RawMessage(`"Reviewed by this plugin"`),
        }},
    },
})
```

This example has changing compatibility data, so it sets a one-day expiry. The
Core invokes the plugin identified by the expiring namespace:

The `RefreshGameData` method in `main.go` is the complete working example: it
reads current game data, refreshes its fields, and saves them with `ExpiresAt`.

Metadata that is expected to stay stable can omit `ExpiresAt`; it will not be
refreshed automatically. A failed refresh leaves the previous saved snapshot
available.

## Errors and access

- Respect `ctx` and return a wrapped error for a real failure. The Core keeps
  the previous values if refreshing fails.
- `pluginapi.FileSystem` enforces limits. Do not fall back to `os.Open`,
  `os.ReadDir`, or `filepath.Walk`.
- Use the Core data API instead of importing the database package. It applies
  partial updates and owns persistence.
- Keep `DataFields` in sync with the values the UI should present.

## Inspect without installing

```bash
cd templates/example-misc
go run . --manifest
go build -tags 'gtk3,production' -buildmode=plugin -o /tmp/misc-example.so .
```

See [Game data API](../../docs/GAME-DATA.md) for the complete contract.
