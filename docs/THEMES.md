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
| CSS only | `style: "theme.css"` | Colors and typography of the fixed Playnux screens (System dialogs, Settings, Properties). It does not draw the library. |
| HTML frontend | `entry: "index.html"` and optional `style` | The whole library and Big Picture screen, inside an isolated frame; `style` optionally styles the fixed dialogs. |

## Package

Put `plugin.json` and the entry HTML at the root of the ZIP. Bundle JavaScript,
CSS, fonts, and artwork alongside the entry and refer to them with relative URLs.
The installed package must not need Node.js, PHP, a development server, or a
remote runtime.

```json
{
  "apiVersion": 3,
  "apiMinorVersion": 1,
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
  fixed Playnux screens; it provides the allowed palette tokens and does not
  draw the library.
- `style` is optional with an entry. It supplies the allowed color and
  typography tokens for the fixed System dialogs.
- A theme cannot declare capabilities, settings, slots, or data fields. It is a
  presentation package, not a logic plugin.

## Browser API v3

The theme sends messages to `parent` with `channel: "playnux:theme"`,
`version: 3`, and a `type`. Accept messages only when `event.source === parent`
and both the channel and the version match.

```js
const CHANNEL = "playnux:theme";
const VERSION = 3;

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
      // Surface, text scale, busy flag and preferences (no library list).
      applyState(data);
      break;
    case "libraryChanged":
      // Query the library again through request: "games".
      loadGames();
      break;
    case "gamesUpdated":
      // Patch the cached games that changed, or query again.
      patchGames(data.games);
      break;
    case "gameDataResult":
      // Full game data plus all plugin namespaces for one selected game.
      applyGameData(data);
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
| `reducedEffects` | boolean | `true` when the user disables visual effects or the OS requests reduced motion. The shared runtime sets `data-reduced-effects` on the document root and exposes `--pn-effects-enabled: 0`. Themes should disable nonessential animation, blur, backdrop-filter, filters and shadows, while keeping focus and selection feedback legible. |
| `notificationCount` | number | Count of retained System game notifications. Use it only to show a badge; notification history remains System-owned and opens with `action("notifications")`. |
| `downloadProgress` | object, optional | Read-only System queue snapshot: `active`, `label`, current `item`, `total`, `finished`, `failures`, and optional `error`. Themes may display and locally dismiss a completed summary; the System owns queueing and execution. |
| `language` | string | The interface language, `en` or `pt-BR`. Present since the runtime shipped. |
| `themeId` | string | The package id, such as `steam-theme`. Empty in the development preview. |
| `preferences` | object | The small JSON object this theme stored, or `{}`. See *Theme preferences*. |

### Reduced effects and solid surfaces

The shared theme runtime sets `--pn-effects-enabled` to `0` and adds
`data-reduced-effects` to the document root when the user or operating system
requests reduced effects. `reducedEffects` and `data-reduced-effects` are the public contract. In that mode its built-in toast, keyboard keys,
settings drawer, search panel, and their scrims switch from translucent fills
to opaque surface tokens. It also disables transitions, animation, blur,
filters, and shadows for the shared runtime elements.

Themes can use `--pn-effects-enabled` in their own CSS to disable optional
effects. Themes that customize translucent runtime surfaces should provide
matching solid companions so the reduced mode preserves their palette:

```css
:root {
  --pn-surface: rgba(12, 19, 26, .94);
  --pn-surface-raised: rgba(255, 255, 255, .08);
  --pn-surface-hover: rgba(255, 255, 255, .16);
  --pn-surface-solid: #0c131a;
  --pn-surface-raised-solid: #20272e;
  --pn-surface-hover-solid: #303b46;
  --pn-overlay-solid: #090e13;
  --pn-overlay-strong-solid: #090e13;
  --pn-surface-input-solid: #080c10;
}
```

The solid companions are optional; the runtime supplies dark neutral defaults
when they are omitted. A theme's own CSS is outside the shared runtime's
control, so custom translucent panels, overlays, and effects must also respond
to `data-reduced-effects` or `--pn-effects-enabled` themselves. Keep focus and
selection states visible when simplifying those styles.

The state message does not carry the library. A theme queries the games it
needs with `request: "games"` (or `getGames()` from the shared runtime) and
refreshes on `libraryChanged`/`gamesUpdated`. Each game has this public shape:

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

