# Connection example

A small, installable plugin that shows the complete link between a plugin and
the Playnux Core: manifest, settings, a filesystem request, and public values
rendered on a game's details screen.

It is a real plugin. Build it, install it, open any game, and the
**Compatibility** section shows a **Connection** field and a structured
**Connection report**. Change the settings and open the game again to see the
report change.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | The plugin: `NewPlugin`, `Manifest`, settings, `Lookup`, and the optional `SetFileSystem` hook. |
| `plugin.json` | The same manifest in the package format the Core reads before opening the `.so`. |

## Build and install

From this folder:

```bash
# Inspect the manifest without building a .so.
go run . --manifest

# Build the package.
mkdir -p dist/connection-example
go build -tags 'gtk3,production' -buildmode=plugin \
  -o dist/connection-example/plugin.so .
cp plugin.json dist/connection-example/plugin.json
```

Restart Playnux, install the folder (or a ZIP with those two files) from
**Settings → Plugins → Install from file**, then enable the plugin and set
**Profile folder** to any folder with JSON files. The Core lists those files for
the plugin; the plugin never opens the disk itself.

## The communication path

```text
Playnux starts
  └─ loads plugin.so
      └─ calls NewPlugin()                 -> *Plugin
      └─ reads Manifest()                  -> validates identity and UI fields
      └─ calls SetFileSystem(fs)           -> optional, only with `filesystem`
      └─ calls WithSettings(values)        -> returns a configured copy
      └─ calls Configured()                -> may this plugin run?
      └─ calls Lookup(ctx, gameRef)         -> map[key]value for this game
          └─ Core stores the public values
              └─ the active theme renders the declared slot
```

`Lookup` is called per game, so return only that game's values. The Core owns
persistence: the plugin does not open the database or write a file.

## Where to add your own logic

- **A store** returns `[]*models.Game` from `FetchLibrary` and the exact launch,
  install, and uninstall commands. Keep HTTP clients and the current access token
  in the provider; return an error for an unknown or invalid game. See
  [`stores/`](https://github.com/playnux-launcher/playnux-plugins/tree/main/stores) for complete providers.
- **A metadata source** implements `MetadataPlugin` instead: `Fields()` lists the
  fixed columns it may fill, and `Lookup(ctx, name)` returns only those values.
  Use `pluginapi.ErrMetadataNotFound` for a normal miss.
- **A compatibility source** is this example. Keep `Lookup` read-only, return
  one value per declared field, and let the theme render it.
- **Settings** belong in `Manifest().Settings` and `plugin.json`. The Core builds
  the form; the plugin receives the values in `WithSettings`.
- **UI** is declared as slots and fields. A plugin never ships HTML, CSS, or
  JavaScript for the Playnux interface.
- **Files** are requested through `pluginapi.FileSystem`. Never fall back to
  `os.Open` when the capability exists.

The full guide, including store and metadata skeletons, is
the [plugin connection guide](../../docs/PLUGIN-CONNECTION.md).
