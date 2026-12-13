# Artwork APIs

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
