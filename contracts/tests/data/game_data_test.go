package contracts_test

import (
	"encoding/json"
	api "github.com/playnux/core/plugins/api"
	"strings"
	"testing"
	"time"
)

func TestGameDataWireFormatKeepsPartialAndPluginScopedUpdates(t *testing.T) {
	expires := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	update := api.GameDataUpdate{
		Fields:    map[string]json.RawMessage{"rating": json.RawMessage(`"gold"`)},
		ExpiresAt: &expires,
		Game:      map[string]json.RawMessage{"logo": json.RawMessage(`"/cache/logo.webp"`)},
		Plugins:   map[string]api.PluginGameData{"steam": {Fields: map[string]json.RawMessage{"appid": json.RawMessage(`"123"`)}}},
	}
	encoded, err := json.Marshal(update)
	if err != nil {
		t.Fatal(err)
	}
	var decoded api.GameDataUpdate
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if string(decoded.Fields["rating"]) != `"gold"` || string(decoded.Game["logo"]) != `"/cache/logo.webp"` {
		t.Fatalf("partial fields changed during JSON round trip: %s", encoded)
	}
	if string(decoded.Plugins["steam"].Fields["appid"]) != `"123"` || decoded.ExpiresAt == nil || !decoded.ExpiresAt.Equal(expires) {
		t.Fatalf("plugin namespace or expiry lost during JSON round trip: %s", encoded)
	}
}

func TestGameLaunchUpdateDistinguishesKeepFromClear(t *testing.T) {
	kept, err := json.Marshal(api.GameLaunchUpdate{})
	if err != nil {
		t.Fatal(err)
	}
	clearedValue := ""
	cleared, err := json.Marshal(api.GameLaunchUpdate{Command: &clearedValue})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(kept), "command") {
		t.Fatalf("omitted command must preserve the saved value, got %s", kept)
	}
	if string(cleared) != `{"command":""}` {
		t.Fatalf("explicit empty command must clear the override, got %s", cleared)
	}
}
