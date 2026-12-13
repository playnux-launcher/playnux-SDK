# Game data API

`pluginapi.GameDataAPI` is the Core-owned read/write interface for persisted
game information. A plugin that implements `pluginapi.GameDataAPIConsumer`
receives its client through `SetGameDataAPI` after the Core applies its saved
settings.

The Core stores normal game properties under `game`. Extension values live in
groups keyed by plugin ID. A write may update the caller's group, `game`, or
any other plugin group. The group name identifies where values are stored; it
does not restrict which plugin may write there.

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
the update are preserved.

```go
func (p *Plugin) SaveRating(ctx context.Context, gameID string) error {
	return p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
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
err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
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
err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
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
      "fields": {"rating": "gold"},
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
err := p.gameData.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
	Fields:    values,
	ExpiresAt: &expiresAt,
})
```

When an update omits `ExpiresAt`, the Core keeps the existing expiration for
that group. A newly created group without an expiration does not expire
automatically. If refresh fails, the Core keeps the previously saved values
and tries again on a later daily scan.
