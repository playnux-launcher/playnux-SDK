# Theme frontends

A theme is a package that replaces the library interface and, optionally, Big
Picture. It owns its HTML, CSS, JavaScript, animation, keyboard controls, and
local view state. No framework is required: plain HTML/CSS/JS works, and a
framework build is valid as long as it produces static files.

A theme never imports the Core, never opens the database, and never receives a
filesystem path or a store credential. The host keeps the native window, full
screen, the fixed System screens, and every command. The theme talks to the host
through the versioned browser bridge described below.

There are two theme shapes:

| Shape | `plugin.json` | What it can change |
| --- | --- | --- |
| CSS only | `style: "theme.css"` | Colors and typography of the built-in interface, including the fixed dialogs. |
| HTML frontend | `entry: "index.html"` and optional `style` | The whole library and Big Picture screen, inside an isolated frame; `style` optionally styles the fixed dialogs. |

## Package

Put `plugin.json` and the entry HTML at the root of the ZIP. Bundle JavaScript,
CSS, fonts, and artwork alongside the entry and refer to them with relative URLs.
The installed package must not need Node.js, PHP, a development server, or a
remote runtime.

```json
{
  "apiVersion": 1,
  "id": "my-theme",
  "name": "My Theme",
  "version": "1.0.0",
  "description": "A library interface with a cover shelf and a grid.",
  "kind": "theme",
  "entry": "index.html",
  "style": "theme.css",
  "surface": "both"
}
```

- `surface` is `app`, `big-picture`, or `both`; it decides which Appearance
  picker lists the theme.
- `entry` is optional. Without it, the package is a CSS-only theme for the
  built-in interface.
- `style` is optional with an entry. It supplies the allowed color and
  typography tokens for the fixed System dialogs.
- A theme cannot declare capabilities, settings, slots, or data fields. It is a
  presentation package, not a logic plugin.

## Browser API v1

The theme sends messages to `parent` with `channel: "playnux:theme"`,
`version: 1`, and a `type`. Accept messages only when `event.source === parent`
and both the channel and the version match.

```js
const CHANNEL = "playnux:theme";
const VERSION = 1;

// Tell the host the frame is ready. The host shows the frame only after this
// message, so attach every listener before sending it.
parent.postMessage({
  channel: CHANNEL,
  version: VERSION,
  type: "ready",
  // Optional. Set it only if the theme provides its own Settings and Exit
  // actions in Big Picture; the host then hides its fixed dock.
  ownsBigPictureControls: true,
}, "*");

window.addEventListener("message", ({ source, data }) => {
  if (source !== parent) return;
  if (data?.channel !== CHANNEL || data.version !== VERSION) return;

  switch (data.type) {
    case "state":
      // Full library snapshot, surface, text scale, and busy flag.
      applyState(data);
      break;
    case "plugins":
      // Answer to a gamePlugins request.
      applyPluginData(data);
      break;
    case "actionResult":
      // Only actions with a reply send this; currently `favorite`.
      if (data.action === "favorite") setFavoritePending(false);
      break;
  }
});
```

`ownsBigPictureControls` defaults to `false`. When it is `true`, the host hides
its fixed Settings/Exit dock while this theme is shown in Big Picture. The theme
must then provide accessible equivalents and call the `settings` and
`exitBigPicture` actions. Controller hints, button glyphs, and the gamepad
mapping itself are the theme's presentation and input handling: a theme reads
`navigator.getGamepads()` and translates it into its own navigation, exactly as
it does with the keyboard. The host owns only the Big Picture lifecycle — the
window, full screen, the fade, and entering and leaving the mode.

### The `state` message

The host sends a state message on readiness, on a library change, on a surface
change, and while an operation starts or ends.

| Field | Type | Meaning |
| --- | --- | --- |
| `type` | string | `"state"`. |
| `surface` | string | `library` or `big-picture`. |
| `textScale` | number | The user's interface scale, such as `1.4`. Use it as a multiplier, not as a pixel size. |
| `busy` | boolean | `true` while Playnux is launching, installing, or uninstalling any game. Disable actions while busy. |
| `games` | array | Public game records, described below. |

Each game has this public shape:

| Field | Type | Meaning |
| --- | --- | --- |
| `id` | string | Stable library ID. Use it in actions and plugin requests. |
| `name` | string | Display name. |
| `source` | string | User-facing source, such as Steam, GOG, or Linux. |
| `installed` | boolean | Whether the game is installed on disk. |
| `favorite` | boolean | Favorite flag. |
| `hidden` | boolean | Hidden flag. |
| `custom` | boolean | Added manually to Playnux. |
| `cover`, `background`, `logo`, `icon` | string | Artwork URLs; any may be empty. The host sends HTTPS/data URLs or its own `/artwork/` route. |
| `description` | string | Plain description without HTML markup. |
| `genres`, `developers`, `publishers`, `tags`, `categories`, `features`, `platforms` | string[] | Public metadata lists. |
| `playtime` | number | Seconds played. |
| `playCount` | number | Number of launches. |
| `lastActivity` | string or null | Last play timestamp. |
| `releaseDate` | string or null | Release date. |
| `releaseYear` | number | Release year, or `0`. |
| `userScore`, `criticScore`, `communityScore` | number or null | Scores from 0 to 100. |
| `installSize` | number | Installed size in bytes, or `0`. |
| `operation` | string | `""`, `launching`, `installing`, or `uninstalling` for this game. |
| `capabilities` | object | Action availability, described below. |

