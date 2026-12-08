# Example: store

A store implements `store.StoreProvider` and, optionally, extra capabilities. The
`plugin.json` in this folder is the manifest; the code below is the Go skeleton.

```go
package main

import (
    "context"

    "github.com/playnux/core/models"
    "github.com/playnux/core/pluginapi"
    "github.com/playnux/core/store"
)

type Plugin struct {
    fs   pluginapi.FileSystem // only exists when the manifest declares "filesystem"
    auth store.StoreAuth
}

// Manifest is the only thing the Core reads before loading the plugin.
func (p *Plugin) Manifest() pluginapi.Manifest {
    return pluginapi.Manifest{
        ID:      "store-example",
        Name:    "Store Example",
        Version: "1.0.0",
        Kind:    pluginapi.KindStore,
        Capabilities: []pluginapi.Capability{
            pluginapi.CapabilityLibrary,
            pluginapi.CapabilityLaunch,
            pluginapi.CapabilityInstall,
            pluginapi.CapabilityUninstall,
            pluginapi.CapabilityWebLogin,
            pluginapi.CapabilityFileSystem,
        },
    }
}

func (p *Plugin) ID() string   { return "store-example" }
func (p *Plugin) Name() string { return "Store Example" }

// The Core calls Authenticate with an access token (and, for older stores,
// cookies). Never store a refresh token here: it is encrypted in the Core.
func (p *Plugin) Authenticate(_ context.Context, auth store.StoreAuth) error {
    p.auth = auth
    return nil
}

func (p *Plugin) IsAuthenticated() bool { return p.auth.AccessToken != "" }

// FetchLibrary returns purchased and/or installed games.
func (p *Plugin) FetchLibrary(ctx context.Context) ([]*models.Game, error) {
    // Example of reading without opening the disk directly:
    // files, err := p.fs.Search(ctx, pluginapi.SearchRequest{
    //     Roots: []string{manifestDir}, Extensions: []string{".json"}, MaxDepth: 2,
    // })
    // data, err := p.fs.ReadFile(ctx, files[0].Path, 1<<20)
    return []*models.Game{{
        GameID:      "store-example:1",
        PluginID:    "store-example",
        Source:      "Store Example",
        Name:        "Example Game",
        IsInstalled: false,
    }}, nil
}

func (p *Plugin) LaunchCommand(game *models.Game) (string, []string, error) {
    return "", nil, nil // use the store's official URI or command
}

// InstallCommand and UninstallCommand are required by StoreProvider. The Core
// executes exactly the returned command; the plugin downloads and deletes nothing.
func (p *Plugin) InstallCommand(game *models.Game) (string, []string, error) {
    return "", nil, nil // official install command/URI
}

func (p *Plugin) UninstallCommand(*models.Game) (string, []string, error) {
    return "", nil, nil
}

// NewPlugin is the symbol Playnux looks up in the .so.
func NewPlugin() pluginapi.Plugin { return &Plugin{} }

func main() {}
```

## Web login

Implement `store.WebAuthenticator` when the store has an official login:

```go
func (p *Plugin) WebLogin() store.WebLoginSpec {
    return store.WebLoginSpec{
        URL:               "https://example.com/login",
        CookieNames:       []string{"session"},
        TokenCookies:      []string{"access_token"},
        RedirectURLPrefix: "https://example.com/",
    }
}
```

If the store returns a `code` in the redirect, implement `store.CodeExchanger`;
if the access token can be refreshed, implement `store.TokenRefresher`. The store
only declares the endpoint and format — the Core sends the request, so the refresh
token never reaches the plugin:

```go
func (p *Plugin) CodeExchangeSpec() store.CodeExchangeSpec {
    return store.CodeExchangeSpec{
        URL:            "https://api.example.com/oauth/token",
        HTTPMethod:     "POST",
        ClientID:       "playnux",
        RedirectURI:    "https://example.com/callback",
        ClientIDInBody: true,
    }
}

func (p *Plugin) TokenRefreshSpec() store.TokenRefreshSpec {
    return store.TokenRefreshSpec{
        URL:            "https://api.example.com/oauth/token",
        HTTPMethod:     "POST",
        ClientID:       "playnux",
        ClientIDInBody: true,
    }
}
```

If the store uses cookies, implement `store.CookieAuthenticator`. If the access
token arrives in a web-login cookie, list it in `WebLoginSpec.TokenCookies`; the
Core captures it, persists it encrypted, and provides only the current access
token.

## Can

- Read configuration files via `pluginapi.FileSystem`, within limits.
- Declare settings in the manifest; the UI builds the fields.
- Provide the exact install and uninstall commands; the Core executes them.
- Request optional capabilities (`LocalLibrary`, `EmulationLibrary`,
  `InstalledImporter`, `AccountIDAuthenticator`).

## Cannot

- Scan the disk with `os.ReadDir`/`filepath.Walk` when the broker handles it.
- Request `filesystem` without using it, or use it without declaring it.
- Store a refresh token, password, or cookie in plain text.
- Download and run binaries on its own.
- Call the API without a timeout or outside HTTPS.
