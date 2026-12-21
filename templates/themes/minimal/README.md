# Minimal theme

The smallest complete theme: one HTML file, the raw bridge, and no shared
runtime. Copy this folder when you want to see the whole contract at once.

It contains `plugin.json`, `index.html`, and this README. The HTML has its own
CSS and JavaScript inline, which the theme CSP allows.

## What it shows

| Line of the contract | Where |
| --- | --- |
| `plugin.json` with `kind: "theme"` and `entry` | `plugin.json` |
| Send `ready` after attaching the listener | end of the script |
| Accept only `channel: "playnux:theme"`, `version: 3`, `source === parent` | message listener |
| Query the library through `request: "games"` | `loadGames()` |
| Refresh on `libraryChanged`/`gamesUpdated` | message listener |
| Send a validated `launch` or `install` action | `primaryAction(game)` |
| Insert untrusted text with `textContent` | `render(games)` |

It does not implement Big Picture and does not use the shared runtime; the
[`../big-picture`](../big-picture/) example adds controller navigation, glyphs,
the keyboard, and search on top of the runtime.

## Run it

```bash
make dev-view
```

Then open `http://127.0.0.1:9246/?theme=minimal-theme`. Actions in the preview
never start a real game.

## Build and preview

Copy the theme into your project's `themes/` folder. Preview it with
`make dev-view` from a Playnux development checkout.

The full message contract is in [`../../../docs/THEMES.md`](../../../docs/THEMES.md).
