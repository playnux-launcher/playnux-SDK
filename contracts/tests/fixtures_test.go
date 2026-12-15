package contracts_test

import (
	"context"
	"encoding/json"
	g "github.com/playnux/core/game"
	api "github.com/playnux/core/plugins/api"
	storeapi "github.com/playnux/core/sources/contracts"
)

// Compile-time assertions pin interfaces consumed/implemented by plugins.
type actionFixture struct{}

func (actionFixture) RunAction(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`[]`), nil
}

type dataFixture struct{}

func (dataFixture) AddGameData(context.Context, string, api.GameDataUpdate) (api.GameData, error) {
	return api.GameData{}, nil
}
func (dataFixture) GetGameData(context.Context, string, ...string) (api.GameData, error) {
	return api.GameData{}, nil
}
func (dataFixture) GetGameLaunch(context.Context, string) (api.GameLaunch, error) {
	return api.GameLaunch{}, nil
}
func (dataFixture) AddGameLaunch(context.Context, string, api.GameLaunchUpdate) (api.GameLaunch, error) {
	return api.GameLaunch{}, nil
}

type consumerFixture struct{}

func (consumerFixture) SetGameDataAPI(api.GameDataAPI) {}

type loginFixture struct{}

func (loginFixture) Login(context.Context, storeapi.LoginUI) (storeapi.Credentials, error) {
	return storeapi.Credentials{}, nil
}

type storeFixture struct{ api api.GameDataAPI }

func (storeFixture) ID() string                                                 { return "contract-test" }
func (storeFixture) Name() string                                               { return "Contract test" }
func (storeFixture) UseCredentials(context.Context, storeapi.Credentials) error { return nil }
func (storeFixture) ListOwnedGames(context.Context) ([]*g.Game, error)          { return nil, nil }
func (storeFixture) LaunchCommand(*g.Game) (string, []string, error)            { return "", nil, nil }
func (storeFixture) InstallCommand(*g.Game) (string, []string, error)           { return "", nil, nil }
func (storeFixture) UninstallCommand(*g.Game) (string, []string, error)         { return "", nil, nil }
func (s *storeFixture) SetGameDataAPI(a api.GameDataAPI)                        { s.api = a }

var (
	_ api.ActionHandler       = actionFixture{}
	_ api.GameDataAPI         = dataFixture{}
	_ api.GameDataAPIConsumer = consumerFixture{}
	_ storeapi.StoreProvider  = (*storeFixture)(nil)
	_ api.GameDataAPIConsumer = (*storeFixture)(nil)
	_ storeapi.LoginProvider  = loginFixture{}
)