Search, filters and sorting are Core queries through `getGames`: themes must
not require a full-library snapshot or reproduce business filters locally.
Selection, layout and navigation stay local to the theme. Treat every string
and description as untrusted text; insert it with `textContent`, never with
`innerHTML`.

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
| `gameMenu` | `gameId`, `x`, `y` | Opens the System-owned game context menu at the point (iframe coordinates). The host validates that the game is visible and adds plugin entries itself. |
| `closeGameMenu` | — | Closes the System-owned game context menu, when it is open. |
| `addGame` | — | Opens the native Add game dialog. |
| `settings` | — | Opens the fixed Appearance settings. |
| `syncAll` | — | Asks the System UI to synchronize connected libraries. |
| `metadata` | — | Opens the System metadata download dialog. |
| `plugins` | — | Opens plugin management in System settings. |
| `updates` | — | Opens the System update check. |
| `store` | — | Opens the fixed Plugin Store. |
| `installed` | — | Opens the fixed Installed plugins screen. |
| `notifications` | — | Opens Playnux notification history. |
| `closeNotifications` | — | Closes Playnux notification history, when it is open. |
| `enterBigPicture` | — | Enters the host's Big Picture mode. |
| `exitBigPicture` | — | Returns to the library. |

The shared runtime opens the System game menu automatically when the user
right-clicks an element carrying `data-game-id` (set it on game cards, rows and
Big Picture cards). A theme can also call `bridge.action("gameMenu", game.id,
{ x, y })` from its own button. The menu entries belong to System: Play or
Install, Properties, Launch options, cover/icon editing, metadata download,
Hide from library, and the game-context plugin entries projected by
`getGameActions()`. Do not build a private game menu or add browser entries such
as Reload, Open in new frame or Inspect. The shared runtime also hides the
WebView browser context menu in System, theme iframes and plugin pages.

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

### Requesting game data

The selected game's data is requested on demand. The response contains the
standard `game` fields and all plugin namespaces. Images remain URL/path
references; this response does not transfer image bytes.

```js
function requestGameData(game, requestId) {
  parent.postMessage({
    channel: CHANNEL,
    version: VERSION,
    type: "request",
    request: "gameData",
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
  "type": "gameDataResult",
  "gameId": "game-id",
  "requestId": "selection-42",
  "data": {
    "game": { "name": "Example" },
    "plugins": {
      "protondb": {
        "name": "ProtonDB",
        "definition": [{ "key": "rating", "label": "Rating", "type": "text", "entity": "game" }],
        "fields": { "rating": "gold" },
        "checkedAt": "2026-12-12T12:00:00Z",
        "expiresAt": "2026-12-19T12:00:00Z"
      }
    }
  }
}
```

The raw bridge also supports `request: "trailerSources"` for themes that do not
load the shared runtime. Send the selected `gameId`, a unique `requestId`, and
optional `highQuality: true`; the host answers with a `trailerSources` message
containing that game/request ID, `sources: string[]`, and `youtubeUrl: string`.
The host validates the game and returns only provider URLs it can expose, plus
a local wrapper URL when a validated YouTube trailer exists. Empty values mean
no source is available. Match both IDs before using the result and ignore stale
responses after selection changes. The runtime's `getTrailerSources()` wraps
this request and resolves to empty arrays/strings on timeout or invalid game.

The raw bridge also accepts `request: "games"` and the shared runtime wraps it
as `getGames(options)`. `options` accepts `search`, `fields`, `filters`, `sort`
(`field`, `order`), `limit` and `offset`. Filters have `installed`, `favorite`,
`recent`, `source` (array of source ids), plus nested `all`/`any` (arrays of
filters) and `not` (one filter). The host drops `hidden`, so themes never
receive hidden games. The answer is a `gamesResult` message with `requestId`
and either `result` (`items`, `total`, `limit`, `offset`, `counts`, `sources`)
or `error`. Each item uses the public game shape below, narrowed by `fields`
when requested. Match the `requestId` before using a response. When games
change, the host sends `gamesUpdated` with the changed items and
`libraryChanged` when the visible query result may have changed; re-query
instead of expecting a new full snapshot.

Themes can request executable game-context menu entries with
`getGameActions(gameId)`. The host verifies that the game exists and is not
hidden, then reads installed plugin manifests locally and returns at most 64
small entries:

```ts
const actions = await bridge.getGameActions(game.id);
// [{ id, label, pluginId, actionId?, screenId?, location: "game" }]
const item = actions[0];
if (item.actionId) await bridge.run(item.actionId, { gameId: game.id });
else if (item.screenId) await bridge.openPluginPage(item.pluginId, item.screenId, game.id);
```

