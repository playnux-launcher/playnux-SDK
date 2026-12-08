# Example: misc plugin (custom)

A misc plugin provides neither a store nor metadata. It extends the interface with
its own values, using `Manifest.DataFields` and theme slots. The minimum contract
is `pluginapi.Plugin`; the Core only provides what the manifest declares.

Every Go plugin is a `main` package that exports `NewPlugin() pluginapi.Plugin`.

```go
package main

type Plugin struct {
    fs       pluginapi.FileSystem // declared in capabilities
    settings map[string]string
}

func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        ID:      "misc-example",
        Name:    "Misc Example",
        Version: "1.0.0",
        Kind:    pluginapi.KindUtility,
        Capabilities: []pluginapi.Capability{
            pluginapi.CapabilityFileSystem,
        },
        Slots: []pluginapi.Slot{
            {ID: "details-after-about", Label: "Extra details", Priority: 10},
        },
        DataFields: []pluginapi.PluginDataField{
            {Key: "example_score", Entity: pluginapi.EntityGame, Label: "Example score", Type: pluginapi.ValueScore, Slot: "details-after-about", Priority: 10},
            {Key: "example_note", Entity: pluginapi.EntityGame, Label: "Note", Type: pluginapi.ValueLongText, Slot: "details-after-about", Priority: 20},
        },
    }
}

// WithSettings is optional; if implemented, receive the resolved values.
func (p *Plugin) WithSettings(settings map[string]string) *Plugin {
    clone := *p
    clone.settings = settings
    return &clone
}
```

At the end of the `main` package, export the entry point used by Playnux:

```go
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

func main() {}
```

The Core writes and reads `plugin_data`; the plugin does not open the database.
To read a file the user selected:

```go
data, err := p.fs.ReadFile(ctx, p.settings["notes_path"], 1<<20)
```

## Slots

- `details-after-about` is a slot reserved by the current theme.
- If the theme does not reserve the slot, the Core appends the field to the end of
  the description.
- A lower `priority` appears first.
- A `PluginDataField` may only point to a slot declared in the same manifest (the
  Core validator rejects anything else).

## Can

- Declare game fields (`entity: "game"`), library fields (`library`), or plugin
  fields (`plugin`).
- Request `filesystem` to read/scan paths the user selects.
- Have settings with validation (`range`, `select`, `path`).
- Return derived data without changing the game's fixed columns.

## Cannot

- Inject HTML/JS or global CSS.
- Create fields outside the manifest or use a duplicate key.
- Access files without `filesystem` or outside the provided paths.
- Modify another plugin's data.
- Run in the background without the Core knowing; use the Core's cycles.
