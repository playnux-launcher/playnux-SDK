# Example: theme

A theme is a visual package. It is not a Go plugin and does not execute code.

## Package files

```text
theme-example.zip
├── theme.json      # this manifest
├── theme.css       # required; referenced by "entry"
├── preview.png     # preview image (optional, but recommended)
└── fonts/          # optional fonts, licensed for redistribution
```

`theme.json` declares `id`, `name`, `version`, `entry`, `preview`, the slots the
theme reserves, and the CSS variables it overrides.

## Can

- Override Playnux CSS variables (`--bg`, `--panel`, `--accent`, etc.).
- Include fonts with a redistribution license.
- Reserve known plugin slots (`compatibility`).
- Stay clear and lightweight: no external dependencies, no CDN.

## Cannot

- JavaScript, `eval`, remote `@import`, or `url()` to external domains.
- Change the functional layout enough to hide essential buttons.
- Collect data, use telemetry, or make requests.
- Use a trademark or artwork without permission.
- Publish the same version with another hash.

## Publishing

The catalog receives a `category: "theme"` entry pointing to the `.zip` and its
SHA-256. Playnux validates the hash before installing. A theme cannot self-update:
updates go through the same catalog PR.