Only enabled, loaded plugins' `menuActions` with `location: "game"` are
included, capped at 64. An entry contains exactly one of `actionId` (which must
reference a declared action) or `screenId` (which must reference a declared
game-scoped page). `run()` executes action entries. `openPluginPage()` asks the
host to open screen entries in the native System dialog; the host rechecks that
the plugin declared that page for a game menu before opening it. The plugin
page remains System-owned and is not rendered inside the theme. The response
never includes the manifest, settings, or credentials. Labels use the active
interface language, then English, then the manifest label.

Match both IDs before rendering, so a slow response cannot replace data for a
newer selection. An `error` property on `gameDataResult` means the read failed.
An empty `plugins` object means no plugin has saved extra data for that game.
Each namespace's `definition` describes its fields, while `fields` contains
current values keyed by `key`. Image values are URL/path references, not image
bytes.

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

## Shared theme runtime (optional)

Playnux ships a runtime that owns the parts every theme used to rewrite: the
bridge envelope, controller and keyboard input, focus navigation, controller
glyphs, the theme settings drawer, the on-screen keyboard, locale formatting,
sorting helpers, and preference persistence. A theme keeps its markup,
layout, animation, and skin; it loads the runtime with two tags:

```html
<link rel="stylesheet" href="/theme-runtime/v3/playnux-theme.css">
<script src="/theme-runtime/v3/playnux-theme.js"></script>
```

The v3 contract is served from `/theme-runtime/v3/`. Themes built for an older
bridge version must update to v3. If a selected HTML theme has no valid entry or
does not complete the v3 ready handshake, Playnux shows the System recovery
panel instead of an empty surface. This bridge version is separate from
`plugin.json` `apiVersion`, which versions plugin contracts. The runtime is a
classic script assigned to `window.PlaynuxTheme`; a sandboxed frame has an opaque
origin, so a module script would be a cross-origin request. It is served by
Playnux itself, next to the built-in Playnux Dark theme package, and the frame's
CSP allows it.

The runtime is additive. Everything in *Browser API v3* stays normative and
works without it; the runtime never replays or reorders host messages. Library
views query Core through `getGames` and subscribe to `onGamesUpdated` and
`onLibraryChanged`; the runtime no longer publishes a full-library snapshot.

```js
const { bridge, input, nav, glyphs, data, settings, keyboard, ui, i18n } = window.PlaynuxTheme;
```

