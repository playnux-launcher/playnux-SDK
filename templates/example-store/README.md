# Store example

A complete, installable store plugin with **no account and no network**. It
returns two demo games and shows how a plugin asks the Core to launch, install,
and uninstall a game.

The important idea is that the plugin does not run anything. It supplies a
program and its arguments; Playnux executes them, reports failures, and keeps
the UI state. That lets the Core own confirmation, notifications, and the
working directory instead of giving every store arbitrary shell access.

## Files

| File | Purpose |
| --- | --- |
| `main.go` | The Go plugin: manifest, demo library, and lifecycle commands. |
| `plugin.json` | The package manifest. Its `id`, `version`, and `apiVersion` must match `main.go`. |
| `go.mod` | Makes this folder an independent Go module. |

## Try it

From the SDK root:

```bash
make pack DIR=templates/example-store
```

The command validates `plugin.json`, compiles `plugin.so`, and writes
`dist/store-example-1.1.0.zip` containing `plugin.json`, `plugin.so`, and this
README. Install that ZIP in **Settings → Plugins → Install from file**, then
open **Settings → Plugins and stores → Store Example** and sync it.

The demo library contains:

| Game | State | What the buttons do |
| --- | --- | --- |
| Aurora Drift | installed | **Play** and **Uninstall** run a harmless `printf` command. |
| Comet Harbor | not installed | **Install** runs a harmless `printf` command; **Play** returns a clear “install first” error. |

Nothing is downloaded, installed, deleted, or written to disk. The command only
prints a demonstration sentence.

## Manifest and code are the same contract

`plugin.json` is what Playnux reads before opening native code. `Manifest()`
returns the same declaration from inside the `.so`. The loader compares the
identity fields, so a package cannot be renamed or replaced without its Go code
noticing.

```go
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        APIVersion: pluginapi.SupportedAPIVersion, // 1
        ID:         "store-example",
        Name:       "Store Example",
        Version:    "1.1.0",
        Kind:       pluginapi.KindStore,
        Capabilities: []pluginapi.Capability{
            pluginapi.CapabilityLibrary,
            pluginapi.CapabilityLaunch,
            pluginapi.CapabilityInstall,
            pluginapi.CapabilityUninstall,
            pluginapi.CapabilityLocalLibrary,
        },
    }
}
```

`local_library` is the capability; implementing `IsLocal() bool` is the Go side
of the same decision. Local sources have no session, so Playnux marks them as
connected and calls `FetchLibrary` without a login flow. A real online store
would declare `web_login`, implement `store.WebAuthenticator`, and validate the
access token in `Authenticate`.

`NewPlugin` is the only exported symbol the loader calls:

```go
func NewPlugin() pluginapi.Plugin { return &Plugin{} }
```

The return type must be exactly `pluginapi.Plugin`. Playnux then checks whether
the same value also implements `store.StoreProvider`.

## Data flow

1. Playnux loads `plugin.so` and registers the manifest.
2. The user syncs the store. `Authenticate` runs first; for this local example it
   has nothing to validate.
3. `FetchLibrary` returns `[]*models.Game`. The Core upserts the rows and assigns
   their internal IDs. Every game needs `GameID`, `PluginID`, and `Name`;
   `PluginID` must be `store-example`, or the Core cannot route actions back.
4. The UI shows the games and asks the plugin for a command when the user acts.
5. The Core executes the returned command with `exec.CommandContext`, captures
   the output, and turns a non-zero exit into a notification.

`FetchLibrary` is also the source of truth after an operation. This demo does
not change the game state inside the command, so a real install is reflected
only after the next sync.

## Lifecycle commands

```go
func (p *Plugin) LaunchCommand(game *models.Game) (string, []string, error)
func (p *Plugin) InstallCommand(game *models.Game) (string, []string, error)
func (p *Plugin) UninstallCommand(game *models.Game) (string, []string, error)
```

The three methods are required by `store.StoreProvider`, even when the store
does not support one of the actions. The manifest still decides which buttons
appear:

- `library` gives the sync and library rows;
- `launch` gives Play;
- `install` gives Install;
- `uninstall` gives Uninstall.

The plugin returns an error for an unknown game, an operation that does not
apply, or an empty command. The Core checks for an empty program as well. Error
messages should tell the user what to do, not expose internal paths or tokens.

The demo uses a shell only to print a sentence safely:

```go
message := fmt.Sprintf("Store Example: %s %s (demo only, nothing was changed)", action, name)
return "/bin/sh", []string{"-c", "printf '%s\\n' \"$0\"", message}, nil
```

The text is passed as `$0`, not interpolated into the script. When replacing
this with a real store, return the official launcher or URI instead, for example
`/usr/bin/steam` and `[]string{"steam://rungameid/" + game.GameID}`. Do not build
a shell string from a game title or any user-controlled value.

## What to replace in your own store

- `FetchLibrary`: call the store API with an `http.Client` that has a timeout,
  or read only the files the plugin is allowed to read. Return an error instead
  of a partial silent result when the whole sync fails.
- `Authenticate` / `IsAuthenticated`: keep the access token in the plugin only
  for the current request. Refresh tokens and the vault belong to the Core.
- `LaunchCommand`, `InstallCommand`, `UninstallCommand`: return the exact
  official command. The Core executes it; the plugin must not download or delete
  files itself.
- `plugin.json`: remove capabilities you do not implement, add settings the user
  really needs, and bump `version` for every published change.
- IDs: keep `store-example` only for this demo. A published plugin needs its own
  unique, immutable id.

## Limits and failure handling

- A store plugin runs in the Playnux process. A panic or a crash can take the
  whole application down; validate inputs and recover only where it is safe.
- Go plugins cannot be unloaded. After replacing `plugin.so`, restart Playnux.
- The plugin receives no Wails bridge, no database handle, and no UI access.
- Network calls belong in the plugin, but they must use HTTPS and a timeout. The
  Core does not retry them for you.
- Logging a secret is a security bug. Do not log request headers, cookies, or
  access tokens.

## Inspect without installing

```bash
cd templates/example-store
go run . --manifest
go build -tags 'gtk3,production' -buildmode=plugin -o /tmp/store-example.so .
```

The `main` function is not used by `plugin.Open`; it exists so the package can be
inspected and so a mistaken direct run prints an explanation instead of hanging.
See the SDK README for the Go version and binary compatibility rules.