Capabilities are hints for the interface; the host validates every action again
against the current library and manifest.

```json
{
  "launch": true,
  "install": false,
  "uninstall": true,
  "launchReason": ""
}
```

- `launch` is true only for an installed game that can start in this session.
- `install` is true for a game that is not installed and whose source declares
  the `install` capability.
- `uninstall` is true for an installed game whose source declares the
  `uninstall` capability.
- `launchReason` explains a blocked launch in the user's language and may be
  empty when launching works.

Search, filters, selection, and navigation are local to the theme. Treat every
string and description as untrusted text; insert it with `textContent`, never
with `innerHTML`.

### Sending an action

Send `type: "action"` with one of these actions. The host validates the game ID,
the action, and the current operation state.

```js
function sendAction(action, gameId) {
  if (state.busy) return; // the host also rejects concurrent operations
  parent.postMessage({ channel: CHANNEL, version: VERSION, type: "action", action, gameId }, "*");
}

sendAction("launch", game.id);
```

| Action | Payload | Host behavior |
| --- | --- | --- |
| `launch` | `gameId` | Starts the game through its configured runner. Rejected when the game is not installed or cannot launch. |
| `install` | `gameId` | Runs the store's installer command. Rejected when installed or without `install`. |
| `uninstall` | `gameId` | Asks for confirmation, then runs the uninstall command. Rejected when not installed or without `uninstall`. |
| `favorite` | `gameId`, `favorite` (boolean) | Persists the flag and publishes an updated state. The host replies with `type: "actionResult"`, including `ok` and an optional error. |
| `properties` | `gameId` | Opens the native Playnux properties dialog. |
| `addGame` | — | Opens the native Add game dialog. |
| `settings` | — | Opens the fixed Appearance settings. |
| `store` | — | Opens the fixed Plugin Store. |
| `installed` | — | Opens the fixed Installed plugins screen. |
| `notifications` | — | Opens Playnux notification history. |
| `enterBigPicture` | — | Enters the host's Big Picture mode. |
| `exitBigPicture` | — | Returns to the library. |

The theme does not run commands and does not receive success or error text from
a command. While an operation runs, `busy` is true and the affected game's
`operation` changes; the host keeps progress feedback, uninstall confirmation,
error notifications, and operation locking. Refresh installed state from the
next `state` message after the store syncs.

The favorite action is the only one with a direct reply:

```js
let favoritePending = false;

function toggleFavorite(game) {
  if (favoritePending) return;
  favoritePending = true;
  renderFavoriteButton(game, true);
  sendActionWithPayload("favorite", game.id, { favorite: !game.favorite });
}

// In the message listener:
if (data.type === "actionResult" && data.action === "favorite") {
  favoritePending = false;
  if (!data.ok) showNotice(data.error || "Could not update favorite status.");
  render(); // the host sends the refreshed state separately
}
```

### Requesting plugin data

Plugin data is requested explicitly for the selected game. This avoids sending
every plugin's values for the whole library.

```js
function requestGamePlugins(game, requestId) {
  parent.postMessage({
    channel: CHANNEL,
    version: VERSION,
    type: "request",
    request: "gamePlugins",
    gameId: game.id,
    requestId, // a new value per selection, for example "selection-42"
  }, "*");
}
```

The host answers with:

```json
{
  "channel": "playnux:theme",
  "version": 1,
  "type": "plugins",
  "gameId": "game-id",
  "requestId": "selection-42",
  "status": "ready",
  "blocks": []
}
```

`status` is `ready`, `empty`, or `error`. `error` is a user-facing message and is
present only for `error`. A slow response can arrive after the selection
changes: ignore it unless both `gameId` and `requestId` match the latest
request.

```js
let latestPluginRequest = "";

function applyPluginData(data) {
  if (data.gameId !== selectedGameId || data.requestId !== latestPluginRequest) return;
  // Render blocks. Keep other blocks visible when one block has an error.
  renderPluginBlocks(data.status === "error" ? [] : data.blocks, data.error);
}
```

Each block uses the public compatibility contract:

| Block field | Meaning |
| --- | --- |
| `plugin_id` | Registered compatibility plugin ID. For display only. |
| `name` | Plugin display name. |
| `error` | Optional plugin-specific error; other blocks still load. |
| `fields` | Declared values that apply to this game. |

Each field contains `key`, `label`, `type`, `slot`, `priority`, and `value`.
`type` is `text`, `long_text`, `number`, `score`, `boolean`, `date`, `url`,
`list`, or `json`. `slot` is the plugin's suggested area and `priority` orders
fields inside a block; both are hints.

