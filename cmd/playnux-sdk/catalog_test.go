package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGitHubRepo(t *testing.T) {
	cases := map[string]string{
		"https://github.com/acme/addons.git": "acme/addons",
		"https://github.com/acme/addons":     "acme/addons",
		"git@github.com:acme/addons.git":     "acme/addons",
		"ssh://git@github.com/acme/addons":   "acme/addons",
		"https://gitlab.com/acme/addons.git": "",
		"not-a-url":                          "",
	}
	for input, want := range cases {
		if got := parseGitHubRepo(input); got != want {
			t.Fatalf("parseGitHubRepo(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCatalogGeneratesEntriesFromReleaseSHA256(t *testing.T) {
	project := t.TempDir()
	if out, err := runGit(project, "init", "-b", "main"); err != nil {
		t.Fatalf("git init: %s: %v", out, err)
	}
	if out, err := runGit(project, "remote", "add", "origin", "https://github.com/acme/my-addons.git"); err != nil {
		t.Fatalf("git remote add: %s: %v", out, err)
	}

	writePackage := func(rel, manifest string) {
		dir := filepath.Join(project, rel)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Doc\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writePackage("plugins/my-store", `{"apiVersion":3,"id":"my-store","name":"My Store","version":"1.2.0","kind":"store","description":"Store plugin."}`)
	writePackage("plugins/my-util", `{"apiVersion":3,"id":"my-util","name":"My Util","version":"0.4.0","kind":"utility","description":"Utility plugin."}`)

	storeSum := strings.Repeat("a", 64)
	utilSum := strings.Repeat("b", 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/my-store-v1.2.0/my-store-1.2.0.zip.sha256":
			_, _ = w.Write([]byte(storeSum + "  my-store-1.2.0.zip\n"))
		case "/my-util-v0.4.0/my-util-0.4.0.zip.sha256":
			_, _ = w.Write([]byte(utilSum + "  my-util-0.4.0.zip\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("PLAYNUX_CATALOG_RELEASE_BASE", srv.URL)

	stdout := captureStdout(t, func() {
		if err := catalog([]string{"--project", project}); err != nil {
			t.Fatalf("catalog failed: %v", err)
		}
	})
	var entries []catalogEntry
	if err := json.Unmarshal([]byte(stdout), &entries); err != nil {
		t.Fatalf("parse catalog output: %v\n%s", err, stdout)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[1].ID != "my-util" || entries[1].Category != "misc" || entries[1].SHA256 != utilSum {
		t.Fatalf("unexpected first entry: %+v", entries[1])
	}
	if entries[0].ID != "my-store" || entries[0].Category != "store" || entries[0].SHA256 != storeSum {
		t.Fatalf("unexpected second entry: %+v", entries[0])
	}
	if entries[0].DownloadURL != "https://github.com/acme/my-addons/releases/download/my-store-v1.2.0/my-store-1.2.0.zip" {
		t.Fatalf("unexpected downloadUrl: %s", entries[0].DownloadURL)
	}
	if entries[0].ReadmeURL != "https://raw.githubusercontent.com/acme/my-addons/main/plugins/my-store/README.md" {
		t.Fatalf("unexpected readmeUrl: %s", entries[0].ReadmeURL)
	}

	filtered := captureStdout(t, func() {
		if err := catalog([]string{"--project", project, "--pkg", "my-store"}); err != nil {
			t.Fatalf("catalog --pkg failed: %v", err)
		}
	})
	var only []catalogEntry
	if err := json.Unmarshal([]byte(filtered), &only); err != nil || len(only) != 1 || only[0].ID != "my-store" {
		t.Fatalf("unexpected filtered output: %v %s", err, filtered)
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	fn()
	_ = w.Close()
	data, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
