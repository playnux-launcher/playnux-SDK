package contracts_test

import (
	"strings"
	"testing"

	api "github.com/playnux/core/plugins/api"
)

func TestManifestValidationAcceptsAndRejectsContractCases(t *testing.T) {
	valid := api.Manifest{
		APIVersion:      api.SupportedAPIVersion,
		APIMinorVersion: api.SupportedAPIMinorVersion,
		ID:              "contract-test",
		Name:            "Contract Test",
		Version:         "1.2.3",
		Kind:            api.KindUtility,
		Settings: []api.SettingField{
			{Key: "api_key", Secret: true, Required: true},
		},
		Actions: []api.UIAction{
			{ID: "contract-test.search", Type: "search"},
			{ID: "contract-test.sign-in", Type: "login"},
		},
		Screens: []api.PluginScreen{
			{ID: "status", Title: "Status", Page: "pages/status.html"},
			{ID: "game-status", Title: "Game status", Page: "pages/game.html", GameScoped: true},
		},
		PropertyTabs: []api.GamePropertyTab{
			{ID: "compat", Title: "Compatibility", Page: "pages/compat.html"},
		},
		MenuActions: []api.MenuAction{
			{ID: "open-status", Label: "Open status", Location: "app", ScreenID: "status"},
			{ID: "game-status", Label: "Game status", Location: "game", ScreenID: "game-status"},
		},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	minorZero := valid
	minorZero.APIMinorVersion = 0
	if err := minorZero.Validate(); err != nil {
		t.Fatalf("API %d.0 manifest rejected: %v", api.SupportedAPIVersion, err)
	}

	cases := []struct {
		name string
		edit func(*api.Manifest)
		want string
	}{
		{"future API major", func(m *api.Manifest) { m.APIVersion = api.SupportedAPIVersion + 1; m.APIMinorVersion = 0 }, "requires API"},
		{"future API minor", func(m *api.Manifest) { m.APIMinorVersion = api.SupportedAPIMinorVersion + 1 }, "requires API"},
		{"unknown capability", func(m *api.Manifest) { m.Capabilities = []api.Capability{"made_up"} }, "capability"},
		{"unqualified action", func(m *api.Manifest) { m.Actions[0].ID = "search" }, "contract-test.<action>"},
		{"unknown action type", func(m *api.Manifest) { m.Actions[0].Type = "searchAction" }, "unknown action type"},
		{"screen without page", func(m *api.Manifest) { m.Screens[0].Page = "" }, "HTML page"},
		{"legacy menu location", func(m *api.Manifest) { m.MenuActions[0].Location = "installed_plugin" }, "unknown location"},
		{"game action on app screen", func(m *api.Manifest) { m.MenuActions[1].ScreenID = "status" }, "game-scoped"},
		{"property tab without page", func(m *api.Manifest) { m.PropertyTabs[0].Page = "" }, "HTML page"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := valid
			candidate.Settings = append([]api.SettingField(nil), valid.Settings...)
			candidate.Actions = append([]api.UIAction(nil), valid.Actions...)
			candidate.Screens = append([]api.PluginScreen(nil), valid.Screens...)
			candidate.MenuActions = append([]api.MenuAction(nil), valid.MenuActions...)
			candidate.PropertyTabs = append([]api.GamePropertyTab(nil), valid.PropertyTabs...)
			tc.edit(&candidate)
			err := candidate.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
