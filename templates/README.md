# Optional examples

These folders are examples to copy by hand, not projects that `make start` installs.
After `make start`, the same folders stay available in the ignored
`.playnux-sdk/templates/` directory as a local guide.
They live inside the SDK so an author can inspect or copy a focused example.

| Example | What it demonstrates |
| --- | --- |
| [`plugins/stores/example-store`](plugins/stores/example-store/) | Store provider and Core launch/install commands. |
| [`plugins/metadata/example-metadata`](plugins/metadata/example-metadata/) | Filling standard game fields through `GameDataAPI`. |
| [`plugins/misc/example-game-data`](plugins/misc/example-game-data/) | Plugin data, settings, expiry, and refresh. |
| [`plugins/misc/example-page`](plugins/misc/example-page/) | Plugin-owned HTML page and declared actions. |
| [`themes/complete`](themes/complete/) | Full List/Grid/Big Picture theme using the shared runtime. |
| [`themes/minimal`](themes/minimal/) | Small theme using the raw theme bridge. |
| [`themes/big-picture`](themes/big-picture/) | Controller-navigable Big Picture theme. |

Copy only the example you need into your own project. `make start` creates your
project directories but does not populate them with example plugins.
