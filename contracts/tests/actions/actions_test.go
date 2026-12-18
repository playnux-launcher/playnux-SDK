package contracts_test

import (
	"encoding/json"
	api "github.com/playnux/core/plugins/api"
	"testing"
)

func TestActionResultWireFormatSupportsPickerChoices(t *testing.T) {
	got, err := json.Marshal([]api.UIOption{{ID: "678960", Title: "Code Vein", Thumbnail: "https://example.test/cover.jpg", Value: map[string]any{"appid": "678960"}}})
	if err != nil {
		t.Fatal(err)
	}
	var result []api.UIOption
	if err := json.Unmarshal(got, &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 || result[0].ID != "678960" || result[0].Title != "Code Vein" || result[0].Thumbnail == "" {
		t.Fatalf("picker JSON contract mismatch: %s", got)
	}
}
