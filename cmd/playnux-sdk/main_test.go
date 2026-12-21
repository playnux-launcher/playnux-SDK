package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadCoreSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.go")
	source := `package api
const SupportedAPIVersion = 5
const SupportedAPIMinorVersion = 1
const (
 KindStore Kind = "store"
 KindTheme Kind = "theme"
 SurfaceApp Surface = "app"
 CapabilityLibrary Capability = "library"
 SettingText SettingType = "text"
 EntityGame Entity = "game"
 ValueText ValueType = "text"
)
`
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readCoreSchema(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.APIVersion != 5 || got.APIMinorVersion != 1 || !equalStrings(got.Kinds, []string{"store", "theme"}) || !equalStrings(got.Capabilities, []string{"library"}) {
		t.Fatalf("unexpected schema: %#v", got)
	}
}

func TestValidateThemeManifest(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"README.md":   "A long description",
		"index.html":  "<main>Theme</main>",
		"plugin.json": `{"id":"my-theme","name":"My theme","version":"1.0.0","apiVersion":3,"kind":"theme","entry":"index.html","surface":"both"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := validateManifest(filepath.Join(dir, "plugin.json"), 3, 1); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "index.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := validateManifest(filepath.Join(dir, "plugin.json"), 3, 1); err == nil || !strings.Contains(err.Error(), "theme asset missing") {
		t.Fatalf("expected missing theme asset error, got %v", err)
	}
}

func TestReleaseManifestAPICompatibility(t *testing.T) {
	dir := t.TempDir()
	write := func(minor string, major string) string {
		path := filepath.Join(dir, "plugin.json")
		body := `{"id":"my-plugin","name":"My plugin","version":"1.0.0","apiVersion":` + major + `,"apiMinorVersion":` + minor + `,"kind":"metadata"}`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("description\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, minor := range []string{"0", "1"} {
		if _, err := readReleaseManifest(write(minor, "3"), 3, 1); err != nil {
			t.Errorf("release rejected API 3.%s: %v", minor, err)
		}
	}
	for _, version := range [][2]string{{"2", "3"}, {"0", "4"}} {
		if _, err := readReleaseManifest(write(version[0], version[1]), 3, 1); err == nil {
			t.Errorf("release accepted future API %s.%s", version[1], version[0])
		}
	}
}

func TestAddIgnoreEntriesIsIdempotent(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".gitignore")
	if err := os.WriteFile(file, []byte("existing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries := []string{"/.playnux-sdk/", "/Playnux/", "*.so"}
	if err := addIgnoreEntries(file, entries); err != nil {
		t.Fatal(err)
	}
	if err := addIgnoreEntries(file, entries); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, item := range entries {
		if strings.Count(text, item) != 1 {
			t.Fatalf("expected one %q entry, got %q", item, text)
		}
	}
}
