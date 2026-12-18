# Game data API

`pluginapi.GameDataAPI` is the Core-owned read/write interface for persisted
game information. A plugin that implements `pluginapi.GameDataAPIConsumer`
receives its client through `SetGameDataAPI` after the Core applies its saved
settings.

The Core stores normal game properties under `game`. Extension values live in
groups keyed by plugin ID. A write may update the caller's group, `game`, or
any other plugin group. The group name identifies where values are stored; it
does not restrict which plugin may write there.

A plugin page edits game values with the same API through
`Playnux.getGameData`/`Playnux.addGameData`. Because the page has no caller
namespace, it writes under explicit namespaces using `update.plugins`, for
example `Playnux.addGameData({ plugins: { protondb: { fields: { steam_app: value } } } })`.
Plugin settings and credentials are never part of game data.

## Receive the API

```go
type Plugin struct {
	gameData pluginapi.GameDataAPI
}

func (p *Plugin) SetGameDataAPI(api pluginapi.GameDataAPI) {
	p.gameData = api
}
```

`SetGameDataAPI` runs on the configured plugin instance during startup and
after its settings are reloaded. Store the interface on that instance. The API
does not expose a database handle.

## Write this plugin's fields

`Fields` writes to the caller plugin's own namespace. Fields not included in
the update are preserved. `AddGameData` returns the complete updated view, so
the caller does not need a second read.

```go
func (p *Plugin) SaveRating(ctx context.Context, gameID string) error {
	_, err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
		Fields: map[string]json.RawMessage{
			"rating": json.RawMessage(`"gold"`),
			"tier":   json.RawMessage(`"playable"`),
		},
	})
}
```

Image fields are strings containing a URL or local path. `GetGameData` does
not download or decode image bytes.

## Update base game properties

Use `Game` to patch fields from the normal game record. Omitted fields remain
unchanged. This supports persisted mutable properties such as `name`,
`description`, `release_date`, `cover_image`, `background_image`, `playtime`,
`favorite`, `genres`, and `platforms`.

```go
_, err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
	Game: map[string]json.RawMessage{
		"description":    json.RawMessage(`"Updated description"`),
		"background_image": json.RawMessage(`"https://example.test/game.webp"`),
	},
})
```

The Core rejects unknown properties and changes to identity fields (`id`,
`game_id`, `plugin_id`, and `source`). Values must use the JSON type for the
property: for example, `favorite` is boolean, `playtime` is a non-negative
integer, and `genres` is an array of strings.

## Write into another plugin's group

Plugins can build on each other's data. Use `Plugins` when the destination is
not the caller's default namespace:

```go
_, err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
	Plugins: map[string]pluginapi.PluginGameData{
		"protondb": {
			Fields: map[string]json.RawMessage{
				"rating": json.RawMessage(`"gold"`),
			},
		},
	},
})
```

If two plugins write the same field, the latest write wins. Updating one field
does not remove the other fields in that namespace.

## Reset or remove a field

Use JSON `null` as the value in the same `AddGameData` call. There is no
separate delete operation. In a plugin namespace `null` removes the key; in
`Game` it stores SQL NULL for that standard field. Omitted fields stay intact.

```go
_, err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
	Fields: map[string]json.RawMessage{"rating": json.RawMessage(`null`)},
	Game:   map[string]json.RawMessage{"description": json.RawMessage(`null`)},
})
```

## Read game data

```go
all, err := p.gameData.GetGameData(ctx, gameID)
if err != nil {
	return err
}
description := all.Game["description"]
rating := all.Plugins["protondb"].Fields["rating"]
```

Pass a namespace to read only that group:

```go
base, err := p.gameData.GetGameData(ctx, gameID, "game")
onlyProtonDB, err := p.gameData.GetGameData(ctx, gameID, "protondb")
```

The full response has this shape:

```json
{
  "game": {"name": "Example", "background_image": "https://example.test/bg.webp"},
  "plugins": {
    "protondb": {
      "fields": {"rating": "gold", "steam_app": {"app_id": "123", "name": "Example"}},
      "checkedAt": "2026-12-12T12:00:00Z",
      "expiresAt": "2026-12-19T12:00:00Z"
    }
  }
}
```

The response returns image addresses, not image contents. Image loading and
size-specific optimization are separate operations.

## Stable metadata and dynamic data

Use the `game` group for standard properties such as a title, description,
release date, or artwork address. These values normally have no expiration:
metadata providers patch them when a user explicitly requests enrichment or a
metadata policy finds missing fields. The Core does not schedule a daily refresh
for these stable values.

Use the plugin's own namespace for dynamic values such as compatibility
reports, service status, or recently checked information. Set `ExpiresAt` when
those values should be refreshed automatically. Implement `GameDataRefresher`
so the Core can ask the owning plugin to fetch a new snapshot. A successful
refresh updates only fields it sends; a failed refresh leaves the previous
snapshot available.

## Expiring data

Set `ExpiresAt` on the caller group or a group in `Plugins`. The Core checks
expired records once per day and asks the plugin whose ID matches that group to
refresh the game. Implement `GameDataRefresher` to handle that request:

```go
func (p *Plugin) RefreshGameData(ctx context.Context, gameID string) error {
	// Re-query the source, then save the fresh values with AddGameData.
	return p.SaveRating(ctx, gameID)
}
```

