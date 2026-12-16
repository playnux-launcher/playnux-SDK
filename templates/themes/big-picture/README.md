# Minimal Big Picture

The smallest Big Picture a theme can ship and still feel complete: a cover
grid, controller and keyboard navigation, the footer hint row, and search. It
is a Big Picture theme only (`surface: "big-picture"`), so the library keeps
whatever theme the user picked for it.

The whole screen is about 180 lines of JavaScript. Everything reusable —
bridge, input, navigation, glyphs, keyboard, search — comes from the shared
runtime.

## The navigation system

| Piece | Runtime member | What the theme supplies |
| --- | --- | --- |
| Pad and keyboard actions | `input.createInput({ onAction, onRepeat })` | What each action does. |
| Focus walk over the grid | `nav.stepGrid(index, length, nav.gridColumns(grid), direction)` | The selected id. |
| Scrolling the selection into view | `nav.reveal(card, "center")` | The card node. |
| Footer hints | `glyphs.render(hints, [{ button, label }])` | The labels. |
| Search | `search.createSearch({ overlay, input, keyboard, games })` | The overlay and field markup. |
| On-screen keyboard | `keyboard.createKeyboard({ root, input })` | The container. |

Actions: **A** plays (or installs) the selected game, **B** leaves Big Picture,
**Y / View** opens the search, **Options / Menu** opens the native Settings,
and the arrows walk the grid. The search closes on **B**, and closing it always
clears the query, so the library behind it is never left filtered. **Enter**
only folds the on-screen keyboard away and moves focus onto the results: the
field keeps the query, the cards stay on screen, and the pad can pick one.

`ownsBigPictureControls` is left off, so the host keeps its fixed Settings and
Exit dock. Send it as `true` only when the theme provides both actions itself.

## Run it

```bash
make dev-view
```

Then open
`http://127.0.0.1:9246/?big-picture=minimal-big-picture` and press Big Picture
(or open it from the library). The preview serves the folder directly from the
SDK checkout. Actions never start a real game.

## Build and preview

Copy the theme into your project's `themes/` folder. Preview it with
`make dev-view` from a Playnux development checkout.

## What to add next

- A recent shelf with `nav.stepRing` for a horizontal row.
- Per-game details and plugin data, as in
  [`../example-theme`](../complete/).
- A settings drawer with `settings.createSettings` and
  `ownsBigPictureControls: true`.