| Member | What it does |
| --- | --- |
| `bridge.connect(options)` | Validates inbound messages, publishes the state, and wraps `ready`, `action`, `request`, trailer-source requests, artwork optimization, and preference messages. Options: `ownsLibraryControls`, `ownsBigPictureControls`, `onState`, `onGamesUpdated`, `onLibraryChanged`, `onActionResult`, `onPreferences`, `onOpen`. Set a controls flag only when the theme supplies equivalent controls for that surface. Returns `ready()`, `action(name, gameId, extra)`, `getGameData(gameId)`, `addGameData(gameId, update)`, `getGameLaunch(gameId)`, `addGameLaunch(gameId, update)`, `run(actionID, args?)`, `getGames(options?)`, `getTrailerSources(gameId, highQuality?)`, `optimizedArtwork(path, pixels, fitType?)`, `getPreferences()`, `addPreferences(values)`, `state()`, `language()`, and `preferences`. |
| `bridge.selectedGame(state, id)` | Looks a game up in an optional local cache (`state.games` is not sent by the host). |
| `input.readPad(bindings?)` | Snapshot of the first pad on the standard mapping, with a `0.55` stick dead zone. |
| `input.createInput({ onAction, onRepeat, isActive })` | Merges pad and keyboard into one action stream with edge detection and key repeat. Actions: `left`, `right`, `up`, `down`, `accept`, `back`, `cancel`, `menu`, `view`, `options`, `leftShoulder`, `rightShoulder`, `leftTrigger`, `rightTrigger`, `leftStick`. Also `input.readPad`, `input.actionsOf`, `input.bindKeys`, `input.DEFAULT_KEYS`, `input.STANDARD_BINDINGS`. |
| `nav.stepGrid(index, length, columns, direction)` | Pure row-major walk over a grid. `nav.gridColumns(node)` reads the resolved column count from CSS. |
| `nav.moveFocus(nodes, delta, { wrap })`, `nav.focusFirst`, `nav.reveal`, `nav.stepRing`, `nav.isFirstRow`, `nav.isVisible`, `nav.visible`, `nav.focusWithin` | Focus helpers. |
| `glyphs.setScheme("xbox" \| "playstation")`, `glyphs.render(node, items)`, `glyphs.fill(root)`, `glyphs.padIcon(button)`, `glyphs.shoulderIcon(side)`, `glyphs.keyboardIcon()`, `glyphs.scheme()` | Draws the face buttons, shoulders, and keyboard icon, and fills `[data-pn-icon]` placeholders. Colors come from `--pn-pad-*` tokens. |
| `search.createSearch({ overlay, input, keyboard, games, filter, sort, results, onChange, onSubmit, onClose, onOpen, returnFocus })` | The whole Big Picture search flow: open, filter while typing, Enter hides only the keyboard and moves focus onto the cards in `results` so a controller can pick a game, Back steps out of the results and then closes and clears the query. `open`, `close`, `submit`, `isOpen`, `query`, `setQuery`, `results`, `handleAction`. |
| `settings.createSettings({ root, rows, title, description, classes })` | Theme settings drawer from a row schema (`segmented`, `toggle`, `action`). Handles its own focus walk; `handleAction(action)` consumes a pad action while it is open. |
| `keyboard.createKeyboard({ root, input, onChange, onSubmit })` | On-screen keyboard with shift/caps, caret keys, and pad hints. It spans `--pn-keyboard-width` (95% of the window by default), and the runtime's search panel matches it. |
| `data.*` | `filterGames`, `sortGames`, `matchesFilter`, `primaryActionOf`, `primaryLabel`, `primaryDisabled`, `operationLabel`, `formatNumber`, `formatHours`, `formatLastPlayed`, `formatRelease`, `formatSize`, `artworkURL`, `artworkThumbnailURL`, `loadArtwork`, `setArtwork`, `initials`, `displayName`. |
| `ui.createToast`, `ui.startClock` | Transient status line and the top-bar clock. |
| `i18n.language()`, `i18n.locale()`, `i18n.t(key)` | The host language and the runtime's own small vocabulary. |

`data.loadArtwork(image, source, role, onFailure?)` is the standard image
loader for HTML themes. It calls the same underlying loader used by Playnux
Dark, requests a Core-optimized image for the artwork role, retries
the original source if thumbnail generation or loading fails, then calls
`onFailure` if the original also fails. Supported roles are
`icon`, `cover`, `cover-hd`, `banner`, `banner-hd`, `big-banner`, `logo`,
`logo-hd`, `carousel`, and `carousel-hd`. `data.artworkThumbnailURL(source,
role, element)` returns the optimized URL for themes that need to load the image
into a CSS background or preload it themselves; pass the actual element so the
runtime measures its rendered width or height and multiplies by device pixel
ratio. If the element has no measurable size, the helper returns the source
unchanged. Playnux stores generated
images in its cache; the browser reuses those responses from its HTTP
cache. The current endpoint is `/artwork/optimized/{width|height}/{pixels}?src=...`.
Themes should keep layout, lazy-loading policy, transitions, and fallback
appearance, but should not build their own thumbnail URL or retry logic.

### Theme preferences

A theme asks the host to store a small JSON object instead of keeping state in
memory. The sandbox has no same-origin storage, so this is the only way a
choice survives closing the window:

```js
const theme = bridge.connect({ onState: render });
theme.preferences.set("controller", "playstation");
const scheme = theme.preferences.get("controller", "xbox");
theme.ready();
```

The runtime sends `{ type: "preferences", values }`; the Core stores one object
per theme id and republishes it in every `state` message. Limits: 64 top-level
keys, 16 KB of JSON, and 2 KB per string. Values are scalars or small arrays of
scalars; a theme must not store artwork or a data URL (the avatar in the
Steam-like theme stays in `sessionStorage`). A theme that never stored anything
receives `{}`.

Trailer playback is optional and belongs to the theme. Expose a user setting,
persist it as a preference, and request sources only while enabled and while a
game is visible. `getTrailerSources` returns
`{ sources: string[], youtubeUrl: string }`: `sources` contains available
direct provider URLs, and `youtubeUrl` is a Playnux-hosted loopback player for a
validated YouTube trailer. Either may be empty. `highQuality` is optional and
defaults to `false`. The host supplies sources; the theme owns playback,
autoplay policy, stopping media on selection/surface/visibility changes, and
fallback UI. Do not request or keep trailers for the whole library.

