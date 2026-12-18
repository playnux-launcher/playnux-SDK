package contracts_test

import (
	"context"
	"encoding/json"
	"testing"

	gamemodel "github.com/playnux/core/game"
	api "github.com/playnux/core/plugins/api"
	storeapi "github.com/playnux/core/sources/contracts"
)

type dataFixture struct{}

func (dataFixture) AddGameData(context.Context, string, api.GameDataUpdate) (api.GameData, error) {
	return api.GameData{Game: map[string]json.RawMessage{"name": json.RawMessage(`"Test"`)}}, nil
}
func (dataFixture) GetGameData(context.Context, string, ...string) (api.GameData, error) {
	return api.GameData{Game: map[string]json.RawMessage{"name": json.RawMessage(`"Test"`)}}, nil
}
func (dataFixture) GetGameLaunch(context.Context, string) (api.GameLaunch, error) {
	return api.GameLaunch{}, nil
}
func (dataFixture) AddGameLaunch(context.Context, string, api.GameLaunchUpdate) (api.GameLaunch, error) {
	return api.GameLaunch{}, nil
}

type storeFixture struct{ api api.GameDataAPI }

func (storeFixture) ID() string                                                 { return "contract-store" }
func (storeFixture) Name() string                                               { return "Contract Store" }
func (storeFixture) UseCredentials(context.Context, storeapi.Credentials) error { return nil }
func (storeFixture) ListOwnedGames(context.Context) ([]*gamemodel.Game, error)  { return nil, nil }
func (storeFixture) LaunchCommand(*gamemodel.Game) (string, []string, error)    { return "", nil, nil }
func (storeFixture) InstallCommand(*gamemodel.Game) (string, []string, error)   { return "", nil, nil }
func (storeFixture) UninstallCommand(*gamemodel.Game) (string, []string, error) { return "", nil, nil }
func (s *storeFixture) SetGameDataAPI(a api.GameDataAPI)                        { s.api = a }

var (
	_ storeapi.StoreProvider  = (*storeFixture)(nil)
	_ api.GameDataAPIConsumer = (*storeFixture)(nil)
)

func TestStoreManifestDeclaresStandardCallbacksAndGameDataConsumer(t *testing.T) {
	manifest := api.Manifest{
		APIVersion: api.SupportedAPIVersion,
		ID:         "contract-store", Name: "Contract Store", Version: "1.0.0",
		Kind: api.KindStore,
		Capabilities: []api.Capability{
			api.CapabilityLibrary, api.CapabilityLaunch,
			api.CapabilityInstall, api.CapabilityUninstall,
		},
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("store manifest rejected: %v", err)
	}
	wire, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var decoded api.Manifest
	if err := json.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Kind != api.KindStore || len(decoded.Capabilities) != 4 {
		t.Fatalf("store manifest wire contract mismatch: %s", wire)
	}
	// GameDataAPI injection is optional in the Core contract. A store that
	// needs to read/write game metadata implements GameDataAPIConsumer.
	injected := dataFixture{}
	plugin := &storeFixture{}
	plugin.SetGameDataAPI(injected)
	if plugin.api == nil {
		t.Fatal("Core-provided GameDataAPI was not retained")
	}
	if _, err := plugin.api.AddGameData(context.Background(), "game-1", api.GameDataUpdate{
		Fields: map[string]json.RawMessage{"rating": json.RawMessage(`"gold"`)},
	}); err != nil {
		t.Fatalf("store AddGameData: %v", err)
	}
	got, err := plugin.api.GetGameData(context.Background(), "game-1")
	if err != nil {
		t.Fatalf("store GetGameData: %v", err)
	}
	if got.Game == nil {
		t.Fatal("store GetGameData returned invalid fixture data")
	}
}