```go
expiresAt := time.Now().Add(7 * 24 * time.Hour)
_, err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
	Fields:    values,
	ExpiresAt: &expiresAt,
})
```

When an update omits `ExpiresAt`, the Core keeps the existing expiration for
that group. A newly created group without an expiration does not expire
automatically. If refresh fails, the Core keeps the previously saved values
and tries again on a later daily scan.

## Launch configuration (not execution)

`GetGameLaunch(ctx, gameID)` / `AddGameLaunch(ctx, gameID, patch)` read and edit
the **saved launch configuration**. They never start a game and do not expose
`LaunchGame`; the Core/System still starts games.

`GameLaunch` has two saved parts:

- `command`: optional shell-free command override. An omitted `Command` in the
  patch keeps it; an empty string clears it.
- `game`: standard launch fields (`executable`, `arguments`,
  `working_directory`, `install_directory`); other game fields are rejected.

When the command override is empty, the Core asks that game's source for its
current default launch command. A plugin that changes a game's launch method
stores a complete shell-free command with `AddGameLaunch`; returning to the
source's normal launch path clears the override. The Core does not interpret
Proton, Wine, or any other plugin's settings. Plugin preferences such as the
selected runner remain ordinary fields in that plugin's `GameData` namespace.

```go
view, err := p.gameData.GetGameLaunch(ctx, gameID)
if err != nil {
    return err
}
command := "gamescope -f -- %command%"
view, err = p.gameData.AddGameLaunch(ctx, gameID, pluginapi.GameLaunchUpdate{
    Command: &command,
    Game: map[string]json.RawMessage{"executable": json.RawMessage(`"/games/title.exe"`)},
})
```

A JSON `null` resets a field the same way as `AddGameData`; omitted fields stay
unchanged.

## From an HTML page

Pages in the sandboxed plugin frame use `window.Playnux` (typed by
[`contracts/plugin-page.d.ts`](../contracts/plugin-page.d.ts)), which wraps the
same Host operations and `pluginapi.GameData`/`GameDataUpdate`/
`GameLaunch`/`GameLaunchUpdate` structures as the theme bridge:

```js
await Playnux.getGameData();          // defaults to Playnux.context.gameID
await Playnux.addGameData({ plugins: { "my-plugin": { fields: { rating: 9 } } } });
await Playnux.getGameLaunch();
await Playnux.addGameLaunch({ plugins: { "my-plugin": { command: "my-runner" } } });
```

Pass a game ID explicitly with `getGameData(gameID)` / `addGameData(update, gameID)`
(and the launch equivalents). The page can only call actions declared in the
manifest; the Go backend still receives `GameDataAPI`/`GameLaunchAPI` from the
Core and never sends HTML/JS strings.


## Artwork

Plugins and themes share the Core's artwork pipeline. Plugins can request remote
downloads and present a common candidate picker; themes can request a cached,
resized image URL without downloading image bytes into JavaScript.

## Plugin artwork API

A plugin that uses remote artwork implements `pluginapi.ArtworkAPIConsumer`.
The Core injects `ArtworkAPI` after applying plugin settings:

```go
type Plugin struct {
	artwork pluginapi.ArtworkAPI
}

func (p *Plugin) SetArtworkAPI(api pluginapi.ArtworkAPI) {
	p.artwork = api
}
```

`DownloadArtwork(ctx, url)` validates the remote image, downloads it through the
Core, stores the original in the artwork cache, and returns its local path. Save
that path in `GameDataAPI`; do not fetch the URL or write image files yourself.

`PickOne(ctx, mode, options)` opens Playnux's shared selector and returns the
chosen option. `mode` is `pluginapi.PickModeImage` (`"img"`) for image tiles or
`pluginapi.PickModeDetails` (`"details"`) for named records such as Steam app
matches. Each option needs a unique `ID`; `Title`, `Subtitle`, and
`ThumbnailURL` are presentation fields, while `Value` is opaque JSON returned
unchanged for the selected option. Closing the selector returns
`pluginapi.ErrPickCancelled`.

For an explicit artwork search initiated by the user, implement
`pluginapi.ArtworkActionProvider`. Playnux calls `PickArtwork(ctx, gameID,
field, query)` from the game's artwork screen. The plugin searches its own source,
calls `PickOne`, downloads the selected URL with `DownloadArtwork`, and writes
the local path through `GameDataAPI.AddGameData`. The Core remains responsible
for validating and persisting artwork files.

Declare standard fields returned by automatic metadata enrichment in
`Manifest.DataFields`. This allows the user's source priority to skip providers
that cannot fill any currently missing fields.

## Optimized image URLs for themes

Themes receive original artwork paths as strings in game data. Use the shared
runtime's `data.loadArtwork(image, source, role)` or
`data.artworkThumbnailURL(source, role)` helper; these create a same-origin Core
URL and preserve fallback behavior. The URL form is:

```text
/artwork/optimized/{width|height}/{pixels}?src={encoded-original-path}
```

`width` or `height` is the maximum pixel dimension to fit. The Core trims only
fully transparent outer pixels, keeps the original aspect ratio, and caches the
optimized result. Use the actual displayed CSS dimension multiplied by device
pixel ratio when building custom URLs. Do not optimize already optimized URLs
again.

### Compact presentation

For a declared JSON field displayed by the default library theme, include a short
`summary` string alongside the structured data. The theme uses this text for
compact displays such as Big Picture. The plugin page can still render the
complete object.