This runtime example applies to any HTML theme. Add a toggle to the theme's
settings drawer and request the current game's source only after the user
enables it:

```js
const theme = bridge.connect({ onState: render });
const trailersEnabled = () => theme.preferences.get("trailers", false) === true;

const settings = runtime.settings.createSettings({
  root: settingsRoot,
  rows: () => [{
    type: "toggle",
    label: "Background trailers",
    value: trailersEnabled(),
    onChange(enabled) {
      theme.preferences.set("trailers", enabled);
      if (!enabled) stopTrailer();
      else loadTrailerForVisibleGame();
    },
  }],
});

async function loadTrailerForVisibleGame() {
  const game = selectedGame();
  if (!trailersEnabled() || !game) return;
  const { sources, youtubeUrl } = await theme.getTrailerSources(game.id, false);
  if (!trailersEnabled() || selectedGame()?.id !== game.id) return;
  // Prefer the validated local player when available; otherwise select a
  // supported direct video URL. stopTrailer() pauses and releases old media.
  startTrailer(youtubeUrl || chooseSupportedVideo(sources));
}
```

`runtime` is `window.PlaynuxTheme`. Stop the active player when the setting is
disabled, the selected game changes, the theme leaves its media screen, or the
document becomes hidden.

### Styling the runtime

Every runtime element carries `pn-*` classes and lives in the
`playnux-runtime` cascade layer, so an unlayered theme stylesheet always wins.
The drawer and the keyboard also accept `classes` overrides, which is how an
existing stylesheet keeps styling them. Tokens:

```css
:root {
  --pn-pad-face: #14181f;
  --pn-pad-accept: #52c41a;   /* also back, options, view */
  --pn-accent: #66c0f4;
  --pn-surface: rgba(12, 19, 26, .94);
  --pn-surface-raised: #263543;
  --pn-surface-hover: #2a475e;
  --pn-border: rgba(255, 255, 255, .1);
  --pn-text: #c7d5e0;
  --pn-text-muted: #8f98a0;
  --pn-radius: .25rem;
  --pn-motion: .16s;
  /* The keyboard and the search panel it sits in: 95% of the window is the
     default everywhere. Change this token to resize both. */
  --pn-keyboard-width: 95vw;
  /* Keys fill the row; these two set their height and letter size. */
  --pn-key-height: clamp(2.9rem, 5vw, 4rem);
  --pn-key-font-size: clamp(1.1rem, 1.8vw, 1.5rem);
}

/* The runtime publishes the chosen scheme for scheme-specific colors. */
:root[data-pad-scheme="playstation"] { --pn-pad-accept: #60a5fa; }
```

`templates/themes/big-picture` is the smallest screen that uses this runtime:
a cover grid, controller navigation, the hint bar, the search overlay, and the
on-screen keyboard are all shared code. `templates/themes/complete` adds the
library views, details, plugin data, and the settings drawer on top of it.

### Plugin page tokens

