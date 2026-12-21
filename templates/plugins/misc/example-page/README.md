# HTML page example

A complete copyable utility plugin: Go backend + `plugin.json` + HTML pages.
The Go code only returns the manifest and one action that returns a list of
`UIOption` items; HTML, CSS, and JavaScript live in `pages/` and are hosted by
Playnux in a sandboxed frame.

- `pages/components.html` uses the optional SDK classes/components
  (`--pnx-*` tokens and `Playnux.ui.*`) and overrides one token. It calls
  `Playnux.run("page-example.search", ...)` and renders the result with
  `Playnux.ui.pickOne` and `Playnux.ui.list`.
- `pages/plain.html` ignores the SDK visual components, uses its own CSS, and
  renders the same action result as a plain list.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | Go backend: embeds `plugin.json`, handles `page-example.search`, and supports manifest inspection with `go run . --manifest`. |
| `plugin.json` | Single source of truth for manifest and page declarations. |
| `go.mod` | Independent Go module; adjust `replace` after copying. |
| `pages/` | Page HTML plus optional CSS/JS; paths are relative to the package root. |

## Declarations

- `plugin.json` declares `screens[].page` and the `page-example.search` action.
- The Go `Manifest()` decodes the embedded `plugin.json`, so both stay equal.
- `RunAction` handles only `page-example.search` and returns a JSON array of
  `UIOption` objects.
- Starting games, persistence, network/session handling, and the dialog/frame
  belong to Core/System, not the page or the Go plugin.

## Build and try it

Copy this example into your project's `plugins/<id>/` folder (for example `plugins/page-example/`) and adapt it. Run
`make test` from your project root. Keep the `pages/` assets beside the
manifest-declared paths; your package artifact must include them.

The runtime is injected by Playnux; pages do not load a framework. See
[`Theme tokens`](../../../../docs/THEMES.md#plugin-page-tokens) for tokens/components,
[`contracts/plugin-page.d.ts`](../../../../contracts/plugin-page.d.ts) for
TypeScript types, and
[`docs/CONTRACTS.md`](../../../../docs/CONTRACTS.md) for the complete
manifest/page contract.
