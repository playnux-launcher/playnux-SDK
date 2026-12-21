# Game data example

A utility plugin that demonstrates the public plugin contracts for settings,
brokered file access, and dynamic per-game data. It reads a game through
`GameDataAPI`, searches a user-selected folder through `FileSystem`, and writes
two values to its own namespace with a one-day expiration.

This example complements the store and metadata examples: it does not provide a
game source or fill standard metadata fields. It shows how a plugin keeps its
own changing data through the SDK contracts.

## Contracts demonstrated

- `ConfigurablePlugin`: receive settings declared in `plugin.json`.
- `FileSystem`: search for JSON filenames without opening files directly.
- `GameDataAPIConsumer`: receive the game data interface.
- `GameDataRefresher`: refresh the plugin's data after its expiration.
- `GameDataUpdate.Fields`: write values to this plugin's namespace.

The Core stores the data and schedules an expired snapshot for refresh. The
plugin does not open the database or access the selected folder directly.

## Try it

Copy this example into your project's `plugins/<id>/` folder (for example `plugins/game-data-example/`) and adapt it. Run
`make test` from your project root. Configure **Profile folder** with a folder
containing JSON files, then open a game to inspect the example fields.

`plugin.json` is embedded by `main.go` and is the single source of truth for
both the packaged and runtime manifests. Run `make check` in your project to validate them.
See [Game data API](../../../../docs/GAME-DATA.md) for the complete public contract.
