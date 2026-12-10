# Example theme

A minimal, installable frontend built with plain HTML, CSS, and JavaScript. It is
small on purpose: every message it exchanges with the host is visible in
`theme.js`, so the [Playnux theme API](../../docs/THEMES.md) can be followed
end to end.

## What it demonstrates

- **List, Grid, and Big Picture.** The theme owns the layout and navigation for
  both surfaces. It changes the header, the card layout, the selected game view,
  and the Big Picture shelf without touching the host DOM.
- **Artwork and game metadata.** It shows covers, backdrop, name, source,
  installation state, release year, playtime, genres, and the public
  description.
- **Selection and local search.** Search filters the current library snapshot;
  selection requests plugin data for that game.
- **Available actions only.** Play, Install, and Uninstall appear only when the
  host's `capabilities` allow them. Properties opens the native dialog. The
  header also opens the native Add game, Plugin Store, Installed, and Settings
  screens.
- **Busy and operation state.** While Playnux launches, installs, or uninstalls,
  actions are disabled and the affected button shows its operation. The host
  still asks for uninstall confirmation and reports errors in Notifications.
- **Plugin data.** The side panel shows a generic text/boolean field and a
  structured `json` value with selected keys plus a raw JSON view. It handles
  loading, no plugin data, plugin errors, request failures, and a response that
  arrives after another game was selected.
- **Big Picture independently.** A theme can be selected for the library and a
  different one for Big Picture. This theme supports `surface: "both"` and asks
  the host to enter or leave Big Picture; the host owns the native window and
  full screen.

## Run it

In a Playnux development checkout with this SDK beside it:

```bash
make dev-view
```

Open `http://127.0.0.1:9246/?theme=theme-example`. The preview uses mock games
and fake plugins. Actions never start a real game or installer.

The preview includes an installed Steam game with plugin data, an installable
GOG game with a generic field, a Linux game without install/uninstall
capabilities, a game with no plugin data, a plugin error, and a delayed plugin
response.

## Install it

From the SDK root:

```bash
make pack DIR=templates/example-theme
```

In Playnux, open **Settings → Plugins → Store → Install from file**, choose the
generated ZIP, then select **Example Theme** in **Appearance**. The Big Picture
theme has its own selector and can stay on another theme.

## Packaging and technology

This theme needs no build step. The ZIP contains `plugin.json` at its root,
`index.html`, `theme.js`, and `theme.css`. To use React, Vue, Svelte, or any
other web toolchain, build the static output and place the generated entry HTML
and assets in the package. No development server or Node.js runtime is used by
Playnux. Scripts must ship as local package files: the theme CSP allows the
host's `wails:` scheme and inline code, not remote script hosts or CDNs.

## Limitations

A theme is a frontend, not a second Core. Store login and sync, metadata
downloads, artwork editing, launch options, download progress, and the fixed
System layouts remain inside native Playnux. The bridge exposes public game and
compatibility data only; it never exposes filesystem paths, executables,
arguments, credentials, Wails, or arbitrary plugin methods. Theme state is kept
in memory because the isolated frame has no same-origin storage.

The host owns the fade in and out of Big Picture. This theme only sends
`enterBigPicture`/`exitBigPicture` and reports `ready`; it does not resize, go
full screen, or draw the host cover.
