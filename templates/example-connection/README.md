# Connection example

A small installable plugin showing how a configured plugin connects to the Core:
manifest, saved settings, filesystem requests, game-data reads and writes, and
scheduled refresh of dynamic values.

It writes two fields to its own plugin namespace. `connection_status` is a text
value and `connection_report` is structured JSON; both are declared in the
manifest and rendered in the game's details UI. The snapshot expires after one
hour. The Core stores it and calls `RefreshGameData` when it becomes due.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | Plugin implementation and optional Core API hooks. |
| `plugin.json` | The matching manifest read before the Core opens the `.so`. |

## Build and install

From this folder:

```bash
go run . --manifest
mkdir -p dist/connection-example
go build -tags 'gtk3,production' -buildmode=plugin \
  -o dist/connection-example/plugin.so .
cp plugin.json dist/connection-example/plugin.json
```

Restart Playnux, install the folder (or a ZIP with those two files) from
**Settings → Plugins → Install from file**, then enable the plugin and set
**Profile folder** to a folder with JSON files. The Core lists matching files;
the plugin does not open the disk itself.

## Startup and refresh flow

```text
Core loads plugin.so and checks Manifest()
  ├─ calls WithSettings(values)      -> configured plugin value
  ├─ calls SetFileSystem(fs)         -> if `filesystem` was declared
  └─ calls SetGameDataAPI(api)       -> for GameDataAPIConsumer plugins

when this plugin's snapshot expires:
  ├─ Core calls RefreshGameData(ctx, gameID)
  ├─ plugin reads current game values with GetGameData
  ├─ plugin requests file listing through FileSystem
  └─ plugin writes a partial snapshot with AddGameData and ExpiresAt
```

The complete GameData API response includes the standard `game` object and all
plugin namespaces. Pass a namespace such as `"game"` or `"protondb"` when only
that group's data is needed. Image fields remain addresses; this API does not
load image bytes.

## Where to add your logic

- **A store** implements `store.StoreProvider`, returns `[]*game.Game` from
  `FetchLibrary`, and provides exact launch, install, and uninstall commands.
- **Metadata** patches fields under `GameDataUpdate.Game`. Stable metadata such
  as descriptions and artwork URLs usually has no expiry; refresh it through an
  explicit enrichment action or when fields are missing.
- **Compatibility or utility data** uses `GameDataUpdate.Fields` for the
  caller's namespace. Dynamic values can set `ExpiresAt`; implement
  `GameDataRefresher` to refresh that snapshot.
- **Cross-plugin integrations** may read the full game view and write another
  plugin namespace through `GameDataUpdate.Plugins`.
- **Artwork selection** uses `ArtworkAPIConsumer` and `ArtworkActionProvider`.
  Use the shared `PickOne` selector and `DownloadArtwork`, then store the local
  path with `GameDataAPI`. See [Artwork APIs](../../docs/ARTWORK.md).
- **Settings** belong in `Manifest().Settings` and `plugin.json`. The Core
  builds the form and passes resolved values through `WithSettings`.
- **Files** are requested through `pluginapi.FileSystem`; never fall back to
  direct filesystem calls.

`GameDataAPI` is the persistence contract. A plugin cannot open the database
directly. See the [Game data API guide](../../docs/GAME-DATA.md) and the
[plugin connection guide](../../docs/PLUGIN-CONNECTION.md).