- Text, number, score, date, boolean, URL, and list values are simple scalars.
- `json` values are structured objects. Render the fields you recognize and
  keep the raw value available in an optional details view.
- A block with `error` did not load; show the error without hiding the others.
- An empty `blocks` array means no loaded plugin applies to this game.

There is no API to call arbitrary plugin methods, read plugin credentials, or
reach the Wails bridge.

## Responding to the text scale

The host sends `textScale`; use it as a multiplier so the interface grows on
large displays and with the user's interface size. A practical pattern is one
CSS variable on the root and `rem` sizes everywhere:

```js
document.documentElement.style.setProperty("--theme-scale", String(data.textScale));
```

```css
:root {
  /* Fluid baseline: the window and the user scale both matter. */
  font-size: calc(clamp(13px, 0.42vw + 8.4px, 20px) * var(--theme-scale, 1));
}
```

Avoid fixed pixel heights for text containers. A larger scale must reflow, not
clip.

## Fixed System screens

Settings, Plugin Store, Installed, Add game, notifications, and Properties belong
to Playnux. A theme can ask the host to open them but cannot replace their layout
or controls. An HTML theme may declare `style` to provide the allowed color and
typography tokens for those fixed dialogs; structure, field behavior, and the
settings list always remain the System's.

A CSS-only theme continues to style the built-in interface exactly as before.

## Big Picture

Appearance has two independent choices:

- **Theme** — the library and normal screens. It lists `surface: "app"` and
  `surface: "both"` packages.
- **Big Picture theme** — only Big Picture. It lists `surface: "big-picture"` and
  `surface: "both"` packages, and defaults to “Use the library theme”.

The theme can send `enterBigPicture` and `exitBigPicture`. The host owns the
native window, full screen, focus restoration, and the fade between the library
and Big Picture. On entry it covers the window, enters full screen, creates the
theme frame, waits for its `ready` message, and then reveals it. On exit the
cover fades in before the frame is removed. A theme does not resize or
unfullscreen the window itself. With transitions disabled, or with the operating
system's reduced-motion preference, the switch is immediate.

A theme that provides its own Big Picture menu should send
`ownsBigPictureControls: true` and keep a visible Settings action and an Exit
action.

## What API v1 supports

| Capability | Public in API v1 |
| --- | --- |
| List, Grid, and Big Picture layout and navigation | Yes — the theme owns all three. |
| Search, filters, and selection | Yes — filter the public game snapshot locally. |
| Game metadata, scores, playtime, and artwork | Yes. |
| Installed, favorite, hidden, and custom state | Yes. |
| Launch, install, and uninstall availability | Yes — through `capabilities`. |
| Launch, install, and uninstall flows | Yes — through actions; the host keeps confirmation and operation locking. |
| Properties, Add game, Settings, Plugin Store, Installed, notifications | Yes — the native screens open. |
| Compatibility values | Yes — the `gamePlugins` request returns the same blocks as the native screen. |
| Big Picture window and full-screen transition | Yes — the host controls it. |
| Store sync, login, metadata enrichment, artwork picker | No — System screens. |
| Launch options, Proton runner, command arguments | No — native Properties. |
| Install/download progress stream | No — the API exposes `busy` and `operation`, not progress events. |
| Library-level plugin fields and plugin settings | No — only game compatibility fields are public. |
| Server-side search or paging for themes | No — themes receive the current snapshot and filter locally. |
| Persistent theme storage | No — the sandbox has no same-origin storage; keep state in memory or use hash routes. |
| Native window controls beyond entering/exiting Big Picture | No. |
| Direct Wails, Core, filesystem, or credential access | Never. |

## Development and packaging

In a Playnux development checkout, the dev view can serve a theme folder with
mock games, capabilities, plugin data, and delayed responses. Preview actions do
not run real commands.

Keep JavaScript inside the package. The theme frame loads through the `wails:`
scheme and its CSP does not allow remote script hosts; `index.html`, modules,
and relative assets must travel in the ZIP.

The package ZIP has `plugin.json` at its root and can be installed with
**Settings → Plugins → Store → Install from file**. Themes are installed under
`~/.local/share/playnux/themes/<id>/`.

## Saved compatibility reports

Plugins can opt into a persistent cache for their public compatibility fields by
implementing `CompatibilityCacheTTL() time.Duration`. The host stores the latest
successful response per game and plugin, scoped to its version and the game
identity used for the lookup. ProtonDB and anti-cheat reports refresh on demand
after 14 days. The host shows saved data immediately and refreshes it in the
background. A failed refresh keeps the saved data and waits 30 minutes before
trying again.

Compatibility blocks may include `checked_at` (an RFC 3339 timestamp) and
`stale: true` when the saved report has passed its refresh interval. Themes
should keep those fields visible and label their age. A first lookup still needs
a working source. The cache stores display data, so plugins must keep credentials
out of report values.