Plugin pages hosted by the System use a separate, public `--pnx-*` token set so
they follow the active System palette without depending on theme-runtime
`--pn-*` names. The host injects the active palette and the plugin runtime maps
it to semantic background/surface/text/border/accent/status, spacing, radius,
typography, control sizing, focus and state tokens. Existing names are
backwards-compatible; plugin pages may override them. New public tokens and
`.pnx-*` components should be documented here before consumers rely on them.
The host also exposes the reduced-effects policy through
`data-reduced-effects` and `--pn-effects-enabled`; plugin pages should honor it
for their own optional decoration. The application does not guarantee that CSS
can disable WebView GPU acceleration. See [Plugin pages](CONTRACTS.md#plugin-pages).

## Fixed System screens

Settings, Plugin Store, Installed, Add game, notifications, and Properties belong
to Playnux. A theme can ask the host to open them but cannot replace their layout
or controls. An HTML theme may declare `style` to provide the allowed color and
typography tokens for those fixed dialogs; structure, field behavior, and the
settings list always remain the System's.

A CSS-only theme supplies the allowed palette tokens for the fixed System
screens. The library and Big Picture are drawn by the selected HTML theme
(Playnux Dark by default).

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

## What API v3 supports

| Capability | Public in API v3 |
| --- | --- |
| List, Grid, and Big Picture layout and navigation | Yes — the theme owns all three. |
| Search, filters, sorting and selection | Yes — query Core with `getGames`; keep selection local. |
| Game metadata, scores, playtime, and artwork | Yes. |
| Installed, favorite, hidden, and custom state | Yes. |
| Launch, install, and uninstall availability | Yes — through `capabilities`. |
| Launch, install, and uninstall flows | Yes — through actions; the host keeps confirmation and operation locking. |
| Properties, Add game, Settings, Plugin Store, Installed, notifications | Yes — the native screens open. |
| Game and plugin data | Yes — `getGameData(gameId)` returns the standard game fields and all plugin namespaces for that game; `addGameData`, `getGameLaunch`, and `addGameLaunch` edit saved data without starting games. |
| Plugin actions | Yes — `run(actionID, args?)` calls a manifest-declared action with the `<pluginID>.<action>` ID and structured JSON; theme shell actions keep their existing API. |
| Game-context plugin menu entries | Yes — `getGameActions(gameId)` returns allowlisted actions and page links for visible games; `run()` executes actions and `openPluginPage()` opens declared pages in the System UI. |
| Trailer sources | Yes — `bridge.getTrailerSources(gameId, highQuality?)` returns available direct URLs and/or a validated local YouTube player URL. Themes control whether trailers are enabled and own playback and cleanup. |
| Big Picture window and full-screen transition | Yes — the host controls it. |
| Store sync, login, metadata enrichment, artwork picker | No — System screens. |
| Launch options, Proton runner, command arguments | No — native Properties. |
| Install/download progress | Yes — the read-only `downloadProgress` snapshot in `state` shows the System queue; the System owns queueing and execution. |
| Library-level plugin fields and plugin settings | No — themes receive data for the selected game only. |
| Server-side search or paging for themes | Yes — `getGames({ search, filters, sort, limit, offset })`. |
| Persistent theme storage | Yes — through the runtime's `preferences` message; the host stores one small object per theme. |
| Native window controls beyond entering/exiting Big Picture | No. |
| Direct Wails, Core, filesystem, or credential access | Never. |

## Minimal examples

| Template | Surface | What it is for |
| --- | --- | --- |
| [`../templates/themes/minimal`](../templates/themes/minimal/) | app | One HTML file on the raw bridge. The smallest thing that works. |
| [`../templates/themes/big-picture`](../templates/themes/big-picture/) | big-picture | The minimum Big Picture: grid, controller navigation, hints, and search. |
| [`../templates/themes/complete`](../templates/themes/complete/) | both | A complete theme: List, Grid, details, plugin data, and Settings drawer. |

All three run in the development preview without being installed. Pass
`?theme=<id>` for a library theme and `?big-picture=<id>` for a Big Picture
one; the templates live in the SDK checkout that `make dev-view` reads.

## Development and packaging

In a Playnux development checkout, the dev view can serve a theme folder with
mock games, capabilities, plugin data, and delayed responses. Preview actions do
not run real commands.

Keep JavaScript inside the package. The theme frame loads through the `wails:`
scheme and its CSP does not allow remote script hosts; `index.html`, modules,
and relative assets must travel in the ZIP.

The frame is a sandboxed document (`sandbox="allow-scripts"`, opaque origin), and
the entry response sets `Content-Security-Policy: sandbox allow-scripts;
default-src 'none'` plus same-package script/style, `https:` images and media,
and local fonts. There is no `connect-src`, so `fetch`, `XMLHttpRequest`,
WebSocket, and forms are blocked: a theme cannot call a web API directly. Remote
images and media still load and are visible to their host, so keep every asset
in the package when the theme must not contact other hosts.

The package ZIP has `plugin.json` at its root and can be installed with
**Settings → Plugins and stores… → Store → Install from file…**. Themes are installed under
`~/.local/share/playnux/themes/<id>/`.

## Game data freshness

Each plugin namespace for a game may include `checkedAt` and `expiresAt`.
`expiresAt` is optional; when present, the Core scans expired records at most
once every 24 hours and calls that namespace's plugin `RefreshGameData` method.
The plugin can read the current full `GameData`, fetch updated information, and
write it through `AddGameData`. If refresh fails, the saved values and expiry
remain unchanged and the Core tries again on the next daily scan. Themes can
show `checkedAt`/`expiresAt` to label saved values; they should not perform the
provider refresh themselves. Store URLs and paths in data fields, not image
bytes.
