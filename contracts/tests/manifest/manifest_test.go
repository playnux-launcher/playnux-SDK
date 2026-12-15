package contracts_test

import (
	api "github.com/playnux/core/plugins/api"
	"strings"
	"testing"
)

func TestManifestValidationAcceptsAndRejectsContractCases(t *testing.T) {
	valid := api.Manifest{
		APIVersion: api.SupportedAPIVersion,
		ID:         "contract-test", Name: "Contract Test", Version: "1.2.3",
		Kind: api.KindUtility,
		Settings: []api.SettingField{{
			Key: "steam_game", Label: "Steam game", Type: api.SettingPluginOption,
			SearchPlugin: "steamgriddb", SearchAction: "steamgriddb.search",
		}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}

	cases := []struct {
		name string
		edit func(*api.Manifest)
		want string
	}{
		{"future API", func(m *api.Manifest) { m.APIVersion = api.SupportedAPIVersion + 1 }, "apiVersion"},
		{"unknown capability", func(m *api.Manifest) { m.Capabilities = []api.Capability{"made_up"} }, "capability"},
		{"unqualified picker action", func(m *api.Manifest) { m.Settings[0].SearchAction = "search" }, "searchAction"},
		{"plugin option without provider", func(m *api.Manifest) { m.Settings[0].SearchPlugin = "" }, "searchPlugin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := valid
			candidate.Capabilities = append([]api.Capability(nil), valid.Capabilities...)
			candidate.Settings = append([]api.SettingField(nil), valid.Settings...)
			tc.edit(&candidate)
			err := candidate.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
